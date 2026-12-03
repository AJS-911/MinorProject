import json
from datetime import datetime, timezone

from src.config import FEATURE_NAMES, PARITY_FILE
from src.db import connect, load_events, load_finished_sessions
from src.features import SessionState

SESSIONS_PER_OUTCOME = 3
MIN_EVENTS = 8
MAX_EVENTS = 30


def to_json_event(event):
    timestamp = event["timestamp"].astimezone(timezone.utc).isoformat(timespec="milliseconds")
    return {
        "event_id": event["event_id"],
        "session_id": event["session_id"],
        "event_type": event["event_type"],
        "timestamp": timestamp.replace("+00:00", "Z"),
        "page": event["page"],
        "product_id": event["product_id"],
        "metadata": event["metadata"],
    }


def from_json_event(json_event):
    return {**json_event, "timestamp": datetime.fromisoformat(json_event["timestamp"])}


def pick_sessions(sessions, events_by_session):
    chosen = []
    for status in ("converted", "abandoned"):
        matching = [
            session for session in sessions
            if session["status"] == status
            and MIN_EVENTS <= len(events_by_session.get(session["session_id"], [])) <= MAX_EVENTS
        ]
        chosen.extend(matching[:SESSIONS_PER_OUTCOME])
    return chosen


def build_fixture_session(session_id, events):
    json_events = [to_json_event(event) for event in events]
    state = SessionState()
    snapshots = []
    for index, json_event in enumerate(json_events):
        state.apply(from_json_event(json_event))
        snapshots.append({"after_event": index, "features": state.extract()})
    return {"session_id": session_id, "events": json_events, "snapshots": snapshots}


def main():
    with connect() as conn:
        sessions = load_finished_sessions(conn)
        events_by_session = load_events(conn, [session["session_id"] for session in sessions])

    chosen = pick_sessions(sessions, events_by_session)
    if not chosen:
        raise SystemExit("No suitable sessions found. Run the traffic simulator first.")

    fixture = {
        "feature_names": FEATURE_NAMES,
        "sessions": [
            build_fixture_session(session["session_id"], events_by_session[session["session_id"]])
            for session in chosen
        ],
    }

    PARITY_FILE.parent.mkdir(parents=True, exist_ok=True)
    PARITY_FILE.write_text(json.dumps(fixture, indent=2) + "\n", newline="\n")
    print(f"Wrote {len(chosen)} sessions to {PARITY_FILE}")


if __name__ == "__main__":
    main()
