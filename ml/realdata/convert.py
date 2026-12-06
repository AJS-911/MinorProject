from dataclasses import dataclass
from datetime import timedelta

IDLE_SECONDS = 30
SESSION_GAP = timedelta(minutes=30)


@dataclass
class Record:
    timestamp: object
    kind: str
    product_id: str = ""
    price: int = 0
    quantity: int = 1
    page: str = "/"
    query: str = ""
    category: str = "other"


def event(event_type, timestamp, page, product_id="", metadata=None):
    return {"event_type": event_type, "timestamp": timestamp, "page": page, "product_id": product_id, "metadata": metadata or {}}


def cart_totals(cart):
    return {
        "cart_items": sum(quantity for _, quantity in cart.values()),
        "cart_value": sum(price * quantity for price, quantity in cart.values()),
    }


def to_mira_events(records):
    records = sorted(records, key=lambda record: record.timestamp)
    events = [event("SESSION_START", records[0].timestamp, records[0].page)]
    cart = {}
    previous = records[0].timestamp
    for record in records:
        if (record.timestamp - previous).total_seconds() > IDLE_SECONDS:
            events.append(event("IDLE", previous + timedelta(seconds=IDLE_SECONDS), events[-1]["page"],
                                metadata={"idle_seconds": IDLE_SECONDS}))
        at, page, product_id = record.timestamp, record.page, record.product_id
        if record.kind == "page":
            events.append(event("PAGE_VIEW", at, page))
        elif record.kind == "view":
            events.append(event("PRODUCT_VIEW", at, page, product_id, {"category": record.category, "price": record.price}))
        elif record.kind == "click":
            events.append(event("PRODUCT_CLICK", at, page, product_id))
        elif record.kind == "search":
            events.append(event("SEARCH", at, page, metadata={"query": record.query[:50]}))
        elif record.kind == "cart":
            quantity = cart.get(product_id, (record.price, 0))[1] + max(record.quantity, 1)
            cart[product_id] = (record.price, quantity)
            events.append(event("ADD_TO_CART", at, page, product_id, {"quantity": quantity, **cart_totals(cart)}))
        elif record.kind == "remove" and product_id in cart:
            del cart[product_id]
            events.append(event("REMOVE_FROM_CART", at, page, product_id, {"quantity": 0, **cart_totals(cart)}))
        elif record.kind == "checkout":
            events.append(event("CHECKOUT_START", at, page, metadata=cart_totals(cart)))
        elif record.kind == "purchase":
            events.append(event("PURCHASE", at, page, metadata={**cart_totals(cart), "payment_method": "card"}))
            return events, True
        previous = record.timestamp
    events.append(event("SESSION_END", previous + timedelta(seconds=5), events[-1]["page"]))
    return events, False


def split_by_gap(records):
    records = sorted(records, key=lambda record: record.timestamp)
    sessions, current = [], []
    for record in records:
        if current and record.timestamp - current[-1].timestamp > SESSION_GAP:
            sessions.append(current)
            current = []
        current.append(record)
    if current:
        sessions.append(current)
    return sessions
