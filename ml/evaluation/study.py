import argparse
import json
from pathlib import Path

import joblib
import numpy as np
import onnxruntime as ort
import pandas as pd
from sklearn.metrics import average_precision_score, brier_score_loss, roc_auc_score

from evaluation.evaluate import compute_metrics, plot_curve, write_json
from export.export_onnx import find_probability_output
from src.config import BEST_MODEL_FILE, FEATURE_NAMES, METRICS_FILE, REPORTS_DIR
from training.train import load_dataset, model_inputs, split_by_session

MIN_EVENTS = 5
MAX_PER_SESSION = 2
COOLDOWN_SECONDS = 60
CURRENT_THRESHOLDS = (0.40, 0.65, 0.80)
LOW_THRESHOLDS = [round(0.40 + step * 0.05, 2) for step in range(8)]
MEDIUM_THRESHOLDS = [round(0.65 + step * 0.05, 2) for step in range(5)]
HIGH_THRESHOLD = 0.80
CALIBRATION_BINS = 10
BANDS = ["none", "low", "medium", "high"]
STUDY_FILE = REPORTS_DIR / "study.json"


def scored_rows(dataset, index, scores):
    rows = dataset.iloc[index].copy()
    rows["score"] = scores
    rows["event_time"] = pd.to_datetime(rows["event_time"], format="ISO8601", utc=True)
    return rows.sort_values(["session_id", "snapshot_index"])


def onnx_scores(path, features):
    session = ort.InferenceSession(str(path), providers=["CPUExecutionProvider"])
    output_name = find_probability_output(session)
    return session.run([output_name], {session.get_inputs()[0].name: features})[0][:, 1]


def reliability_bins(labels, scores):
    edges = np.linspace(0, 1, CALIBRATION_BINS + 1)
    bin_index = np.clip(np.digitize(scores, edges) - 1, 0, CALIBRATION_BINS - 1)
    bins = []
    total_gap = 0.0
    for number in range(CALIBRATION_BINS):
        in_bin = bin_index == number
        if not in_bin.any():
            continue
        mean_score = float(scores[in_bin].mean())
        abandon_rate = float(labels[in_bin].mean())
        total_gap += in_bin.sum() * abs(mean_score - abandon_rate)
        bins.append({
            "range": f"{edges[number]:.1f}-{edges[number + 1]:.1f}",
            "rows": int(in_bin.sum()),
            "mean_score": round(mean_score, 4),
            "abandon_rate": round(abandon_rate, 4),
        })
    return bins, float(total_gap / len(scores))


def calibration(labels, scores, base_rate):
    _, error = reliability_bins(labels, scores)
    return {
        "brier": round(float(brier_score_loss(labels, scores)), 4),
        "brier_base_rate": round(float(brier_score_loss(labels, np.full(len(labels), base_rate))), 4),
        "expected_calibration_error": round(error, 4),
    }


def risk_band(score, thresholds):
    low, medium, high = thresholds
    if score >= high:
        return "high"
    if score >= medium:
        return "medium"
    if score >= low:
        return "low"
    return "none"


def has_candidate(band, row):
    if band == "low":
        return row.cart_items > 0
    return row.cart_items > 0 or row.unique_products > 0


def replay_policy(rows, thresholds):
    interventions = {}
    for session_id, session in rows.groupby("session_id", sort=False):
        given = 0
        last_at = None
        for row in session.itertuples():
            if row.event_count < MIN_EVENTS or given >= MAX_PER_SESSION:
                continue
            if last_at is not None and (row.event_time - last_at).total_seconds() < COOLDOWN_SECONDS:
                continue
            band = risk_band(row.score, thresholds)
            if band == "none" or not has_candidate(band, row):
                continue
            given += 1
            last_at = row.event_time
        interventions[session_id] = given
    return pd.Series(interventions)


def share(mask):
    return round(float(mask.mean()), 4) if len(mask) else None


