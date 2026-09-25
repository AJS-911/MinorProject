import psycopg
from psycopg.rows import dict_row

from src.config import DATABASE_URL

FINISHED_SESSIONS_QUERY = (
    "SELECT session_id, status FROM sessions "
    "WHERE status IN ('converted', 'abandoned') "
    "ORDER BY started_at"
)

SESSION_EVENTS_QUERY = (
    "SELECT event_id, session_id, event_type, event_time AS timestamp, page, product_id, metadata "
    "FROM events WHERE session_id = ANY(%s) "
    "ORDER BY session_id, event_time, received_at"
)


def connect():
    if not DATABASE_URL:
        raise SystemExit("DATABASE_URL is not set. Copy ml/.env.example to ml/.env first.")
    return psycopg.connect(DATABASE_URL, row_factory=dict_row)


def load_finished_sessions(conn):
    return conn.execute(FINISHED_SESSIONS_QUERY).fetchall()


def load_events(conn, session_ids):
    rows = conn.execute(SESSION_EVENTS_QUERY, (session_ids,)).fetchall()

    events_by_session = {}
    for row in rows:
        events_by_session.setdefault(row["session_id"], []).append(row)
    return events_by_session
