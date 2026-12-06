import { miraConfig } from "./config";
import { newEventId } from "./ids";
import { clearSession, getSession, hasSession } from "./session";
import { RejectedBatchError, SessionClosedError, sendBatch } from "./transport";
import type { Intervention, InterventionOutcome, MiraEvent, MiraEventType, TrackFields } from "./types";

const CRITICAL_EVENTS = new Set<MiraEventType>([
  "SESSION_START",
  "REMOVE_FROM_CART",
  "CHECKOUT_START",
  "CHECKOUT_EXIT",
  "PURCHASE",
  "IDLE",
  "SESSION_END",
  "INTERVENTION_SHOWN",
  "INTERVENTION_CLICKED",
  "INTERVENTION_DISMISSED",
  "EXIT_INTENT",
]);

const BATCH_SIZE = 10;
const MAX_BATCH_SIZE = 50;
const MAX_QUEUE_SIZE = 200;
const FLUSH_INTERVAL_MS = 5000;
const EXIT_INTENT_GAP_MS = 30_000;

function showWarning(message: string) {
  if (process.env.NODE_ENV !== "production") {
    console.warn(message);
  }
}

class MiraTracker {
  private queue: MiraEvent[] = [];
  private flushChain: Promise<void> = Promise.resolve();
  private started = false;
  private idleTimer: ReturnType<typeof setTimeout> | undefined;
  private lastMouseMove = 0;
  private lastExitIntent = 0;
  private interventionListeners = new Set<(intervention: Intervention) => void>();

  start() {
    if (this.started) {
      return;
    }
    this.started = true;

    for (const eventName of ["pointerdown", "keydown", "scroll", "touchstart"]) {
      window.addEventListener(eventName, this.handleActivity, { passive: true });
    }
    window.addEventListener("mousemove", this.handleMouseMove, { passive: true });
    document.documentElement.addEventListener("mouseleave", this.handlePointerLeave);
    document.addEventListener("visibilitychange", this.handleVisibilityChange);
    window.addEventListener("pagehide", this.handlePageHide);

    setInterval(() => this.flush(false), FLUSH_INTERVAL_MS);
    this.resetIdleTimer();
  }

  track(eventType: MiraEventType, fields: TrackFields = {}): Promise<void> {
    this.addToQueue(eventType, fields);
    if (CRITICAL_EVENTS.has(eventType) || this.queue.length >= BATCH_SIZE || !hasSession()) {
      return this.flush(false);
    }
    return Promise.resolve();
  }

  async trackAndWait(eventType: MiraEventType, fields: TrackFields, timeoutMs = 2000) {
    const timeout = new Promise<void>((resolve) => setTimeout(resolve, timeoutMs));
    await Promise.race([this.track(eventType, fields), timeout]);
  }

  endSession() {
    clearSession();
  }

  async sessionToken(): Promise<string> {
    return (await getSession()).token;
  }

  reportOutcome(intervention: Intervention, outcome: InterventionOutcome) {
    this.track(outcome, {
      metadata: { intervention_id: intervention.intervention_id, intervention_type: intervention.type },
    });
  }

  onIntervention(listener: (intervention: Intervention) => void) {
    this.interventionListeners.add(listener);
    return () => {
      this.interventionListeners.delete(listener);
    };
  }

  private addToQueue(eventType: MiraEventType, fields: TrackFields) {
    this.queue.push({
      event_id: newEventId(),
      session_id: "",
      event_type: eventType,
      timestamp: new Date().toISOString(),
      page: fields.page ?? window.location.pathname,
      product_id: fields.product_id,
      metadata: fields.metadata,
    });
    if (this.queue.length > MAX_QUEUE_SIZE) {
      this.queue.splice(0, this.queue.length - MAX_QUEUE_SIZE);
    }
  }

  private flush(keepalive: boolean): Promise<void> {
    this.flushChain = this.flushChain.then(() => this.sendQueuedEvents(keepalive));
    return this.flushChain;
  }

  private async sendQueuedEvents(keepalive: boolean) {
    while (this.queue.length > 0) {
      const batch = this.queue.splice(0, MAX_BATCH_SIZE);
      const delivered = await this.deliver(batch, keepalive);
      if (!delivered) {
        return;
      }
    }
  }

  private async deliver(batch: MiraEvent[], keepalive: boolean): Promise<boolean> {
    let events = batch;
    try {
      const session = await getSession();
      if (session.isNew) {
        events = [this.sessionStartEvent(batch[0].timestamp), ...batch];
      }
      for (const event of events) {
        event.session_id = session.sessionId;
      }
      const response = await sendBatch(events, session.token, keepalive);
      const intervention = response.intervention;
      if (intervention) {
        this.interventionListeners.forEach((listener) => listener(intervention));
      }
      return true;
    } catch (error) {
      this.handleFailedBatch(events, error);
      return false;
    }
  }

  private handleFailedBatch(events: MiraEvent[], error: unknown) {
    if (error instanceof RejectedBatchError) {
      showWarning(`MIRA dropped a batch: ${error.message}`);
      return;
    }
    if (error instanceof SessionClosedError) {
      clearSession();
      events = events.filter((event) => event.event_type !== "SESSION_START");
    }
    this.queue.unshift(...events);
    if (this.queue.length > MAX_QUEUE_SIZE) {
      this.queue.length = MAX_QUEUE_SIZE;
    }
  }

  private sessionStartEvent(timestamp: string): MiraEvent {
    return {
      event_id: newEventId(),
      session_id: "",
      event_type: "SESSION_START",
      timestamp,
      page: window.location.pathname,
    };
  }

  private resetIdleTimer() {
    clearTimeout(this.idleTimer);
    const idleSeconds = miraConfig.idleSeconds;
    this.idleTimer = setTimeout(() => {
      this.track("IDLE", { metadata: { idle_seconds: idleSeconds } });
    }, idleSeconds * 1000);
  }

  private handleActivity = () => {
    this.resetIdleTimer();
  };

  private handleMouseMove = () => {
    const now = Date.now();
    if (now - this.lastMouseMove > 1000) {
      this.lastMouseMove = now;
      this.resetIdleTimer();
    }
  };

  private handlePointerLeave = (event: MouseEvent) => {
    if (event.clientY <= 0) {
      this.trackExitIntent("pointer");
    }
  };

  private trackExitIntent(signal: "pointer" | "tab_hidden") {
    const now = Date.now();
    if (now - this.lastExitIntent < EXIT_INTENT_GAP_MS) {
      return;
    }
    this.lastExitIntent = now;
    this.track("EXIT_INTENT", { metadata: { signal } });
  }

  private handleVisibilityChange = () => {
    if (document.visibilityState === "hidden") {
      this.trackExitIntent("tab_hidden");
      this.flush(true);
    }
  };

  private handlePageHide = () => {
    if (window.location.pathname === "/checkout") {
      this.addToQueue("CHECKOUT_EXIT", {});
    }
    this.addToQueue("SESSION_END", {});
    this.deliver(this.queue.splice(0, MAX_BATCH_SIZE), true);
  };
}

let tracker: MiraTracker | null = null;

export function getMira(): MiraTracker {
  tracker ??= new MiraTracker();
  return tracker;
}
