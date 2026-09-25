import { apiFetch } from "@/lib/api";
import { getAnonymousId } from "./ids";
import type { StoredSession } from "./types";

const SESSION_KEY = "mira_session";
const MIN_REMAINING_MS = 60_000;

export type ActiveSession = {
  sessionId: string;
  token: string;
  isNew: boolean;
};

let currentSession: StoredSession | null = null;
let pendingSession: Promise<ActiveSession> | null = null;

function readSession(): StoredSession | null {
  if (currentSession) {
    return currentSession;
  }
  try {
    const saved = sessionStorage.getItem(SESSION_KEY);
    currentSession = saved ? (JSON.parse(saved) as StoredSession) : null;
  } catch {
    currentSession = null;
  }
  return currentSession;
}

function saveSession(session: StoredSession) {
  currentSession = session;
  try {
    sessionStorage.setItem(SESSION_KEY, JSON.stringify(session));
  } catch {
    console.warn("Could not store the MIRA session in this browser");
  }
}

export function clearSession() {
  currentSession = null;
  try {
    sessionStorage.removeItem(SESSION_KEY);
  } catch {
    console.warn("Could not clear the MIRA session in this browser");
  }
}

async function createSession(): Promise<ActiveSession> {
  const created = await apiFetch<StoredSession>("/api/v1/sessions", {
    method: "POST",
    body: JSON.stringify({ anonymous_user_id: getAnonymousId() }),
  });
  saveSession(created);
  return { sessionId: created.session_id, token: created.token, isNew: true };
}

export function getSession(): Promise<ActiveSession> {
  const saved = readSession();
  if (saved && new Date(saved.expires_at).getTime() - Date.now() > MIN_REMAINING_MS) {
    return Promise.resolve({ sessionId: saved.session_id, token: saved.token, isNew: false });
  }

  pendingSession ??= createSession().finally(() => {
    pendingSession = null;
  });
  return pendingSession;
}
