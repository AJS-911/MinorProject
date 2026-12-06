import { useSyncExternalStore } from "react";

const STORAGE_KEY = "mira_admin_site";
const DEFAULT_SITE = "demo";
const listeners = new Set<() => void>();

function readSite(): string {
  try {
    return localStorage.getItem(STORAGE_KEY) ?? DEFAULT_SITE;
  } catch {
    return DEFAULT_SITE;
  }
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function selectSite(siteId: string) {
  try {
    localStorage.setItem(STORAGE_KEY, siteId);
  } catch {
    console.warn("Could not remember the selected site in this browser");
  }
  listeners.forEach((listener) => listener());
}

export function useAdminSite(): string {
  return useSyncExternalStore(subscribe, readSite, () => DEFAULT_SITE);
}
