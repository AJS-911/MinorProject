import type { Order } from "./types";

const STORAGE_KEY = "mira_last_order";

export function saveLastOrder(order: Order) {
  try {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify(order));
  } catch {
    console.warn("Could not save the order summary in this browser");
  }
}

export function readLastOrderText(): string | null {
  try {
    return sessionStorage.getItem(STORAGE_KEY);
  } catch {
    return null;
  }
}

export function parseLastOrder(text: string | null): Order | null {
  if (!text) {
    return null;
  }
  try {
    return JSON.parse(text) as Order;
  } catch {
    return null;
  }
}
