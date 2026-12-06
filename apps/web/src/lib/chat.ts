import { useSyncExternalStore } from "react";
import type { Intervention } from "./mira/types";

export type ChatState = {
  open: boolean;
  invitation: Intervention | null;
};

const closedChat: ChatState = { open: false, invitation: null };
let state: ChatState = closedChat;
const listeners = new Set<() => void>();

function setState(next: ChatState) {
  state = next;
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function openChat(invitation: Intervention | null = null) {
  setState({ open: true, invitation });
}

export function closeChat() {
  setState(closedChat);
}

export function useChat(): ChatState {
  return useSyncExternalStore(subscribe, () => state, () => closedChat);
}
