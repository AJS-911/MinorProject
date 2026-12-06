import json
from datetime import datetime, timezone

import pandas as pd
from xgboost import XGBClassifier

from evaluation.evaluate import compute_metrics, feature_importance, write_json
from evaluation.study import calibration
from realdata.rees46 import DATASET_FILE, SUMMARY_FILE
from src.config import BASE_BOOSTER_FILE, BASE_MODEL_DIR, BASE_REPORT_FILE, FEATURE_NAMES
from training.train import RANDOM_STATE, describe_dataset, model_inputs, split_by_session

BASE_PARAMETERS = {
    "n_estimators": 600,
    "max_depth": 6,
    "learning_rate": 0.05,
    "subsample": 0.9,
    "colsample_bytree": 0.9,
    "eval_metric": "logloss",
    "early_stopping_rounds": 40,
    "random_state": RANDOM_STATE,
}


def train_base(features, labels, splits):
    model = XGBClassifier(**BASE_PARAMETERS)
    model.fit(
        features[splits["train"]], labels[splits["train"]],
        eval_set=[(features[splits["validation"]], labels[splits["validation"]])], verbose=False,
    )
    return model


def evaluate_splits(model, features, labels, splits):
    base_rate = float(labels[splits["train"]].mean())
    results = {}
    for name in ("validation", "test"):
        index = splits[name]
        scores = model.predict_proba(features[index])[:, 1]
        results[name] = {**compute_metrics(labels[index], scores), **calibration(labels[index], scores, base_rate)}
    return results


def main():
    if not DATASET_FILE.exists():
        raise SystemExit("REES46 dataset not found. Run `python -m realdata.rees46` first.")
    dataset = pd.read_csv(DATASET_FILE)
    features, labels, groups = model_inputs(dataset)
    splits = split_by_session(features, labels, groups)

    print(f"Training the base model on {len(splits['train']):,} REES46 rows...")
    model = train_base(features, labels, splits)
    BASE_MODEL_DIR.mkdir(parents=True, exist_ok=True)
    model.get_booster().save_model(BASE_BOOSTER_FILE)

    report = {
        "created_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "source": "REES46 multi-category store, October 2019 (first days), via data.rees46.com",
        "conversion": json.loads(SUMMARY_FILE.read_text()) if SUMMARY_FILE.exists() else None,
        "dataset": describe_dataset(labels, groups, splits),
        "parameters": {key: value for key, value in BASE_PARAMETERS.items() if key != "random_state"},
        "trees": int(model.get_booster().num_boosted_rounds()),
        "metrics": evaluate_splits(model, features, labels, splits),
        "feature_importance": feature_importance(model, FEATURE_NAMES),
    }
    write_json(report, BASE_REPORT_FILE)
    for name, metrics in report["metrics"].items():
        print(f"{name:<11} ROC-AUC {metrics['roc_auc']:.4f}  PR-AUC {metrics['pr_auc']:.4f}  Brier {metrics['brier']:.4f}")
    print(f"Saved {BASE_BOOSTER_FILE.name} ({report['trees']} trees) and {BASE_REPORT_FILE.name}")


if __name__ == "__main__":
    main()
