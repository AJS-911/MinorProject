import argparse
import base64
from datetime import datetime, timezone
from pathlib import Path

import numpy as np
import onnxruntime as ort
import pandas as pd
from sklearn.linear_model import LogisticRegression
from xgboost import XGBClassifier

from evaluation.evaluate import compute_metrics, feature_importance, plot_curve, write_json
from evaluation.study import calibration, scored_rows, threshold_grid
from export.export_onnx import MAX_ALLOWED_DIFFERENCE, convert_model, find_probability_output
from realdata import ga4, segment
from realdata.convert import to_mira_events
from src.admin import admin_session
from src.config import API_URL, BASE_BOOSTER_FILE, BASE_REPORT_FILE, FEATURE_NAMES, REPORTS_DIR, SITE_MODELS_DIR
from src.dataset import INFO_COLUMNS, session_rows
from src.db import connect, load_events
from training.train import RANDOM_STATE, model_inputs, split_by_session

TREE_PARAMETERS = {
    "n_estimators": 300, "max_depth": 5, "learning_rate": 0.05, "subsample": 0.9, "colsample_bytree": 0.9,
    "eval_metric": "logloss", "random_state": RANDOM_STATE,
}
FRACTIONS = [0.02, 0.05, 0.1, 0.25, 0.5, 1.0]
SEEDS = [1, 2, 3]
LOADERS = {"ga4": ga4.load_sessions, "segment": segment.load_sessions}
SITE_SESSIONS_QUERY = (
    "SELECT session_id, status FROM sessions "
    "WHERE site_id = %s AND status IN ('converted', 'abandoned') ORDER BY started_at"
)


def rows_from_database(site_id):
    with connect() as conn:
        sessions = conn.execute(SITE_SESSIONS_QUERY, (site_id,)).fetchall()
        events = load_events(conn, [session["session_id"] for session in sessions])
    rows = []
    for session in sessions:
        label = 1 if session["status"] == "abandoned" else 0
        rows.extend(session_rows(session["session_id"], site_id, label, events.get(session["session_id"], [])))
    return rows


def rows_from_export(path, loader, currency_rate, site_id):
    with open(path) as handle:
        sessions = loader(handle, currency_rate)
    rows = []
    for session_key, records in sessions.items():
        events, converted = to_mira_events(records)
        rows.extend(session_rows(session_key, site_id, 0 if converted else 1, events))
    return rows


def base_model():
    model = XGBClassifier()
    model.load_model(BASE_BOOSTER_FILE)
    return model


def train_scratch(features, labels):
    return XGBClassifier(**TREE_PARAMETERS).fit(features, labels)


def fine_tune(features, labels, validation_features, validation_labels):
    model = XGBClassifier(**TREE_PARAMETERS, early_stopping_rounds=30)
    model.fit(features, labels, xgb_model=str(BASE_BOOSTER_FILE),
              eval_set=[(validation_features, validation_labels)], verbose=False)
    return model


def logits(scores):
    clipped = np.clip(scores, 1e-6, 1 - 1e-6)
    return np.log(clipped / (1 - clipped))


def fit_platt(scores, labels):
    fit = LogisticRegression(C=1e6).fit(logits(scores).reshape(-1, 1), labels)
    return {"a": round(float(fit.coef_[0][0]), 6), "b": round(float(fit.intercept_[0]), 6)}


def apply_platt(scores, platt):
    return 1 / (1 + np.exp(-(platt["a"] * logits(scores) + platt["b"])))


def evaluate(labels, scores, base_rate):
    return {**compute_metrics(labels, scores), **calibration(labels, scores, base_rate)}


def model_scores(model, features, platt=None):
    scores = model.predict_proba(features)[:, 1]
    return apply_platt(scores, platt) if platt else scores


def evaluate_splits(model, features, labels, splits, base_rate, platt=None):
    return {
        split: evaluate(labels[splits[split]], model_scores(model, features[splits[split]], platt), base_rate)
        for split in ("validation", "test")
    }


def subset(index, groups, fraction, seed):
    sessions = np.unique(groups[index])
    rng = np.random.default_rng(seed)
    chosen = rng.choice(sessions, size=max(2, int(len(sessions) * fraction)), replace=False)
    return index[np.isin(groups[index], chosen)]


