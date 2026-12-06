import json
import os
from pathlib import Path

from dotenv import load_dotenv

ML_DIR = Path(__file__).resolve().parent.parent
REPO_DIR = ML_DIR.parent

load_dotenv(ML_DIR / ".env")

DATABASE_URL = os.getenv("DATABASE_URL", "")
API_URL = os.getenv("API_URL", "http://localhost:8080")
ADMIN_USERNAME = os.getenv("ADMIN_USERNAME", "")
ADMIN_PASSWORD = os.getenv("ADMIN_PASSWORD", "")

DATA_DIR = ML_DIR / "data"
DATASET_FILE = DATA_DIR / "dataset.csv"
SIMULATION_LOG_FILE = DATA_DIR / "simulated_sessions.csv"
MODELS_DIR = ML_DIR / "models"
BEST_MODEL_FILE = MODELS_DIR / "best_model.joblib"
ONNX_FILE = MODELS_DIR / "mira_risk_model.onnx"
METADATA_FILE = MODELS_DIR / "model_metadata.json"
REPORTS_DIR = ML_DIR / "evaluation" / "reports"
METRICS_FILE = REPORTS_DIR / "metrics.json"
FEATURES_FILE = REPO_DIR / "schemas" / "features.json"
PARITY_FILE = REPO_DIR / "tests" / "fixtures" / "feature_parity.json"
BASE_MODEL_DIR = MODELS_DIR / "base"
BASE_BOOSTER_FILE = BASE_MODEL_DIR / "rees46_xgboost.json"
BASE_REPORT_FILE = BASE_MODEL_DIR / "rees46_report.json"
SITE_MODELS_DIR = MODELS_DIR / "sites"

FEATURE_NAMES = json.loads(FEATURES_FILE.read_text())["features"]

ACTIVITY_EVENTS = {
    "SESSION_START", "PAGE_VIEW", "PRODUCT_VIEW", "SEARCH", "PRODUCT_CLICK",
    "ADD_TO_CART", "REMOVE_FROM_CART", "CART_UPDATE", "CHECKOUT_START",
    "CHECKOUT_EXIT", "PURCHASE",
}

MODEL_EVENTS = {
    "PAGE_VIEW", "PRODUCT_VIEW", "SEARCH", "PRODUCT_CLICK", "ADD_TO_CART",
    "REMOVE_FROM_CART", "CART_UPDATE", "CHECKOUT_START", "CHECKOUT_EXIT", "IDLE", "EXIT_INTENT",
}
