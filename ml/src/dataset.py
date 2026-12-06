import pandas as pd

from src.config import DATA_DIR, DATASET_FILE, FEATURE_NAMES, MODEL_EVENTS, SIMULATION_LOG_FILE
from src.db import connect, load_events, load_finished_sessions
from src.features import SessionState

INFO_COLUMNS = ["session_id", "persona", "snapshot_index", "event_type", "event_time", "label"]


def load_personas():
    if not SIMULATION_LOG_FILE.exists():
        raise SystemExit("Simulation log not found. Run the traffic simulator first.")
    log = pd.read_csv(SIMULATION_LOG_FILE)
    return dict(zip(log["session_id"], log["persona"]))


def session_rows(session_id, persona, label, events):
    rows = []
    state = SessionState()
    for index, event in enumerate(events):
        state.apply(event)
        if event["event_type"] not in MODEL_EVENTS:
            continue
        rows.append({
            "session_id": session_id,
            "persona": persona,
            "snapshot_index": index,
            "event_type": event["event_type"],
            "event_time": event["timestamp"].isoformat(),
            "label": label,
            **state.extract(),
        })
    return rows


def build_rows(sessions, events_by_session, personas):
    rows = []
    for session in sessions:
        label = 1 if session["status"] == "abandoned" else 0
        events = events_by_session.get(session["session_id"], [])
        rows.extend(session_rows(session["session_id"], personas[session["session_id"]], label, events))
    return rows


def check_dataset(dataset):
    if list(dataset.columns) != INFO_COLUMNS + FEATURE_NAMES:
        raise SystemExit("Dataset columns do not match schemas/features.json")
    if dataset[FEATURE_NAMES].isna().any().any():
        raise SystemExit("Dataset contains missing feature values")
    if dataset["event_type"].isin(["PURCHASE", "SESSION_END"]).any():
        raise SystemExit("Dataset contains snapshots taken at the outcome event")


def print_summary(dataset):
    sessions = dataset["session_id"].nunique()
    abandoned_sessions = dataset.groupby("session_id")["label"].first().sum()
    print(f"Sessions: {sessions} ({abandoned_sessions} abandoned, {sessions - abandoned_sessions} converted)")
    print(f"Snapshot rows: {len(dataset)} (average {len(dataset) / sessions:.1f} per session)")
    print(f"Positive (abandoned) row rate: {dataset['label'].mean():.3f}")
    print("Sessions per persona:")
    print(dataset.groupby("persona")["session_id"].nunique().to_string())
    print(f"Saved to {DATASET_FILE}")


def main():
    personas = load_personas()
    with connect() as conn:
        sessions = [session for session in load_finished_sessions(conn) if session["session_id"] in personas]
        events_by_session = load_events(conn, [session["session_id"] for session in sessions])

    dataset = pd.DataFrame(build_rows(sessions, events_by_session, personas))
    if dataset.empty:
        raise SystemExit("No finished simulated sessions found. Run the traffic simulator first.")

    check_dataset(dataset)
    DATA_DIR.mkdir(parents=True, exist_ok=True)
    dataset.to_csv(DATASET_FILE, index=False)
    print_summary(dataset)


if __name__ == "__main__":
    main()