def policy_summary(rows, thresholds):
    counts = replay_policy(rows, thresholds)
    abandoned = rows.groupby("session_id")["label"].first().loc[counts.index] == 1
    reached = counts > 0
    bands = rows["score"].map(lambda score: risk_band(score, thresholds))
    abandoned_rows = rows["label"] == 1
    return {
        "thresholds": dict(zip(("low", "medium", "high"), thresholds)),
        "band_share": {band: share(bands == band) for band in BANDS},
        "band_abandon_rate": {band: share(rows.loc[bands == band, "label"] == 1) for band in BANDS},
        "band_recall": {band: share(bands[abandoned_rows] == band) for band in BANDS},
        "sessions_reached": share(reached),
        "abandoned_sessions_reached": share(reached[abandoned]),
        "converted_sessions_reached": share(reached[~abandoned]),
        "youden_j": round(float(reached[abandoned].mean() - reached[~abandoned].mean()), 4),
        "reached_sessions_abandon_rate": share(abandoned[reached]),
        "interventions_per_session": round(float(counts.mean()), 4),
    }


def threshold_grid(rows):
    return [
        policy_summary(rows, (low, medium, max(medium, HIGH_THRESHOLD)))
        for medium in MEDIUM_THRESHOLDS
        for low in LOW_THRESHOLDS
        if low <= medium
    ]


def persona_results(rows, proposed):
    reached = {
        "current": replay_policy(rows, CURRENT_THRESHOLDS) > 0,
        "proposed": replay_policy(rows, proposed) > 0,
    }
    results = []
    for persona, persona_rows in rows.groupby("persona"):
        sessions = persona_rows.groupby("session_id")["label"].first()
        both_classes = persona_rows["label"].nunique() == 2
        results.append({
            "persona": persona,
            "sessions": int(len(sessions)),
            "rows": int(len(persona_rows)),
            "abandon_rate": round(float(sessions.mean()), 4),
            "roc_auc": round(float(roc_auc_score(persona_rows["label"], persona_rows["score"])), 4) if both_classes else None,
            "pr_auc": round(float(average_precision_score(persona_rows["label"], persona_rows["score"])), 4) if both_classes else None,
            "mean_score": round(float(persona_rows["score"].mean()), 4),
            "reached_current": share(reached["current"].loc[sessions.index]),
            "reached_proposed": share(reached["proposed"].loc[sessions.index]),
        })
    return results


def model_comparison(test, previous_scores, base_rate):
    labels = test["label"].to_numpy()
    candidates = {"selected": test["score"].to_numpy(), "previous": previous_scores}
    return {
        name: {**compute_metrics(labels, scores), **calibration(labels, scores, base_rate)}
        for name, scores in candidates.items() if scores is not None
    }


def save_study_plots(selected, test, previous_scores, grid):
    curves = {}
    for name, scores in ((selected, test["score"].to_numpy()), ("previous model", previous_scores)):
        if scores is None:
            continue
        bins, _ = reliability_bins(test["label"].to_numpy(), scores)
        curves[name] = ([entry["mean_score"] for entry in bins], [entry["abandon_rate"] for entry in bins])
    plot_curve(
        curves,
        ("Mean risk score", "Observed abandonment rate", "Reliability curve (test sessions)"),
        REPORTS_DIR / f"calibration_{selected}.png", show_diagonal=True,
    )

    operating_points = {}
    for medium in MEDIUM_THRESHOLDS:
        points = [entry for entry in grid if entry["thresholds"]["medium"] == medium]
        operating_points[f"medium {medium:.2f}"] = (
            [entry["converted_sessions_reached"] for entry in points],
            [entry["abandoned_sessions_reached"] for entry in points],
        )
    plot_curve(
        operating_points,
        ("Converted sessions with an intervention", "Abandoned sessions with an intervention", "Threshold study (validation sessions)"),
        REPORTS_DIR / f"thresholds_{selected}.png",
    )


