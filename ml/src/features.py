from src.config import ACTIVITY_EVENTS

MAX_VIEWED_PRODUCTS = 50


def whole_number(metadata, key):
    value = metadata.get(key)
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        return None
    if value != int(value):
        return None
    return int(value)


def seconds_between(now, then, missing):
    if then is None:
        return missing
    return (now - then).total_seconds()


class SessionState:
    def __init__(self):
        self.status = "active"
        self.started_at = None
        self.last_event_at = None
        self.last_event_type = ""
        self.last_activity_at = None
        self.total_events = 0
        self.event_count = 0
        self.page_views = 0
        self.products_viewed = 0
        self.viewed_product_ids = []
        self.click_count = 0
        self.search_count = 0
        self.idle_count = 0
        self.exit_intents = 0
        self.cart_items = 0
        self.cart_value = 0
        self.cart_additions = 0
        self.cart_removals = 0
        self.cart_updates = 0
        self.checkout_started_at = None
        self.checkout_exits = 0
        self.last_product_view_at = None
        self.last_cart_change_at = None

    def apply(self, event):
        event_type = event["event_type"]
        timestamp = event["timestamp"]

        self.total_events += 1
        if self.started_at is None:
            self.started_at = timestamp
        self.last_event_at = timestamp
        self.last_event_type = event_type

        if event_type in ACTIVITY_EVENTS:
            self.event_count += 1
            self.last_activity_at = timestamp

        if event_type == "PAGE_VIEW":
            self.page_views += 1
        elif event_type == "PRODUCT_VIEW":
            self.products_viewed += 1
            self.remember_product(event["product_id"])
            self.last_product_view_at = timestamp
        elif event_type == "PRODUCT_CLICK":
            self.click_count += 1
        elif event_type == "SEARCH":
            self.search_count += 1
        elif event_type == "ADD_TO_CART":
            self.cart_additions += 1
            self.change_cart(event)
        elif event_type == "REMOVE_FROM_CART":
            self.cart_removals += 1
            self.change_cart(event)
        elif event_type == "CART_UPDATE":
            self.cart_updates += 1
            self.change_cart(event)
        elif event_type == "CHECKOUT_START":
            if self.checkout_started_at is None:
                self.checkout_started_at = timestamp
            self.set_cart_totals(event)
        elif event_type == "CHECKOUT_EXIT":
            self.checkout_exits += 1
        elif event_type == "PURCHASE":
            self.status = "converted"
            self.set_cart_totals(event)
        elif event_type == "IDLE":
            self.idle_count += 1
        elif event_type == "EXIT_INTENT":
            self.exit_intents += 1

    def change_cart(self, event):
        self.set_cart_totals(event)
        self.last_cart_change_at = event["timestamp"]

    def set_cart_totals(self, event):
        metadata = event.get("metadata") or {}
        items = whole_number(metadata, "cart_items")
        value = whole_number(metadata, "cart_value")
        if items is not None:
            self.cart_items = items
        if value is not None:
            self.cart_value = value

    def remember_product(self, product_id):
        self.viewed_product_ids = [pid for pid in self.viewed_product_ids if pid != product_id]
        self.viewed_product_ids.append(product_id)
        if len(self.viewed_product_ids) > MAX_VIEWED_PRODUCTS:
            self.viewed_product_ids = self.viewed_product_ids[1:]

    def session_stage(self):
        if self.checkout_started_at is not None:
            return 3
        if self.cart_items > 0:
            return 2
        if self.products_viewed > 0:
            return 1
        return 0

    def extract(self):
        now = self.last_event_at
        duration = seconds_between(now, self.started_at, 0.0)
        minutes = max(duration, 1) / 60
        unique_products = len(self.viewed_product_ids)
        additions_and_removals = self.cart_additions + self.cart_removals

        return {
            "session_duration_sec": duration,
            "event_count": self.event_count,
            "events_per_minute": self.event_count / minutes,
            "page_views": self.page_views,
            "products_viewed": self.products_viewed,
            "unique_products": unique_products,
            "product_repetition": (self.products_viewed - unique_products) / max(self.products_viewed, 1),
            "click_count": self.click_count,
            "search_count": self.search_count,
            "searches_per_minute": self.search_count / minutes,
            "cart_items": self.cart_items,
            "cart_value": self.cart_value,
            "cart_additions": self.cart_additions,
            "cart_removals": self.cart_removals,
            "cart_changes": additions_and_removals + self.cart_updates,
            "cart_instability": additions_and_removals / max(self.cart_items, 1),
            "checkout_started": 1 if self.checkout_started_at is not None else 0,
            "checkout_duration_sec": seconds_between(now, self.checkout_started_at, 0.0),
            "checkout_exits": self.checkout_exits,
            "idle_count": self.idle_count,
            "exit_intents": self.exit_intents,
            "time_since_last_activity_sec": seconds_between(now, self.last_activity_at, 0.0),
            "time_since_product_view_sec": seconds_between(now, self.last_product_view_at, -1.0),
            "time_since_cart_change_sec": seconds_between(now, self.last_cart_change_at, -1.0),
            "session_stage": self.session_stage(),
        }
