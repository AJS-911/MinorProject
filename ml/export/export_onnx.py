import json
from datetime import datetime

import joblib
import numpy as np
import onnxruntime as ort
import pandas as pd
from onnxmltools import convert_xgboost
from onnxmltools.convert.common.data_types import FloatTensorType as XGBoostFloatTensorType
from skl2onnx import convert_sklearn
from skl2onnx.common.data_types import FloatTensorType
from xgboost import XGBClassifier

from evaluation.evaluate import write_json
from src.config import BEST_MODEL_FILE, DATASET_FILE, FEATURE_NAMES, METADATA_FILE, METRICS_FILE, ONNX_FILE

VERIFY_ROWS = 2000
MAX_ALLOWED_DIFFERENCE = 1e-4


def convert_model(model, feature_count):
    if isinstance(model, XGBClassifier):
        input_type = [("input", XGBoostFloatTensorType([None, feature_count]))]
        return convert_xgboost(model, initial_types=input_type)

    classifier = model.steps[-1][1] if hasattr(model, "steps") else model
    input_type = [("input", FloatTensorType([None, feature_count]))]
    return convert_sklearn(model, initial_types=input_type, options={id(classifier): {"zipmap": False}})


def find_probability_output(session):
    for output in session.get_outputs():
        if len(output.shape) == 2 and output.shape[1] == 2:
            return output.name
    raise SystemExit("Could not find the probability output in the ONNX model")


def verify_export(model, sample):
    session = ort.InferenceSession(str(ONNX_FILE), providers=["CPUExecutionProvider"])
    input_name = session.get_inputs()[0].name
    output_name = find_probability_output(session)

    onnx_probabilities = session.run([output_name], {input_name: sample})[0][:, 1]
    python_probabilities = model.predict_proba(sample)[:, 1]
    max_difference = float(np.max(np.abs(onnx_probabilities - python_probabilities)))

    if max_difference >= MAX_ALLOWED_DIFFERENCE:
        raise SystemExit(
            f"ONNX output differs from the Python model by {max_difference:.6f}. "
            "Check that the xgboost and onnxmltools versions are compatible."
        )
    return input_name, output_name, max_difference


def build_metadata(report, input_name, output_name, max_difference):
    selected = report["selected"]
    trained_at = datetime.fromisoformat(report["created_at"])
    return {
        "version": f"{selected}-{trained_at:%Y%m%d-%H%M}",
        "algorithm": selected,
        "feature_names": FEATURE_NAMES,
        "input_name": input_name,
        "output_name": output_name,
        "trained_at": report["created_at"],
        "training_rows": report["dataset"]["train_rows"],
        "metrics": report["candidates"][selected]["test"],
        "candidates": report["candidates"],
        "feature_importance": report["feature_importance"],
        "dataset": report["dataset"],
        "onnx_max_difference": max_difference,
    }


def main():
    if not BEST_MODEL_FILE.exists() or not METRICS_FILE.exists():
        raise SystemExit("Trained model not found. Run `python -m training.train` first.")

    model = joblib.load(BEST_MODEL_FILE)
    report = json.loads(METRICS_FILE.read_text())

    onnx_model = convert_model(model, len(FEATURE_NAMES))
    ONNX_FILE.write_bytes(onnx_model.SerializeToString())

    dataset = pd.read_csv(DATASET_FILE)
    sample = dataset[FEATURE_NAMES].head(VERIFY_ROWS).to_numpy(dtype="float32")
    input_name, output_name, max_difference = verify_export(model, sample)
    print(f"ONNX verification passed (max difference {max_difference:.2e} on {len(sample)} rows)")

    metadata = build_metadata(report, input_name, output_name, max_difference)
    write_json(metadata, METADATA_FILE)
    print(f"Exported {metadata['version']} to {ONNX_FILE.name} and {METADATA_FILE.name}")


if __name__ == "__main__":
    main()
