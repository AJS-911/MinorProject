from datetime import datetime, timezone

import joblib
import pandas as pd
from sklearn.ensemble import RandomForestClassifier
from sklearn.linear_model import LogisticRegression
from sklearn.model_selection import GroupShuffleSplit
from sklearn.pipeline import Pipeline
from sklearn.preprocessing import StandardScaler
from xgboost import XGBClassifier

from evaluation.evaluate import compute_metrics, feature_importance, save_plots, write_json
from src.config import BEST_MODEL_FILE, DATASET_FILE, FEATURE_NAMES, METRICS_FILE, MODELS_DIR

RANDOM_STATE = 42


def load_dataset():
    if not DATASET_FILE.exists():
        raise SystemExit("Dataset not found. Run `python -m src.dataset` first.")
    dataset = pd.read_csv(DATASET_FILE)
    features = dataset[FEATURE_NAMES].to_numpy(dtype="float32")
    labels = dataset["label"].to_numpy()
    groups = dataset["session_id"].to_numpy()
    return features, labels, groups


def split_by_session(features, labels, groups):
    first_split = GroupShuffleSplit(n_splits=1, test_size=0.30, random_state=RANDOM_STATE)
    train_index, rest_index = next(first_split.split(features, labels, groups))

    second_split = GroupShuffleSplit(n_splits=1, test_size=0.50, random_state=RANDOM_STATE)
    validation_part, test_part = next(second_split.split(features[rest_index], labels[rest_index], groups[rest_index]))

    splits = {
        "train": train_index,
        "validation": rest_index[validation_part],
        "test": rest_index[test_part],
    }

    session_sets = [set(groups[index]) for index in splits.values()]
    if session_sets[0] & session_sets[1] or session_sets[0] & session_sets[2] or session_sets[1] & session_sets[2]:
        raise SystemExit("A session appears in more than one split")
    return splits


def build_candidates(train_labels):
    negatives = int((train_labels == 0).sum())
    positives = int((train_labels == 1).sum())
    return {
        "logistic_regression": Pipeline([
            ("scaler", StandardScaler()),
            ("model", LogisticRegression(max_iter=1000, class_weight="balanced")),
        ]),
        "random_forest": RandomForestClassifier(
            n_estimators=200, max_depth=10, min_samples_leaf=5,
            class_weight="balanced", random_state=RANDOM_STATE, n_jobs=-1,
        ),
        "xgboost": XGBClassifier(
            n_estimators=300, max_depth=5, learning_rate=0.05, subsample=0.9, colsample_bytree=0.9,
            scale_pos_weight=negatives / positives, eval_metric="logloss", random_state=RANDOM_STATE,
        ),
    }


def describe_dataset(labels, groups, splits):
    summary = {
        "rows": int(len(labels)),
        "sessions": int(len(set(groups))),
        "positive_rate": round(float(labels.mean()), 4),
    }
    for name, index in splits.items():
        summary[f"{name}_rows"] = int(len(index))
        summary[f"{name}_sessions"] = int(len(set(groups[index])))
    return summary


def print_comparison(results, selected):
    print(f"\n{'model':<22}{'split':<12}{'ROC-AUC':>9}{'PR-AUC':>9}{'precision':>11}{'recall':>9}{'F1':>8}")
    for name, splits in results.items():
        for split_name, metrics in splits.items():
            print(
                f"{name:<22}{split_name:<12}{metrics['roc_auc']:>9.4f}{metrics['pr_auc']:>9.4f}"
                f"{metrics['precision']:>11.4f}{metrics['recall']:>9.4f}{metrics['f1']:>8.4f}"
            )
    print(f"\nSelected model: {selected} (highest validation PR-AUC)")


def main():
    features, labels, groups = load_dataset()
    splits = split_by_session(features, labels, groups)
    train_x, train_y = features[splits["train"]], labels[splits["train"]]

    results = {}
    trained_models = {}
    for name, model in build_candidates(train_y).items():
        print(f"Training {name}...")
        model.fit(train_x, train_y)
        trained_models[name] = model

        results[name] = {}
        for split_name in ("validation", "test"):
            index = splits[split_name]
            probabilities = model.predict_proba(features[index])[:, 1]
            results[name][split_name] = compute_metrics(labels[index], probabilities)
        save_plots(name, labels[splits["test"]], model.predict_proba(features[splits["test"]])[:, 1])

    selected = max(results, key=lambda name: (results[name]["validation"]["pr_auc"], results[name]["validation"]["roc_auc"]))

    MODELS_DIR.mkdir(parents=True, exist_ok=True)
    joblib.dump(trained_models[selected], BEST_MODEL_FILE)
    write_json({
        "created_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
        "dataset": describe_dataset(labels, groups, splits),
        "candidates": results,
        "selected": selected,
        "threshold": 0.5,
        "feature_importance": feature_importance(trained_models[selected], FEATURE_NAMES),
    }, METRICS_FILE)

    print_comparison(results, selected)
    print(f"Saved {BEST_MODEL_FILE.name} and {METRICS_FILE.relative_to(METRICS_FILE.parents[2])}")


if __name__ == "__main__":
    main()
