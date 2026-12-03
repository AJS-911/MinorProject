import json

import matplotlib

matplotlib.use("Agg")

import matplotlib.pyplot as plt
from sklearn.metrics import (
    average_precision_score,
    confusion_matrix,
    f1_score,
    precision_recall_curve,
    precision_score,
    recall_score,
    roc_auc_score,
    roc_curve,
)

from src.config import REPORTS_DIR

CLASS_NAMES = ["converted", "abandoned"]


def predict_labels(probabilities, threshold):
    return (probabilities >= threshold).astype(int)


def compute_metrics(y_true, probabilities, threshold=0.5):
    predictions = predict_labels(probabilities, threshold)
    return {
        "roc_auc": round(float(roc_auc_score(y_true, probabilities)), 4),
        "pr_auc": round(float(average_precision_score(y_true, probabilities)), 4),
        "precision": round(float(precision_score(y_true, predictions, zero_division=0)), 4),
        "recall": round(float(recall_score(y_true, predictions, zero_division=0)), 4),
        "f1": round(float(f1_score(y_true, predictions, zero_division=0)), 4),
        "confusion_matrix": confusion_matrix(y_true, predictions, labels=[0, 1]).tolist(),
    }


def plot_curve(series, labels, path, show_diagonal=False):
    figure, axis = plt.subplots(figsize=(5, 4))
    for name, (x_values, y_values) in series.items():
        axis.plot(x_values, y_values, label=name)
    if show_diagonal:
        axis.plot([0, 1], [0, 1], linestyle="--", color="gray")
    axis.set(xlabel=labels[0], ylabel=labels[1], title=labels[2], ylim=(0, 1.02))
    if len(series) > 1:
        axis.legend()
    figure.tight_layout()
    figure.savefig(path, dpi=120)
    plt.close(figure)


def plot_confusion_matrix(model_name, matrix, path):
    figure, axis = plt.subplots(figsize=(4.5, 4))
    axis.imshow(matrix, cmap="Blues")
    axis.set(
        xticks=[0, 1], yticks=[0, 1], xticklabels=CLASS_NAMES, yticklabels=CLASS_NAMES,
        xlabel="Predicted", ylabel="Actual", title=f"Confusion matrix - {model_name}",
    )
    for row in range(2):
        for column in range(2):
            axis.text(column, row, matrix[row][column], ha="center", va="center")
    figure.tight_layout()
    figure.savefig(path, dpi=120)
    plt.close(figure)


def save_plots(model_name, y_true, probabilities, threshold=0.5):
    REPORTS_DIR.mkdir(parents=True, exist_ok=True)

    false_positive_rate, true_positive_rate, _ = roc_curve(y_true, probabilities)
    plot_curve(
        {model_name: (false_positive_rate, true_positive_rate)},
        ("False positive rate", "True positive rate", f"ROC curve - {model_name}"),
        REPORTS_DIR / f"roc_{model_name}.png", show_diagonal=True,
    )

    precision, recall, _ = precision_recall_curve(y_true, probabilities)
    plot_curve(
        {model_name: (recall, precision)},
        ("Recall", "Precision", f"Precision-recall curve - {model_name}"),
        REPORTS_DIR / f"pr_{model_name}.png",
    )

    matrix = confusion_matrix(y_true, predict_labels(probabilities, threshold), labels=[0, 1])
    plot_confusion_matrix(model_name, matrix, REPORTS_DIR / f"confusion_{model_name}.png")


def feature_importance(model, feature_names):
    estimator = model.steps[-1][1] if hasattr(model, "steps") else model
    if hasattr(estimator, "feature_importances_"):
        scores = estimator.feature_importances_
    else:
        scores = abs(estimator.coef_[0])

    ranked = sorted(zip(feature_names, scores), key=lambda pair: pair[1], reverse=True)
    return [{"feature": name, "importance": round(float(score), 4)} for name, score in ranked]


def write_json(data, path):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(data, indent=2) + "\n", newline="\n")
