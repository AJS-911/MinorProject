const ANONYMOUS_ID_KEY = "mira_anon_id";

let fallbackAnonymousId: string | null = null;

export function newEventId(): string {
  return `evt_${crypto.randomUUID()}`;
}

export function getAnonymousId(): string {
  try {
    const saved = localStorage.getItem(ANONYMOUS_ID_KEY);
    if (saved) {
      return saved;
    }
    const created = `anon_${crypto.randomUUID()}`;
    localStorage.setItem(ANONYMOUS_ID_KEY, created);
    return created;
  } catch {
    fallbackAnonymousId ??= `anon_${crypto.randomUUID()}`;
    return fallbackAnonymousId;
  }
}