def scarcity_curve(features, labels, groups, splits):
    validation, test = splits["validation"], splits["test"]
    curve = []
    for fraction in FRACTIONS:
        results = {"scratch": [], "finetuned": []}
        for seed in SEEDS if fraction < 1 else SEEDS[:1]:
            train = subset(splits["train"], groups, fraction, seed)
            if len(np.unique(labels[train])) < 2:
                continue
            scratch = train_scratch(features[train], labels[train])
            tuned = fine_tune(features[train], labels[train], features[validation], labels[validation])
            for name, model in (("scratch", scratch), ("finetuned", tuned)):
                results[name].append(compute_metrics(labels[test], model.predict_proba(features[test])[:, 1]))
        curve.append({
            "fraction": fraction,
            "train_sessions": int(len(np.unique(groups[subset(splits["train"], groups, fraction, SEEDS[0])]))),
            **{f"{name}_{metric}": round(float(np.mean([entry[metric] for entry in entries])), 4)
               for name, entries in results.items() for metric in ("roc_auc", "pr_auc") if entries},
        })
        print(f"  {fraction:>5.0%} of the site's sessions: scratch PR-AUC {curve[-1].get('scratch_pr_auc')}, "
              f"fine-tuned PR-AUC {curve[-1].get('finetuned_pr_auc')}", flush=True)
    return curve


def export(model, selected, platt, thresholds, comparison, deployed, dataset, splits, site_id, training_rows):
    trained_at = datetime.now(timezone.utc)
    onnx_model = convert_model(model, len(FEATURE_NAMES))
    onnx_bytes = onnx_model.SerializeToString()
    session = ort.InferenceSession(onnx_bytes, providers=["CPUExecutionProvider"])
    output_name = find_probability_output(session)
    sample = dataset[FEATURE_NAMES].iloc[splits["test"]].head(2000).to_numpy(dtype="float32")
    difference = float(np.max(np.abs(session.run([output_name], {session.get_inputs()[0].name: sample})[0][:, 1]
                                     - model.predict_proba(sample)[:, 1])))
    if difference >= MAX_ALLOWED_DIFFERENCE:
        raise SystemExit(f"ONNX output differs from the Python model by {difference:.6f}")

    finetuned = selected == "finetuned"
    metadata = {
        "version": f"{site_id}-xgb-{'ft' if finetuned else 'site'}-{trained_at:%Y%m%d-%H%M}",
        "algorithm": "xgboost_finetuned" if finetuned else "xgboost_site_only",
        "feature_names": FEATURE_NAMES,
        "input_name": session.get_inputs()[0].name,
        "output_name": output_name,
        "trained_at": trained_at.isoformat(timespec="seconds"),
        "training_rows": training_rows,
        "metrics": comparison[deployed]["test"],
        "candidates": comparison,
        "feature_importance": feature_importance(model, FEATURE_NAMES),
        "site_id": site_id,
        "base_version": "rees46-xgboost" if finetuned else "",
        "calibration": platt,
        "thresholds": thresholds,
        "onnx_max_difference": difference,
    }
    folder = SITE_MODELS_DIR / site_id
    folder.mkdir(parents=True, exist_ok=True)
    (folder / "model.onnx").write_bytes(onnx_bytes)
    write_json(metadata, folder / "metadata.json")
    return metadata, onnx_bytes


def register(api_url, metadata, onnx_bytes, activate):
    http = admin_session(api_url)
    response = http.post(f"{api_url}/api/v1/admin/models", json={
        "site_id": metadata["site_id"],
        "metadata": metadata,
        "onnx": base64.b64encode(onnx_bytes).decode(),
    }, timeout=60)
    if not response.ok:
        raise SystemExit(f"Could not register the model: {response.text}")
    print(f"Registered {metadata['version']} for site {metadata['site_id']}")
    if activate:
        response = http.put(f"{api_url}/api/v1/admin/sites/{metadata['site_id']}/models", json={
            "active": metadata["version"], "challenger": "", "challenger_percent": 0,
        }, timeout=10)
        if not response.ok:
            raise SystemExit(f"Could not activate the model: {response.text}")
        print(f"{metadata['version']} now serves site {metadata['site_id']}")


def parse_args():
    parser = argparse.ArgumentParser(description="Fine-tune the REES46 base model on one site's own sessions")
    parser.add_argument("--site", required=True)
    parser.add_argument("--source", choices=["mira", "ga4", "segment"], default="mira")
    parser.add_argument("--input", type=Path, help="JSON lines export for --source ga4 or segment")
    parser.add_argument("--currency-rate", type=float, default=1.0, help="multiply export prices by this to get rupees")
    parser.add_argument("--skip-curve", action="store_true", help="skip the data-scarcity comparison")
    parser.add_argument("--register", action="store_true", help="upload the model to the API")
    parser.add_argument("--activate", action="store_true", help="serve the uploaded model for the site right away")
    parser.add_argument("--api-url", default=API_URL)
    return parser.parse_args()


