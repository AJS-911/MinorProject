import { miraConfig } from "./config";
import type { BatchResponse, MiraEvent } from "./types";

const MAX_ATTEMPTS = 3;
const COMPRESSION_THRESHOLD_BYTES = 1024;
const MAX_RETRY_AFTER_SECONDS = 5;

export class SessionClosedError extends Error {}

export class RejectedBatchError extends Error {}

function wait(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function retryDelay(attempt: number, response: Response | null): number {
  const retryAfter = Number(response?.headers.get("Retry-After"));
  if (retryAfter > 0) {
    return Math.min(retryAfter, MAX_RETRY_AFTER_SECONDS) * 1000;
  }
  return 500 * 2 ** (attempt - 1) + Math.random() * 250;
}

async function gzip(text: string): Promise<ArrayBuffer> {
  const stream = new Blob([text]).stream().pipeThrough(new CompressionStream("gzip"));
  return new Response(stream).arrayBuffer();
}

export async function sendBatch(events: MiraEvent[], token: string, keepalive: boolean): Promise<BatchResponse> {
  const json = JSON.stringify({ events });
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    Authorization: `Bearer ${token}`,
  };

  let body: BodyInit = json;
  if (!keepalive && json.length > COMPRESSION_THRESHOLD_BYTES && typeof CompressionStream !== "undefined") {
    body = await gzip(json);
    headers["Content-Encoding"] = "gzip";
  }

  const attempts = keepalive ? 1 : MAX_ATTEMPTS;
  for (let attempt = 1; ; attempt++) {
    let response: Response | null = null;
    try {
      response = await fetch(`${miraConfig.apiUrl}/api/v1/events`, { method: "POST", headers, body, keepalive });
    } catch {
      response = null;
    }

    if (response?.ok) {
      return response.json();
    }
    if (response?.status === 401 || response?.status === 409) {
      throw new SessionClosedError("The MIRA session is closed");
    }
    if (response && response.status >= 400 && response.status < 500 && response.status !== 429) {
      throw new RejectedBatchError(`The server rejected the batch (${response.status})`);
    }
    if (attempt >= attempts) {
      throw new Error("Could not deliver the events");
    }
    await wait(retryDelay(attempt, response));
  }
}
