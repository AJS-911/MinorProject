import argparse
import json

from sites.finetune import register
from src.config import API_URL, SITE_MODELS_DIR


def main():
    parser = argparse.ArgumentParser(description="Upload a saved site model (models/sites/<site>) to an API")
    parser.add_argument("--site", required=True)
    parser.add_argument("--activate", action="store_true", help="serve the model for the site right away")
    parser.add_argument("--api-url", default=API_URL)
    args = parser.parse_args()

    folder = SITE_MODELS_DIR / args.site
    if not (folder / "model.onnx").exists():
        raise SystemExit(f"No saved model in {folder}. Run `python -m sites.finetune --site {args.site}` first.")
    metadata = json.loads((folder / "metadata.json").read_text())
    register(args.api_url, metadata, (folder / "model.onnx").read_bytes(), args.activate)


if __name__ == "__main__":
    main()
