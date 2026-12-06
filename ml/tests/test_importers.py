import json
import unittest
from datetime import datetime, timedelta, timezone

from realdata import ga4, segment
from realdata.convert import Record, to_mira_events
from realdata.rees46 import records_for
from src.dataset import session_rows

START = datetime(2026, 12, 6, 10, 0, tzinfo=timezone.utc)


def types(events):
    return [event["event_type"] for event in events]


def ga4_event(name, seconds, params=None, items=None):
    event_params = [{"key": "ga_session_id", "value": {"int_value": 1733480000}}]
    for key, value in (params or {}).items():
        event_params.append({"key": key, "value": {"string_value": value}})
    return json.dumps({
        "event_name": name,
        "event_timestamp": str(int((START + timedelta(seconds=seconds)).timestamp() * 1_000_000)),
        "user_pseudo_id": "123.456",
        "event_params": event_params,
        "items": items or [],
    })


class ConvertTest(unittest.TestCase):
    def test_idle_cart_and_purchase(self):
        records = [
            Record(START, "page", page="/product/1"),
            Record(START, "view", "1", 500, page="/product/1"),
            Record(START + timedelta(seconds=10), "cart", "1", 500, quantity=2),
            Record(START + timedelta(seconds=100), "checkout", page="/checkout"),
            Record(START + timedelta(seconds=110), "purchase", page="/checkout"),
        ]
        events, converted = to_mira_events(records)
        self.assertTrue(converted)
        self.assertEqual(types(events), ["SESSION_START", "PAGE_VIEW", "PRODUCT_VIEW", "ADD_TO_CART", "IDLE",
                                         "CHECKOUT_START", "PURCHASE"])
        self.assertEqual(events[3]["metadata"], {"quantity": 2, "cart_items": 2, "cart_value": 1000})
        rows = session_rows("s1", "test", 0, events)
        self.assertEqual(rows[-1]["checkout_started"], 1)
        self.assertEqual(rows[-1]["idle_count"], 1)

    def test_abandoned_session_ends(self):
        events, converted = to_mira_events([Record(START, "page"), Record(START + timedelta(seconds=5), "search", query="kettle")])
        self.assertFalse(converted)
        self.assertEqual(types(events)[-1], "SESSION_END")
        self.assertEqual(events[2]["metadata"], {"query": "kettle"})

    def test_rees46_view_becomes_page_and_product_view(self):
        records = records_for([(START, "view", "42", 7100, "electronics"), (START, "cart", "42", 7100, "electronics")])
        self.assertEqual([record.kind for record in records], ["page", "view", "cart"])


class GA4Test(unittest.TestCase):
    def test_sessions_and_mapping(self):
        lines = [
            ga4_event("page_view", 0, {"page_location": "https://shop.example.com/product/9"}),
            ga4_event("view_item", 1, items=[{"item_id": "9", "price": 12.5, "item_category": "Apparel"}]),
            ga4_event("add_to_cart", 20, items=[{"item_id": "9", "price": 12.5, "quantity": 1}]),
            ga4_event("scroll", 25),
            ga4_event("begin_checkout", 40),
        ]
        sessions = ga4.load_sessions(lines, currency_rate=80)
        self.assertEqual(list(sessions), ["ga4_123.456_1733480000"])
        events, converted = to_mira_events(sessions["ga4_123.456_1733480000"])
        self.assertFalse(converted)
        self.assertEqual(types(events), ["SESSION_START", "PAGE_VIEW", "PRODUCT_VIEW", "ADD_TO_CART", "CHECKOUT_START", "SESSION_END"])
        self.assertEqual(events[1]["page"], "/product/9")
        self.assertEqual(events[2]["metadata"], {"category": "apparel", "price": 1000})


class SegmentTest(unittest.TestCase):
    def test_sessions_split_after_thirty_minutes(self):
        def message(kind, minutes, **fields):
            return json.dumps({"anonymousId": "anon-1", "timestamp": (START + timedelta(minutes=minutes)).isoformat(),
                               "type": kind, **fields})
        lines = [
            message("page", 0, properties={"path": "/"}),
            message("track", 1, event="Product Added", properties={"product_id": "p1", "price": 300, "quantity": 1}),
            message("track", 2, event="Order Completed", properties={"products": [{"product_id": "p1", "price": 300}]}),
            message("page", 90, properties={"path": "/"}),
        ]
        sessions = segment.load_sessions(lines)
        self.assertEqual(len(sessions), 2)
        first, converted = to_mira_events(sessions["segment_anon-1_0"])
        self.assertTrue(converted)
        self.assertEqual(first[-1]["metadata"]["cart_value"], 300)


if __name__ == "__main__":
    unittest.main()