def load_dataset(args):
    if not BASE_BOOSTER_FILE.exists():
        raise SystemExit("Base model not found. Run `python -m training.pretrain` first.")
    if args.source == "mira":
        rows = rows_from_database(args.site)
    elif args.input is None:
        raise SystemExit("--input is required for --source ga4 or segment")
    else:
        rows = rows_from_export(args.input, LOADERS[args.source], args.currency_rate, args.site)
    dataset = pd.DataFrame(rows, columns=INFO_COLUMNS + FEATURE_NAMES)
    if dataset["session_id"].nunique() < 50:
        raise SystemExit("At least 50 finished sessions are needed to fine-tune a model.")
    return dataset


def train_and_compare(features, labels, splits, base_rate):
    train, validation = splits["train"], splits["validation"]
    models = {
        "scratch": train_scratch(features[train], labels[train]),
        "finetuned": fine_tune(features[train], labels[train], features[validation], labels[validation]),
    }
    comparison = {
        name: evaluate_splits(model, features, labels, splits, base_rate)
        for name, model in {"base": base_model(), **models}.items()
    }
    selected = max(models, key=lambda name: comparison[name]["validation"]["pr_auc"])
    return models[selected], selected, comparison


def choose_calibration(model, features, labels, splits, base_rate, uncalibrated):
    validation = splits["validation"]
    platt = fit_platt(model_scores(model, features[validation]), labels[validation])
    calibrated = evaluate_splits(model, features, labels, splits, base_rate, platt)
    if calibrated["validation"]["brier"] < uncalibrated["validation"]["brier"]:
        return platt, calibrated
    return None, calibrated


def choose_thresholds(model, platt, dataset, features, validation):
    scores = model_scores(model, features[validation], platt)
    best = max(threshold_grid(scored_rows(dataset, validation, scores)), key=lambda entry: entry["youden_j"])
    return dict(zip(("low", "medium", "high"), best["thresholds"].values()))


def plot_scarcity(curve, site_id):
    plot_curve(
        {name: ([entry["fraction"] for entry in curve], [entry[f"{key}_pr_auc"] for entry in curve])
         for name, key in (("trained only on site data", "scratch"), ("REES46 base, fine-tuned", "finetuned"))},
        ("Share of the site's training sessions", "Test PR-AUC", f"Pretraining and data scarcity ({site_id})"),
        REPORTS_DIR / f"finetune_{site_id}_scarcity.png",
    )


def print_summary(comparison, deployed, thresholds, platt, version, site_id):
    for name, splits_metrics in comparison.items():
        metrics = splits_metrics["test"]
        print(f"{name:<22} ROC-AUC {metrics['roc_auc']:.4f}  PR-AUC {metrics['pr_auc']:.4f}  Brier {metrics['brier']:.4f}"
              f"  calibration error {metrics['expected_calibration_error']:.4f}")
    print(f"Deployed {deployed} (chosen on validation PR-AUC, calibration kept only if it lowers the validation Brier score)")
    print(f"Thresholds {thresholds}, calibration {platt or 'none'}")
    print(f"Saved {version} to {SITE_MODELS_DIR.relative_to(SITE_MODELS_DIR.parents[1])}/{site_id}")


def main():
    args = parse_args()
    dataset = load_dataset(args)
    features, labels, groups = model_inputs(dataset)
    splits = split_by_session(features, labels, groups)
    base_rate = float(labels[splits["train"]].mean())
    print(f"Site {args.site}: {dataset['session_id'].nunique()} sessions, {len(dataset)} rows, "
          f"abandon rate {labels.mean():.3f}")

    model, selected, comparison = train_and_compare(features, labels, splits, base_rate)
    platt, calibrated = choose_calibration(model, features, labels, splits, base_rate, comparison[selected])
    comparison[f"{selected}_calibrated"] = calibrated
    deployed = f"{selected}_calibrated" if platt else selected
    thresholds = choose_thresholds(model, platt, dataset, features, splits["validation"])

    report = {
        "site": args.site,
        "source": args.source,
        "sessions": int(dataset["session_id"].nunique()),
        "rows": len(dataset),
        "base_model": BASE_REPORT_FILE.name,
        "comparison": comparison,
        "selected": selected,
        "deployed": deployed,
        "calibration": platt,
        "thresholds": thresholds,
    }
    if not args.skip_curve:
        print("Data-scarcity comparison on the site's test sessions:")
        report["scarcity_curve"] = scarcity_curve(features, labels, groups, splits)
        plot_scarcity(report["scarcity_curve"], args.site)

    metadata, onnx_bytes = export(model, selected, platt, thresholds, comparison, deployed,
                                  dataset, splits, args.site, int(len(splits["train"])))
    report["version"] = metadata["version"]
    write_json(report, REPORTS_DIR / f"finetune_{args.site}.json")
    print_summary(comparison, deployed, thresholds, platt, metadata["version"], args.site)

    if args.register:
        register(args.api_url, metadata, onnx_bytes, args.activate)


if __name__ == "__main__":
    main()
