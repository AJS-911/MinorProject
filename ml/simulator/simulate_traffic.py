import argparse
import csv
import random
import time
import uuid
from collections import Counter
from datetime import datetime, timedelta, timezone
from pathlib import Path

import requests

from simulator.personas import PERSONAS, plan_session
from src.config import API_URL, SIMULATION_LOG_FILE

CRITICAL_EVENTS = {
    "SESSION_START", "REMOVE_FROM_CART", "CHECKOUT_START", "CHECKOUT_EXIT", "PURCHASE", "IDLE", "SESSION_END",
}
BATCH_SIZE = 10
MAX_ATTEMPTS = 5
LOG_COLUMNS = ["session_id", "persona", "planned_outcome"]


class SessionClosed(Exception):
    pass


def load_products(http, api_url):
    response = http.get(f"{api_url}/api/v1/products", params={"sort": "rating"}, timeout=10)
    response.raise_for_status()
    return response.json()


def create_session(http, api_url):
    body = {"anonymous_user_id": f"anon_{uuid.uuid4()}"}
    response = post_with_retry(http, f"{api_url}/api/v1/sessions", body, headers={})
    return response["session_id"], response["token"]


def post_with_retry(http, url, body, headers):
    for attempt in range(1, MAX_ATTEMPTS + 1):
        response = http.post(url, json=body, headers=headers, timeout=10)
        if response.status_code in (200, 201):
            return response.json()
        if response.status_code == 409:
            raise SessionClosed()
        if response.status_code == 429 or response.status_code >= 500:
            wait_seconds = float(response.headers.get("Retry-After", attempt))
            print(f"  server answered {response.status_code}, waiting {wait_seconds:.0f}s")
            time.sleep(wait_seconds)
            continue
        raise RuntimeError(f"request failed with {response.status_code}: {response.text}")
    raise RuntimeError("request kept failing after retries")


def shift_to_now(events):
    offset = datetime.now(timezone.utc) - timedelta(seconds=2) - events[-1]["timestamp"]
    for event in events:
        event["timestamp"] += offset


def format_time(timestamp):
    return timestamp.isoformat(timespec="milliseconds").replace("+00:00", "Z")


def to_api_event(event, session_id):
    return {
        "event_id": f"evt_{uuid.uuid4()}",
        "session_id": session_id,
        "event_type": event["event_type"],
        "timestamp": format_time(event["timestamp"]),
        "page": event["page"],
        "product_id": event["product_id"],
        "metadata": event["metadata"],
    }


def feedback_events(intervention, last_event, session_id, clicked):
    metadata = {"intervention_id": intervention["intervention_id"], "intervention_type": intervention["type"]}
    outcome = "INTERVENTION_CLICKED" if clicked else "INTERVENTION_DISMISSED"
    feedback = []
    for delay, event_type in ((0.5, "INTERVENTION_SHOWN"), (1.0, outcome)):
        feedback.append({
            "event_id": f"evt_{uuid.uuid4()}",
            "session_id": session_id,
            "event_type": event_type,
            "timestamp": format_time(last_event["timestamp"] + timedelta(seconds=delay)),
            "page": last_event["page"],
            "metadata": metadata,
        })
    return feedback


class SessionRun:
    def __init__(self, http, api_url, rng, intervention_effect):
        self.http = http
        self.api_url = api_url
        self.rng = rng
        self.intervention_effect = intervention_effect

    def run(self, session_id, token, persona, will_buy, journey):
        events = journey.events
        shift_to_now(events)
        headers = {"Authorization": f"Bearer {token}"}
        url = f"{self.api_url}/api/v1/events"

        converted = will_buy
        batch = []
        index = 0
        while index < len(events):
            event = events[index]
            index += 1
            batch.append(to_api_event(event, session_id))
            if event["event_type"] not in CRITICAL_EVENTS and len(batch) < BATCH_SIZE and index < len(events):
                continue

            response = post_with_retry(self.http, url, {"events": batch}, headers)
            batch = []
            intervention = response.get("intervention")
            if intervention:
                clicked = self.rng.random() < PERSONAS[persona]["click_probability"]
                post_with_retry(self.http, url, {"events": feedback_events(intervention, event, session_id, clicked)}, headers)
                leave_not_sent = index < len(events) and events[-1]["event_type"] == "SESSION_END"
                if clicked and not converted and leave_not_sent and self.rng.random() < self.intervention_effect:
                    journey.buy_instead_of_leaving()
                    converted = True
        return converted


def outcome_name(converted):
    return "converted" if converted else "abandoned"


def simulate(session_count, seed, api_url, intervention_effect, log_file):
    rng = random.Random(seed)
    http = requests.Session()
    products = load_products(http, api_url)
    session_run = SessionRun(http, api_url, rng, intervention_effect)
    outcomes = Counter()

    new_log = not log_file.exists()
    log_file.parent.mkdir(parents=True, exist_ok=True)
    with log_file.open("a", newline="") as handle:
        log = csv.writer(handle)
        if new_log:
            log.writerow(LOG_COLUMNS)

        for number in range(1, session_count + 1):
            persona, will_buy, journey = plan_session(products, rng)
            session_id, token = create_session(http, api_url)
            log.writerow([session_id, persona, outcome_name(will_buy)])
            try:
                converted = session_run.run(session_id, token, persona, will_buy, journey)
            except SessionClosed:
                print("  a session was closed early")
                converted = will_buy
            outcomes[(persona, outcome_name(converted))] += 1

            if number % 100 == 0:
                print(f"Simulated {number}/{session_count} sessions")

    return outcomes


def print_outcomes(outcomes):
    print("\nPersona              converted  abandoned")
    for persona in sorted({persona for persona, _ in outcomes}):
        print(f"{persona:<20} {outcomes[(persona, 'converted')]:>9}  {outcomes[(persona, 'abandoned')]:>9}")


def main():
    parser = argparse.ArgumentParser(description="Send simulated shopping sessions through the MIRA API")
    parser.add_argument("--sessions", type=int, default=1000)
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--api-url", default=API_URL)
    parser.add_argument("--intervention-effect", type=float, default=0.15)
    parser.add_argument("--log-file", type=Path, default=SIMULATION_LOG_FILE)
    args = parser.parse_args()

    started = time.time()
    outcomes = simulate(args.sessions, args.seed, args.api_url, args.intervention_effect, args.log_file)
    print_outcomes(outcomes)
    print(f"Sessions and personas were added to {args.log_file}")
    print(f"\nDone in {time.time() - started:.0f}s. Wait about 3 minutes so abandoned sessions get closed, then build the dataset.")


if __name__ == "__main__":
    main()
