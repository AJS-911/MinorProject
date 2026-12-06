import json
from datetime import datetime, timezone
from urllib.parse import urlparse

from realdata.convert import Record

KINDS = {
    "page_view": "page",
    "view_item": "view",
    "select_item": "click",
    "view_search_results": "search",
    "search": "search",
    "add_to_cart": "cart",
    "remove_from_cart": "remove",
    "begin_checkout": "checkout",
    "purchase": "purchase",
}


def parameter(event, key):
    for entry in event.get("event_params") or []:
        if entry.get("key") == key:
            value = entry.get("value") or {}
            for field in ("string_value", "int_value", "double_value", "float_value"):
                if value.get(field) is not None:
                    return value[field]
    return None


def to_record(event, currency_rate):
    kind = KINDS.get(event.get("event_name"))
    if kind is None:
        return None
    timestamp = datetime.fromtimestamp(int(event["event_timestamp"]) / 1_000_000, tz=timezone.utc)
    location = parameter(event, "page_location") or "/"
    item = (event.get("items") or [{}])[0]
    return Record(
        timestamp=timestamp,
        kind=kind,
        product_id=str(item.get("item_id") or "")[:32],
        price=round(float(item.get("price") or 0) * currency_rate),
        quantity=int(item.get("quantity") or 1),
        page=(urlparse(str(location)).path or "/")[:200],
        query=str(parameter(event, "search_term") or ""),
        category=str(item.get("item_category") or "other").lower()[:30],
    )


def load_sessions(lines, currency_rate=1.0):
    sessions = {}
    for line in lines:
        if not line.strip():
            continue
        event = json.loads(line)
        session_number = parameter(event, "ga_session_id")
        record = to_record(event, currency_rate)
        if record is None or session_number is None:
            continue
        sessions.setdefault(f"ga4_{event['user_pseudo_id']}_{session_number}", []).append(record)
    return sessions
