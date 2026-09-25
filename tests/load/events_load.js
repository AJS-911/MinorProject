import http from "k6/http";
import { check, sleep } from "k6";

const API_URL = __ENV.API_URL || "http://localhost:8080";
const SUMMARY_FILE = __ENV.SUMMARY_FILE || "tests/load/load-summary.json";
const SESSION_COUNT = 50;
const EVENTS_PER_BATCH = 10;
const JSON_HEADERS = { "Content-Type": "application/json" };

export const options = {
  scenarios: {
    shoppers: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: "1m", target: 50 },
        { duration: "2m", target: 50 },
        { duration: "30s", target: 0 },
      ],
    },
  },
  thresholds: {
    "http_req_duration{name:events}": ["p(95)<100"],
    http_req_failed: ["rate<0.01"],
  },
};

export function setup() {
  const sessions = [];
  for (let i = 0; i < SESSION_COUNT; i++) {
    const body = JSON.stringify({ anonymous_user_id: `anon_load-test-${Date.now()}-${i}` });
    const response = http.post(`${API_URL}/api/v1/sessions`, body, { headers: JSON_HEADERS });
    if (response.status !== 201) {
      throw new Error(`could not create a session: ${response.status} ${response.body}`);
    }
    sessions.push(response.json());
  }
  return { sessions };
}

function makeEvent(sessionId, number) {
  const productId = String(101 + ((__ITER + number) % 40));
  return {
    event_id: `evt_load-${__VU}-${__ITER}-${number}-${Date.now()}`,
    session_id: sessionId,
    event_type: number % 2 === 0 ? "PRODUCT_CLICK" : "PRODUCT_VIEW",
    timestamp: new Date().toISOString(),
    page: `/product/${productId}`,
    product_id: productId,
  };
}

export default function (data) {
  const session = data.sessions[(__VU - 1) % data.sessions.length];
  const events = [];
  for (let i = 0; i < EVENTS_PER_BATCH; i++) {
    events.push(makeEvent(session.session_id, i));
  }

  const response = http.post(`${API_URL}/api/v1/events`, JSON.stringify({ events }), {
    headers: { ...JSON_HEADERS, Authorization: `Bearer ${session.token}` },
    tags: { name: "events" },
  });
  check(response, { "events accepted": (r) => r.status === 200 });
  sleep(1);
}

export function handleSummary(data) {
  const duration = data.metrics["http_req_duration{name:events}"].values;
  const lines = [
    `requests: ${data.metrics.http_reqs.values.count} (${data.metrics.http_reqs.values.rate.toFixed(1)}/s)`,
    `events API latency p50=${duration.med.toFixed(2)}ms p95=${duration["p(95)"].toFixed(2)}ms max=${duration.max.toFixed(2)}ms`,
    `failed requests: ${(data.metrics.http_req_failed.values.rate * 100).toFixed(2)}%`,
  ];
  return {
    stdout: lines.join("\n") + "\n",
    [SUMMARY_FILE]: JSON.stringify(data, null, 2),
  };
}
