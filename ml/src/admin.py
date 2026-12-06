import requests

from src.config import ADMIN_PASSWORD, ADMIN_USERNAME


def admin_session(api_url):
    if not ADMIN_USERNAME or not ADMIN_PASSWORD:
        raise SystemExit("ADMIN_USERNAME and ADMIN_PASSWORD must be set in ml/.env or the environment.")
    http = requests.Session()
    response = http.post(
        f"{api_url}/api/v1/admin/login", json={"username": ADMIN_USERNAME, "password": ADMIN_PASSWORD}, timeout=10,
    )
    response.raise_for_status()
    http.headers["Authorization"] = f"Bearer {response.json()['token']}"
    return http


def find_site(http, api_url, site_id):
    response = http.get(f"{api_url}/api/v1/admin/sites", timeout=10)
    response.raise_for_status()
    for site in response.json():
        if site["site_id"] == site_id:
            return site
    raise SystemExit(f"Site {site_id} does not exist.")


def save_settings(http, api_url, site, settings):
    body = {
        "name": site["name"],
        "allowed_origins": site["allowed_origins"],
        "settings": settings,
        "webhook_url": site["webhook_url"],
    }
    response = http.put(f"{api_url}/api/v1/admin/sites/{site['site_id']}", json=body, timeout=10)
    if not response.ok:
        raise SystemExit(f"Could not save the settings: {response.text}")
