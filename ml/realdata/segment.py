import json
from datetime import datetime

from realdata.convert import Record, split_by_gap

KINDS = {
    "Product Viewed": "view",
    "Product Clicked": "click",
    "Products Searched": "search",
    "Product Added": "cart",
    "Product Removed": "remove",
    "Checkout Started": "checkout",
    "Order Completed": "purchase",
}


def to_record(message, currency_rate):
    if message.get("type") == "page":
        kind = "page"
    else:
        kind = KINDS.get(message.get("event"))
    if kind is None:
        return None
    properties = message.get("properties") or {}
    product = (properties.get("products") or [properties])[0]
    page = properties.get("path") or ((message.get("context") or {}).get("page") or {}).get("path") or "/"
    return Record(
        timestamp=datetime.fromisoformat(message["timestamp"].replace("Z", "+00:00")),
        kind=kind,
        product_id=str(product.get("product_id") or "")[:32],
        price=round(float(product.get("price") or 0) * currency_rate),
        quantity=int(product.get("quantity") or 1),
        page=str(page)[:200],
        query=str(properties.get("query") or ""),
        category=str(product.get("category") or "other").lower()[:30],
    )


def load_sessions(lines, currency_rate=1.0):
    by_visitor = {}
    for line in lines:
        if not line.strip():
            continue
        message = json.loads(line)
        record = to_record(message, currency_rate)
        visitor = message.get("anonymousId") or message.get("userId")
        if record is not None and visitor:
            by_visitor.setdefault(visitor, []).append(record)

    sessions = {}
    for visitor, records in by_visitor.items():
        for number, session in enumerate(split_by_gap(records)):
            sessions[f"segment_{visitor}_{number}"] = session
    return sessions
