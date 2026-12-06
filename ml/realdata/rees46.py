import argparse
import csv
import gzip
import io
import json
import random
from datetime import datetime, timedelta, timezone

import requests

from realdata.convert import Record, to_mira_events
from src.config import DATA_DIR, FEATURE_NAMES
from src.dataset import INFO_COLUMNS, session_rows

SOURCE_URL = "https://data.rees46.com/datasets/marketplace/2019-Oct.csv.gz"
DATASET_FILE = DATA_DIR / "rees46_dataset.csv"
SUMMARY_FILE = DATA_DIR / "rees46_summary.json"
RUPEES_PER_DOLLAR = 71
SESSION_GAP = timedelta(hours=1)
KINDS = {"cart": "cart", "remove_from_cart": "remove", "purchase": "purchase"}
MIN_EVENTS = 3
MAX_EVENTS = 300
SWEEP_EVERY = 100_000


def parse_time(text):
    return datetime.strptime(text, "%Y-%m-%d %H:%M:%S UTC").replace(tzinfo=timezone.utc)


def stream_rows(source):
    if source.startswith("https://"):
        response = requests.get(source, stream=True, timeout=60)
        response.raise_for_status()
        raw = response.raw
    else:
        raw = open(source, "rb")
    with gzip.GzipFile(fileobj=raw) as unzipped:
        yield from csv.DictReader(io.TextIOWrapper(unzipped, encoding="utf-8", newline=""))


def records_for(rows):
    records = []
    for timestamp, kind, product_id, price, category in rows:
        page = f"/product/{product_id}"
        if kind == "view":
            records.append(Record(timestamp, "page", page=page))
            records.append(Record(timestamp, "view", product_id, price, page=page, category=category))
        elif kind in KINDS:
            records.append(Record(timestamp, KINDS[kind], product_id, price, page=page, category=category))
    return records


class Converter:
    def __init__(self, writer, browse_sample, max_sessions, seed):
        self.writer = writer
        self.browse_sample = browse_sample
        self.max_sessions = max_sessions
        self.rng = random.Random(seed)
        self.open_sessions = {}
        self.counts = {"cart_sessions": 0, "browse_sessions": 0, "converted": 0, "skipped": 0, "rows": 0, "abandoned_rows": 0}

    def add(self, record):
        session = self.open_sessions.setdefault(record["user_session"], [])
        price = round(float(record["price"] or 0) * RUPEES_PER_DOLLAR)
        category = (record["category_code"] or "other").split(".")[0][:30]
        session.append((parse_time(record["event_time"]), record["event_type"], record["product_id"], price, category))

    def sweep(self, now, everything=False):
        finished = [key for key, rows in self.open_sessions.items() if everything or now - rows[-1][0] > SESSION_GAP]
        for key in finished:
            self.finish(key, self.open_sessions.pop(key))

    def finish(self, session_key, rows):
        kinds = {kind for _, kind, _, _, _ in rows}
        has_cart = "cart" in kinds
        browsing = not has_cart and sum(kind == "view" for _, kind, _, _, _ in rows) >= MIN_EVENTS
        keep = has_cart or (browsing and self.rng.random() < self.browse_sample)
        if not keep or len(rows) < MIN_EVENTS or len(rows) > MAX_EVENTS or self.done():
            self.counts["skipped"] += 1
            return

        events, converted = to_mira_events(records_for(rows))
        snapshot_rows = session_rows(f"rees46_{session_key}", "rees46", 0 if converted else 1, events)
        self.writer.writerows(snapshot_rows)
        self.counts["rows"] += len(snapshot_rows)
        self.counts["abandoned_rows"] += 0 if converted else len(snapshot_rows)
        self.counts["cart_sessions" if has_cart else "browse_sessions"] += 1
        self.counts["converted"] += converted

    def done(self):
        return self.counts["cart_sessions"] + self.counts["browse_sessions"] >= self.max_sessions


def convert(source, writer, max_events, max_sessions, browse_sample, seed):
    converter = Converter(writer, browse_sample, max_sessions, seed)
    last_time = None
    read = 0
    for record in stream_rows(source):
        if not record["user_session"]:
            continue
        converter.add(record)
        read += 1
        if read % SWEEP_EVERY == 0:
            last_time = parse_time(record["event_time"])
            converter.sweep(last_time)
            print(f"Read {read:,} events, kept {converter.counts['rows']:,} rows from "
                  f"{converter.counts['cart_sessions'] + converter.counts['browse_sessions']:,} sessions", flush=True)
        if read >= max_events or converter.done():
            break
    if last_time is not None:
        cutoff = last_time - SESSION_GAP
        converter.open_sessions = {key: rows for key, rows in converter.open_sessions.items() if rows[-1][0] < cutoff}
        converter.sweep(last_time, everything=True)
    return converter, read


def main():
    parser = argparse.ArgumentParser(description="Convert REES46 e-commerce events into MIRA snapshot rows")
    parser.add_argument("--source", default=SOURCE_URL, help="https URL or a local .csv.gz file")
    parser.add_argument("--max-events", type=int, default=6_000_000)
    parser.add_argument("--max-sessions", type=int, default=40_000)
    parser.add_argument("--browse-sample", type=float, default=0.1)
    parser.add_argument("--seed", type=int, default=46)
    args = parser.parse_args()

    DATA_DIR.mkdir(parents=True, exist_ok=True)
    with DATASET_FILE.open("w", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=INFO_COLUMNS + FEATURE_NAMES)
        writer.writeheader()
        converter, read = convert(args.source, writer, args.max_events, args.max_sessions, args.browse_sample, args.seed)

    counts = converter.counts
    sessions = counts["cart_sessions"] + counts["browse_sessions"]
    summary = {
        "source": args.source,
        "events_read": read,
        "sessions": sessions,
        **counts,
        "session_conversion_rate": round(counts["converted"] / max(sessions, 1), 4),
        "row_abandon_rate": round(counts["abandoned_rows"] / max(counts["rows"], 1), 4),
    }
    SUMMARY_FILE.write_text(json.dumps(summary, indent=2) + "\n")
    print(json.dumps(summary, indent=2))


if __name__ == "__main__":
    main()