def print_study(study):
    print(f"\n{'low':>5}{'medium':>8}{'high':>6}{'abandoned':>11}{'converted':>11}{'J':>8}{'precision':>11}{'per session':>13}")
    for entry in study["threshold_grid"]:
        thresholds = entry["thresholds"]
        print(
            f"{thresholds['low']:>5.2f}{thresholds['medium']:>8.2f}{thresholds['high']:>6.2f}"
            f"{entry['abandoned_sessions_reached']:>11.3f}{entry['converted_sessions_reached']:>11.3f}{entry['youden_j']:>8.3f}"
            f"{entry['reached_sessions_abandon_rate'] or 0:>11.3f}{entry['interventions_per_session']:>13.3f}"
        )
    print(f"\nProposed thresholds (highest J on validation sessions): {study['proposed_thresholds']}")

    print(f"\n{'persona':<20}{'sessions':>9}{'abandon':>9}{'ROC-AUC':>9}{'PR-AUC':>8}{'current':>9}{'proposed':>10}")
    for entry in study["personas"]:
        roc_auc = f"{entry['roc_auc']:.3f}" if entry["roc_auc"] is not None else "-"
        pr_auc = f"{entry['pr_auc']:.3f}" if entry["pr_auc"] is not None else "-"
        print(
            f"{entry['persona']:<20}{entry['sessions']:>9}{entry['abandon_rate']:>9.3f}{roc_auc:>9}{pr_auc:>8}"
            f"{entry['reached_current']:>9.3f}{entry['reached_proposed']:>10.3f}"
        )

    print()
    for name, entry in study["comparison"].items():
        print(
            f"{name:<10} ROC-AUC {entry['roc_auc']:.4f}  PR-AUC {entry['pr_auc']:.4f}  Brier {entry['brier']:.4f}"
            f"  calibration error {entry['expected_calibration_error']:.4f}"
        )


def main():
    parser = argparse.ArgumentParser(description="Calibration, threshold and persona study for the trained model")
    parser.add_argument("--compare-with", type=Path, help="ONNX file of the previous model")
    args = parser.parse_args()

    if not BEST_MODEL_FILE.exists() or not METRICS_FILE.exists():
        raise SystemExit("Trained model not found. Run `python -m training.train` first.")
    selected = json.loads(METRICS_FILE.read_text())["selected"]
    model = joblib.load(BEST_MODEL_FILE)

    dataset = load_dataset()
    features, labels, groups = model_inputs(dataset)
    splits = split_by_session(features, labels, groups)
    base_rate = float(labels[splits["train"]].mean())
    validation = scored_rows(dataset, splits["validation"], model.predict_proba(features[splits["validation"]])[:, 1])
    test = scored_rows(dataset, splits["test"], model.predict_proba(features[splits["test"]])[:, 1])
    previous_scores = None
    if args.compare_with:
        previous_scores = onnx_scores(args.compare_with, test[FEATURE_NAMES].to_numpy(dtype="float32"))

    grid = threshold_grid(validation)
    proposed = tuple(max(grid, key=lambda entry: entry["youden_j"])["thresholds"].values())
    study = {
        "model": selected,
        "policy_rules": {"min_events": MIN_EVENTS, "max_per_session": MAX_PER_SESSION, "cooldown_seconds": COOLDOWN_SECONDS},
        "reliability_bins_test": reliability_bins(test["label"].to_numpy(), test["score"].to_numpy())[0],
        "comparison": model_comparison(test, previous_scores, base_rate),
        "proposed_thresholds": dict(zip(("low", "medium", "high"), proposed)),
        "validation_policy": {
            "current": policy_summary(validation, CURRENT_THRESHOLDS),
            "proposed": policy_summary(validation, proposed),
        },
        "test_policy": {
            "current": policy_summary(test, CURRENT_THRESHOLDS),
            "proposed": policy_summary(test, proposed),
        },
        "threshold_grid": grid,
        "personas": persona_results(test, proposed),
    }

    write_json(study, STUDY_FILE)
    save_study_plots(selected, test, previous_scores, grid)
    print_study(study)
    print(f"\nSaved {STUDY_FILE.relative_to(STUDY_FILE.parents[2])} and the study plots")


if __name__ == "__main__":
    main()
