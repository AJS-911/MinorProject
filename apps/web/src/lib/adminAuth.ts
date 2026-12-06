import { ApiError, apiFetch } from "./api";
import type { AdminLogin } from "./adminTypes";

const TOKEN_KEY = "mira_admin_token";
const listeners = new Set<() => void>();

function notifyListeners() {
  listeners.forEach((listener) => listener());
}

export function subscribeToAdminToken(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function saveAdminToken(login: AdminLogin) {
  try {
    localStorage.setItem(TOKEN_KEY, JSON.stringify(login));
  } catch {
    console.warn("Could not store the admin token in this browser");
  }
  notifyListeners();
}

export function getAdminToken(): AdminLogin | null {
  try {
    const saved = localStorage.getItem(TOKEN_KEY);
    const login = saved ? (JSON.parse(saved) as AdminLogin) : null;
    if (!login || new Date(login.expires_at).getTime() <= Date.now()) {
      return null;
    }
    return login;
  } catch {
    return null;
  }
}

export function hasAdminToken(): boolean {
  return getAdminToken() !== null;
}

export function clearAdminToken() {
  try {
    localStorage.removeItem(TOKEN_KEY);
  } catch {
    console.warn("Could not clear the admin token in this browser");
  }
  notifyListeners();
}

export async function adminSend<T>(method: "GET" | "POST" | "PUT", path: string, body?: unknown): Promise<T> {
  const token = getAdminToken()?.token ?? "";
  try {
    return await apiFetch<T>(path, {
      method,
      headers: { Authorization: `Bearer ${token}` },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      clearAdminToken();
    }
    throw error;
  }
}

export function adminFetch<T>(path: string): Promise<T> {
  return adminSend<T>("GET", path);
}
