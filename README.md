# MIRA-Stream

**Real-time behavioral analytics and adaptive interventions for an online store.**

MIRA-Stream is our B.Tech minor project. It watches how a shopper behaves in a demo e-commerce store, predicts in real time
whether the shopper is about to leave without buying (cart / session abandonment), and — only when it is really useful —
shows a small helpful message such as a cart reminder, a free-shipping note, a product recommendation or checkout help.
Everything is measured and shown on an admin dashboard.

**Live demo:** shop at https://mira-stream.vercel.app and API health at https://mira-api-29br.onrender.com/health.
Both run on free plans, so the first request after a quiet period can take up to a minute (see §11).

---

## Table of contents

1. [What the project does](#1-what-the-project-does)
2. [Features](#2-features)
3. [Technologies used](#3-technologies-used)
4. [Packages and why we need them](#4-packages-and-why-we-need-them)
5. [Architecture](#5-architecture)
6. [Folder and file structure](#6-folder-and-file-structure)
7. [Installation and setup](#7-installation-and-setup)
8. [Environment variables](#8-environment-variables)
9. [How to run the project](#9-how-to-run-the-project)
10. [Scripts and commands](#10-scripts-and-commands)
11. [Deployment (free tier)](#11-deployment-free-tier)
12. [Workflows](#12-workflows)
13. [API overview](#13-api-overview)
14. [Database and data model](#14-database-and-data-model)
15. [Machine learning](#15-machine-learning)
16. [Measured results](#16-measured-results)
17. [Testing](#17-testing)
18. [Assumptions](#18-assumptions)
19. [Limitations](#19-limitations)
20. [Future work](#20-future-work)
21. [Free third-party services](#21-free-third-party-services)

---

## 1. What the project does

Online shops lose a lot of sales because people add items to the cart and then simply leave. MIRA-Stream tries to
notice this *while it is happening* and react in a helpful, non-annoying way.

The core idea of the project in one sentence:

> Turn raw browser events into an evolving **session state**, estimate the **risk** that the session will end without a
> purchase, decide whether an **intervention can actually change the outcome**, and pick an action under **latency,
> uncertainty and cost** limits.

| Step | How MIRA-Stream does it |
|---|---|
| Raw events | A small browser SDK records page views, product views, searches, clicks, cart changes, checkout steps and inactivity. It batches, compresses and retries them. |
| Session state | Every event updates a live session record in **Valkey** (an in-memory store). If Valkey loses the data, the state is rebuilt from **PostgreSQL**. |
| Predict the outcome | 24 simple behavioral features are calculated and a machine learning model (Random Forest, exported to **ONNX**) gives a risk score between 0 and 1. |
| Can an intervention help? | A separate **policy** only intervenes when there is something concrete to help with (items in the cart, products being compared, checkout in progress) and skips types the shopper already dismissed. A **holdout group** (10 % of sessions) lets us measure whether interventions really change conversion. |
| Latency | The fast path only touches Valkey and the in-process model. Saving to the database happens in the background through **NATS**. If the model is slow, simple rules are used instead. |
| Uncertainty | No intervention until the shopper has done at least 5 things; the rule-based fallback is only allowed to show low-priority messages. |
| Cost | Interventions cost the shopper's attention, so there is a 60 s cooldown, a maximum of 2 per session and no repeat of a dismissed type. |

The purpose of the project is to show a complete, measurable, production-style system — from the browser to the model and
back — while keeping the code simple enough to explain line by line.

---

## 2. Features

**Demo store (shopper side)**
- Product catalogue with 40 products in 5 categories, search, category filter and sorting
- Product page with quantity selector, stock status and related products
- Compare page (2–4 products side by side)
- Cart with quantity changes, shipping calculation and free-shipping hint
- Checkout with a simulated payment method (no personal data, no real payment) and an order confirmation page

**MIRA event SDK (inside the web app)**
- Anonymous user id and a signed session token
- Event batching (every 5 s or 10 events), immediate sending of important events
- gzip compression for larger batches, retries with exponential backoff, re-queueing while offline
- Inactivity (idle) detection and a best-effort "session end" when the tab is closed

**Backend (Go)**
- Validation, size limits, gzip support, JWT authentication, rate limiting and duplicate-event protection
- Live session state in Valkey, rebuilt from PostgreSQL when needed
- Asynchronous persistence through NATS with retries
- A sweeper that marks inactive sessions as abandoned
- 24-feature engine, ONNX Runtime inference with timeout and rule-based fallback
- Intervention policy (risk bands, actionability, evidence gate, cooldown, budget, holdout)

**Machine learning (Python)**
- A traffic simulator with 5 shopper personas that sends sessions through the real API
- Leak-free training dataset built by replaying events
- Logistic Regression vs Random Forest vs XGBoost comparison, plots and metrics
- ONNX export with a correctness check, and a Go/Python feature-parity test

**Admin dashboard**
- Login, overview with KPIs, risk histogram, intervention outcomes, treated vs holdout comparison and live system metrics
- Sessions explorer with filters, search and paging
- Session detail with risk-over-time chart, event timeline, interventions and live state
- Model page with metrics, confusion matrix, feature importance, policy settings and version history

**Observability and testing**
- Prometheus metrics endpoint and a Grafana dashboard (Docker Compose)
- Go unit tests, integration tests, failure tests, Playwright end-to-end tests, k6 load test and Go benchmarks

---

## 3. Technologies used

| Area | Technology |
|---|---|
| Programming languages | Go 1.26, TypeScript, Python 3 (3.12+; tested with 3.14), SQL |
| User interface | Next.js 16 (App Router), React 19, Tailwind CSS 4, Recharts |
| Backend | Go with the Gin web framework |
| Hot state, rate limits, duplicate check | Valkey (Redis-compatible in-memory store) |
| Messaging | NATS (core NATS) |
| Database | PostgreSQL |
| Machine learning | pandas, scikit-learn, XGBoost, ONNX, ONNX Runtime |
| Authentication | JWT (HS256) — anonymous session tokens for shoppers, admin tokens for the dashboard |
| Observability | Prometheus client, Prometheus, Grafana, structured JSON logs (`log/slog`) |
| Testing | Go `testing`, miniredis, Playwright, k6 |
| Containers | Docker, Docker Compose |
| Free hosting (live demo) | Vercel, Render, Neon, Upstash, Synadia Cloud |

**File / image storage:** the only images are five small category icons (SVG) inside `apps/web/public`. There are no
uploads, so no cloud file storage is needed.

---

## 4. Packages and why we need them

**Go — `apps/api/go.mod`**

| Module | Why |
|---|---|
| `github.com/gin-gonic/gin` | HTTP router and middleware |
| `github.com/gin-contrib/cors` | lets the browser call the API from another origin |
| `github.com/jackc/pgx/v5` | PostgreSQL driver and connection pool |
| `github.com/redis/go-redis/v9` | client for Valkey (Valkey speaks the Redis protocol) |
| `github.com/nats-io/nats.go` | NATS client (publish and subscribe) |
| `github.com/golang-jwt/jwt/v5` | create and check JWT tokens |
| `github.com/joho/godotenv` | read `apps/api/.env` when running without Docker |
| `github.com/yalue/onnxruntime_go` | run the ONNX model from Go (needs CGO and the ONNX Runtime library) |
| `github.com/prometheus/client_golang` | expose `/metrics` for Prometheus |
| `github.com/alicebob/miniredis/v2` | fake in-memory Valkey used only by unit tests |

**Go — `tests/integration/go.mod`:** `pgx/v5` and `go-redis/v9` to check the database and Valkey from the tests.

**npm — `apps/web/package.json`**

| Package | Why |
|---|---|
| `next`, `react`, `react-dom` | the web framework and UI library |
| `recharts` | charts on the admin dashboard |
| `tailwindcss`, `@tailwindcss/postcss` | styling |
| `typescript`, `@types/*` | type checking |
| `eslint`, `eslint-config-next` | linting (also finds unused variables) |

**npm — `tests/e2e/package.json`:** `@playwright/test` (browser tests) and `@types/node`.

**Python — `ml/requirements.txt`**

| Package | Why |
|---|---|
| `pandas`, `numpy` | working with the dataset |
| `psycopg[binary]` | reading sessions and events from PostgreSQL |
| `python-dotenv` | loading `ml/.env` |
| `requests` | the simulator sends HTTP requests to the API |
| `scikit-learn` | Logistic Regression, Random Forest, data splits and metrics |
| `xgboost` | the XGBoost model |
| `joblib` | saving the best model between training and export |
| `onnx`, `skl2onnx`, `onnxmltools` | converting models to ONNX |
| `onnxruntime` | checking that the ONNX model gives the same results as Python |
| `matplotlib` | ROC, precision-recall and confusion-matrix plots |

---

## 5. Architecture

### Local (Docker Compose)

```text
 Browser  http://localhost:3000
   │  Next.js shop + admin dashboard  (container "web")
   │  MIRA SDK: batches, gzip, retries, important events sent immediately
   ▼
 Go API  http://localhost:8080  (container "api")
   ├─ validation · JWT · rate limit · duplicate check
   ├─ FAST PATH ─► Valkey (session state) ─► 24 features ─► ONNX model ─► policy ─► response to the browser
   ├─ ASYNC PATH ─► NATS ─► persistence worker (same process) ─► PostgreSQL
   └─ :9091/metrics ─► Prometheus (:9090) ─► Grafana (:3001)

 Python (ml/, runs on your machine): simulator ─► API ;  PostgreSQL ─► dataset ─► training ─► ONNX file ─► API image
```

### Production (free tier)

```text
 Shopper / admin browser
   ├── HTTPS ──► Vercel (Next.js, apps/web)            https://mira-stream.vercel.app
   └── HTTPS ──► Render free web service (Docker, apps/api/Dockerfile, the ONNX model is inside the image)
                 https://mira-api-29br.onrender.com    (Singapore)
                    ├── TLS ──► Neon PostgreSQL           DATABASE_URL                 (Singapore)
                    ├── TLS ──► Upstash (Redis protocol)  VALKEY_URL (rediss://…)      (Singapore)
                    └── TLS ──► Synadia Cloud NATS        NATS_URL + NATS_CREDS_FILE
```

### What happens for one batch of events (fast path)

1. The API checks the session token; every event must belong to that session.
2. Rate limit per session, body size limit, optional gzip decoding, JSON parsing and validation.
3. The session state is loaded from Valkey (or rebuilt from PostgreSQL).
4. Events that were already processed (same `event_id`) are ignored.
5. The new events update the state.
6. The raw events are published to NATS (saved to PostgreSQL in the background).
7. If the batch contains a "model event", the 24 features are calculated, the ONNX model gives a risk score
   (with a 50 ms timeout and rule-based fallback), and the prediction is published to NATS.
8. The policy decides whether to intervene. The decision is published to NATS; the browser gets the message only if
   the session is not in the holdout group.
9. The state is saved back to Valkey and a session snapshot is published.

### Async path

`mira.events.raw`, `mira.events.session`, `mira.predictions` and `mira.interventions` are consumed by the persistence
worker (queue group `mira-persistence`), which writes to PostgreSQL with up to 3 attempts. A sweeper runs every minute and
marks sessions as `abandoned` after 30 minutes of inactivity (or 2 minutes after a `SESSION_END`).

---

## 6. Folder and file structure

```text
Mira Stream/
├── README.md                     this file
├── docker-compose.yml            local stack: postgres, valkey, nats, api, web, prometheus, grafana (+ k6 profile)
├── Makefile                      shortcut commands (all of them are also listed as plain commands below)
├── render.yaml                   Render blueprint for deploying the Go API
├── .env.example                  variables for Docker Compose
├── .gitignore / .dockerignore / .gitattributes
│
├── apps/
│   ├── api/                      Go backend
│   │   ├── Dockerfile            builds the API with CGO and adds ONNX Runtime 1.29.0 + the model
│   │   ├── .env.example          variables for running the API without Docker
│   │   ├── cmd/api/main.go       wires everything together and starts the HTTP and metrics servers
│   │   └── internal/
│   │       ├── config/           reads env variables (config.go) + production checks test
│   │       ├── database/         PostgreSQL pool, schema (schema.go) and product seed data (seed.go)
│   │       ├── cache/            Valkey client, rate limiter, duplicate-event check (+ tests)
│   │       ├── messaging/        NATS connection, publish helper, subject names and message structs
│   │       ├── auth/             JWT tokens for sessions and admins (+ tests)
│   │       ├── ids/              random ids and id format checks
│   │       ├── respond/          small helpers for JSON error responses
│   │       ├── middleware/       request logging, auth, rate limit, gzip/size limit, metrics, security headers
│   │       ├── server/           router with all routes, health check
│   │       ├── shop/             products, categories and store settings endpoints
│   │       ├── events/           event struct, event types, batch validation (+ tests)
│   │       ├── sessions/         session state and its update rules, Valkey store, SQL, sweeper (+ tests)
│   │       ├── features/         the 24 features and the Go/Python parity test
│   │       ├── inference/        ONNX model loading, rule-based fallback, predictor, model registry (+ tests)
│   │       ├── policy/           intervention decision rules and message texts (+ tests)
│   │       ├── ingest/           the fast path: create session, process a batch, intervention decisions
│   │       ├── worker/           NATS subscribers that write to PostgreSQL
│   │       ├── admin/            admin login, dashboard queries and handlers
│   │       └── metrics/          counters, latency percentiles and the Prometheus handler (+ tests)
│   │
│   └── web/                      Next.js app (shop + SDK + admin)
│       ├── Dockerfile            production image (standalone Next.js server)
│       ├── .env.example          NEXT_PUBLIC_API_URL and the idle time
│       ├── public/images/categories/   one SVG icon per product category
│       └── src/
│           ├── app/
│           │   ├── layout.tsx, globals.css, icon.svg     root layout, Tailwind, site icon
│           │   ├── (shop)/        store pages: catalog (page.tsx), product/[id], cart, checkout, order-success, compare
│           │   └── admin/         dashboard pages: login, overview (page.tsx), sessions, sessions/[id], model
│           ├── components/
│           │   ├── common/        Loading and ErrorMessage
│           │   ├── shop/          header, search, filters, product card/grid/image, cart row, order summary, …
│           │   ├── mira/          MiraProvider (starts the SDK, tracks page views) and InterventionPopup
│           │   └── admin/         nav, panels, stat cards, charts, tables
│           └── lib/
│               ├── api.ts         API base URL, fetch helper and ApiError
│               ├── useApi.ts      data/loading/error hook with optional polling
│               ├── cart.ts        cart store (localStorage) and useCart()
│               ├── lastOrder.ts   last order summary for the success page
│               ├── pricing.ts, format.ts, types.ts
│               ├── adminAuth.ts, adminTypes.ts      admin token handling and dashboard types
│               └── mira/          the event SDK: ids, session, transport (gzip + retry), tracker, types
│
├── ml/                           Python machine learning (run commands from inside ml/)
│   ├── requirements.txt, .env.example
│   ├── src/                      config, database access, Python copy of the feature rules, dataset builder, parity fixture
│   ├── simulator/                shopper personas and the traffic simulator
│   ├── training/train.py         trains and compares the three models
│   ├── evaluation/               evaluate.py (metrics, plots), study.py (calibration, thresholds, personas),
│   │                             simulation_report.py (treated vs holdout) + reports/ (results.md, JSON, PNG plots)
│   ├── export/export_onnx.py     converts the best model to ONNX and checks it
│   ├── models/                   mira_risk_model.onnx + model_metadata.json (used by the API)
│   └── data/                     dataset.csv and the simulator session logs (generated, not in git)
│
├── schemas/features.json         the ordered list of the 24 features shared by Go and Python
├── infrastructure/               Prometheus config, Grafana data source, dashboard provider and dashboard JSON
└── tests/
    ├── fixtures/feature_parity.json   events + expected features created by Python, checked by Go
    ├── integration/              black-box Go tests against the running stack (incl. failure tests)
    ├── e2e/                      Playwright tests (shop, interventions, admin)
    └── load/events_load.js       k6 load test
```

**Most important files in simple words**

| File | Purpose |
|---|---|
| `apps/api/cmd/api/main.go` | Starts the API: loads config, connects to PostgreSQL/Valkey/NATS, creates the schema, loads the model, starts the worker, the sweeper and both HTTP servers. |
| `apps/api/internal/ingest/service.go` | The heart of the fast path — processes one batch of events from start to finish. |
| `apps/api/internal/sessions/state.go` | How each event changes the session state (the same rules exist in `ml/src/features.py`). |
| `apps/api/internal/features/features.go` | Turns the session state into the 24 model features. |
| `apps/api/internal/inference/predictor.go` | Runs the ONNX model with a timeout and falls back to rules when needed. |
| `apps/api/internal/policy/policy.go` | Decides whether and how to intervene. |
| `apps/api/internal/database/schema.go` | All tables and indexes (created automatically on start). |
| `apps/web/src/lib/mira/tracker.ts` | The browser SDK: queue, batching, idle detection, flushing and intervention callbacks. |
| `apps/web/src/components/mira/InterventionPopup.tsx` | Shows an intervention and reports shown / clicked / dismissed. |
| `ml/simulator/simulate_traffic.py` | Creates realistic sessions through the real API. |
| `ml/training/train.py` and `ml/export/export_onnx.py` | Train, compare, pick and export the model. |

---

## 7. Installation and setup

### Prerequisites
- **Git**
- **Docker Desktop** (on Windows use the WSL 2 backend) — the easiest way to run everything
- **Go 1.26+** (only needed to run the API or its tests without Docker)
- **Node.js 22 LTS or newer** with npm
- **Python 3.12+** (only for the machine learning part)
- Optional: **GNU Make** — every Make target is also written as a normal command in section 10

### Steps
```bash
git clone <your-repo-url> "Mira Stream"
cd "Mira Stream"
cp .env.example .env
cp apps/api/.env.example apps/api/.env
cp apps/web/.env.example apps/web/.env.local
cp ml/.env.example ml/.env
```
On Windows PowerShell use `Copy-Item` instead of `cp`.

Generate a strong secret and put it into `JWT_SECRET` (in `.env` and `apps/api/.env`) and choose your own admin password:
```bash
python -c "import secrets; print(secrets.token_hex(32))"
```

### Database, Valkey and NATS setup
- **PostgreSQL:** nothing to do by hand. When the API starts it runs `schema.go` (all `CREATE TABLE IF NOT EXISTS …`)
  and inserts the 40 demo products (`ON CONFLICT DO NOTHING`). This works the same on local PostgreSQL and on Neon.
  To start from an empty database locally: `docker compose down -v`.
- **Valkey:** only a URL is needed (`VALKEY_URL`). Keys used: `session:{id}` (30 min TTL), `event:{id}` (24 h, duplicate
  check) and `rl:…` (rate-limit counters, 1 minute).
- **NATS:** only a URL is needed (`NATS_URL`, plus `NATS_CREDS_FILE` for Synadia Cloud). Subjects are created automatically.

### ONNX Runtime
The API loads the model with ONNX Runtime **1.29.0** (matching `onnxruntime_go v1.36.0`). The Docker image takes the
official Linux library (`libonnxruntime.so.1.29.0`) from Microsoft's `onnxruntime` 1.29.0 wheel on PyPI and checks the
wheel's SHA-256 first, because the GitHub release downloads are no longer available. To run the API without Docker you need a C compiler (CGO) and the library for
your OS; set `ONNXRUNTIME_LIB_PATH` to it. If the library or model is missing the API still works and uses the
rule-based fallback (`rules-v1`). Each ONNX Runtime session uses one intra-op thread: with the default thread pool the
idle worker threads kept spinning between predictions and used about 2.7 CPU cores in Docker, while one thread scores a
single row just as fast.

---

## 8. Environment variables

Never commit real secrets. The `.env.example` files only contain harmless example values.

### Go API (`apps/api/.env`, Docker Compose or Render)

| Variable | Default | Meaning |
|---|---|---|
| `APP_ENV` | `development` | `production` turns on Gin release mode, HSTS and strict config checks |
| `PORT` | `8080` | HTTP port (Render sets it automatically) |
| `DATABASE_URL` | — (required) | PostgreSQL URL, e.g. `postgres://user:pass@host:5432/db?sslmode=require` |
| `VALKEY_URL` | `redis://localhost:6379/0` | Valkey URL (`rediss://` for TLS in the cloud) |
| `NATS_URL` | `nats://localhost:4222` | NATS server URL |
| `NATS_CREDS_FILE` | empty | path to a NATS `.creds` file (Synadia Cloud) |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:3000` | comma-separated list of allowed browser origins |
| `FREE_SHIPPING_THRESHOLD` | `999` | rupees; orders at or above this ship for free |
| `SHIPPING_FEE` | `79` | rupees below the threshold |
| `JWT_SECRET` | — (required) | secret for signing all JWTs (≥ 32 characters in production) |
| `ADMIN_USERNAME` / `ADMIN_PASSWORD` | — (required) | dashboard login (password ≥ 10 characters in production) |
| `TRUSTED_PROXIES` | empty | CIDRs whose `X-Forwarded-For` header is trusted (e.g. `0.0.0.0/0` behind Render) |
| `SESSION_TTL_MINUTES` | `30` | inactivity timeout and Valkey TTL |
| `SESSION_END_GRACE_MINUTES` | `2` | how long after `SESSION_END` a session is closed |
| `RATE_LIMIT_EVENTS_PER_MINUTE` | `120` | event requests per session per minute |
| `RATE_LIMIT_SESSIONS_PER_MINUTE` | `20` | new sessions per IP per minute (raise it while running the simulator) |
| `MODEL_PATH` / `MODEL_METADATA_PATH` | `../../ml/models/...` | ONNX model and metadata (Docker image sets `/app/models/...`) |
| `ONNXRUNTIME_LIB_PATH` | empty | path to the ONNX Runtime library (Docker image sets it) |
| `INFERENCE_TIMEOUT_MS` | `50` | slower predictions use the fallback rules |
| `RISK_LOW_THRESHOLD` / `RISK_MEDIUM_THRESHOLD` / `RISK_HIGH_THRESHOLD` | `0.65` / `0.70` / `0.80` | risk bands of the policy (chosen in the threshold study, see §15) |
| `INTERVENTION_COOLDOWN_SECONDS` | `60` | minimum gap between interventions |
| `MAX_INTERVENTIONS_PER_SESSION` | `2` | intervention budget |
| `MIN_EVENTS_FOR_INTERVENTION` | `5` | minimum shopper actions before any intervention |
| `HOLDOUT_PERCENT` | `10` | share of sessions in the holdout group (0–50) |
| `METRICS_PORT` | `9091` | private port for `/metrics` |

### Web app (`apps/web/.env.local`, Vercel, Compose build args)

| Variable | Default | Meaning |
|---|---|---|
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | API base URL as seen by the browser (built into the bundle) |
| `NEXT_PUBLIC_MIRA_IDLE_SECONDS` | `30` | seconds without activity before the SDK sends `IDLE` |

### Docker Compose (`.env` in the repository root)
`POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `NEXT_PUBLIC_API_URL`, `NEXT_PUBLIC_MIRA_IDLE_SECONDS`,
`JWT_SECRET`, `ADMIN_USERNAME`, `ADMIN_PASSWORD`, the rate limits, the policy variables and `GRAFANA_ADMIN_PASSWORD`.
Compose builds the internal URLs itself (for example `DATABASE_URL=postgres://…@postgres:5432/…`). Use only letters and
digits in the local Postgres password.

### Machine learning (`ml/.env`)
| Variable | Meaning |
|---|---|
| `DATABASE_URL` | PostgreSQL to read sessions and events from (e.g. `postgresql://mira:…@localhost:5432/mira`) |
| `API_URL` | API used by the simulator (default `http://localhost:8080`) |

### Tests
`API_URL`, `WEB_URL`, `DATABASE_URL`, `VALKEY_URL`, `ADMIN_USERNAME`, `ADMIN_PASSWORD`, `RATE_LIMIT_EVENTS_PER_MINUTE`,
`MIRA_FAILURE_TESTS=1` and optionally `MIRA_STOP_VALKEY`, `MIRA_START_VALKEY`, `MIRA_STOP_NATS`, `MIRA_START_NATS`
(the commands the failure tests run; default `docker compose stop/start …`).

---

## 9. How to run the project

### Everything with Docker (recommended)
```bash
docker compose up --build
```
- Shop: http://localhost:3000 · Admin: http://localhost:3000/admin
- API health: http://localhost:8080/health · Metrics: http://localhost:9091/metrics
- Prometheus: http://localhost:9090 · Grafana: http://localhost:3001 (user `admin`, password `GRAFANA_ADMIN_PASSWORD`)

### Infrastructure in Docker, apps on your machine
```bash
docker compose up -d postgres valkey nats
cd apps/api && go run ./cmd/api
cd apps/web && npm install && npm run dev
```
(The API needs CGO and ONNX Runtime for the model; without them it runs with the fallback rules.)
Do not run the Docker `api`/`web` containers at the same time — the ports would clash.

### Only one component
- API only: `cd apps/api && go run ./cmd/api` (needs PostgreSQL, Valkey and NATS URLs in `apps/api/.env`)
- Web only: `cd apps/web && npm run dev` (needs a running API at `NEXT_PUBLIC_API_URL`)
- Monitoring only: `docker compose up -d prometheus grafana`

### The machine learning pipeline
```bash
cd ml
python -m venv .venv
.venv\Scripts\activate          (Windows)   |   source .venv/bin/activate   (Linux/macOS)
pip install -r requirements.txt
python -m simulator.simulate_traffic --sessions 3000 --seed 2026   (set RATE_LIMIT_SESSIONS_PER_MINUTE high first)
python -m src.dataset                                     (wait ~3 minutes after the simulator)
python -m src.parity
python -m training.train
python -m evaluation.study --compare-with data/previous_model.onnx
python -m export.export_onnx
```
- The simulator writes every session with its persona to `ml/data/simulated_sessions.csv`. The dataset only uses
  the sessions in that file.
- `evaluation.study` checks calibration, tries the risk thresholds and computes results per persona. It saves
  `study.json` and two plots in `ml/evaluation/reports/`.
  - `--compare-with` is optional: it scores the same test rows with an older ONNX model. Copy
    `models/mira_risk_model.onnx` to `data/previous_model.onnx` before the export overwrites it.
- The new `ml/models/mira_risk_model.onnx` and `model_metadata.json` are copied into the API image on the next build.

**Treated vs holdout experiment:**
1. Start the API with `HOLDOUT_PERCENT=50`.
2. Run:
```bash
python -m simulator.simulate_traffic --sessions 5000 --seed 4040 --log-file data/holdout_experiment.csv
python -m evaluation.simulation_report --log-file data/holdout_experiment.csv     (wait ~3 minutes first)
```
The report compares conversion with a z-test and Fisher's exact test and saves `holdout_experiment.json`. The
latest results are summarised in `ml/evaluation/reports/results.md`.

---

## 10. Scripts and commands

| Make target | Plain command | What it does |
|---|---|---|
| `make up` / `make down` | `docker compose up --build -d` / `docker compose down` | start / stop everything |
| `make logs` | `docker compose logs -f api` | follow API logs |
| `make infra` | `docker compose up -d postgres valkey nats` | only the infrastructure |
| `make api` / `make web` | `cd apps/api && go run ./cmd/api` / `cd apps/web && npm run dev` | run the apps natively |
| `make lint` | `go vet ./...` and `npm run lint` | static checks |
| `make reset-db` | `docker compose down -v` | delete local data |
| `make test` | `docker run --rm -v "$PWD:/repo" -w /repo/apps/api golang:1.26-bookworm go test ./...` | Go unit tests (CGO inside Docker) |
| `make simulate` / `dataset` / `parity` / `train` / `export-model` | see section 9 | ML pipeline steps |
| `make observability` | `docker compose up -d prometheus grafana` | monitoring stack |
| `make test-integration` | `cd tests/integration && go test -count=1 -v ./...` | integration tests |
| `make test-failure` | `cd tests/integration && MIRA_FAILURE_TESTS=1 go test -count=1 -run Failure -v ./...` | stop/start services during tests |
| `make e2e` | `cd tests/e2e && npx playwright test` | browser tests |
| `make load` | `docker compose --profile load run --rm k6` | k6 load test |
| `make bench` | `go test -run xxx -bench=. -benchmem ./internal/features ./internal/policy ./internal/inference` | Go benchmarks |

**npm scripts (`apps/web`):** `dev`, `build`, `start`, `lint`. **npm scripts (`tests/e2e`):** `test`, `report`.

---

## 11. Deployment (free tier)

All parts run on free plans. The live demo uses Vercel, Render, Neon, Upstash and Synadia Cloud, with the API and the
data stores in Singapore. The order below matters because each service needs the URL of the previous one.

1. **PostgreSQL — Neon:** create a project in a region close to you (the demo uses AWS Singapore). Copy the **direct**
   (non-pooled) connection string.
   - It already contains `sslmode=require` and `channel_binding=require`; pgx supports both.
   - The tables and products are created on the first API start.
2. **Valkey — Upstash Redis (free):** create a database in the same region and copy its `rediss://…` URL.
   - The dashboard copies a whole `REDIS_URL="…"` line; use only the URL inside the quotes.
   - Aiven for Valkey (free plan) works the same way.
3. **NATS — Synadia Cloud (free):** create a user and download its `.creds` file.
   - The demo user may only publish and subscribe on `mira.>`.
   - Keep the file private, and delete the download once it is stored in Render.
4. **API — Render (free web service):** *New → Blueprint* with this repository and `render.yaml`. It gives a Docker build
   from the repository root, the `/health` health check, `APP_ENV=production` and a `JWT_SECRET` generated by Render.
   - Fill in the secrets: `DATABASE_URL`, `VALKEY_URL`, `ADMIN_USERNAME`, `ADMIN_PASSWORD` and
     `CORS_ALLOWED_ORIGINS` (your Vercel URL).
   - Under *Environment → Secret Files* add `nats.creds`; it is read from `/etc/secrets/nats.creds`. Secret files
     work on the free plan.
   - A Blueprint made from a public repository URL is not connected to GitHub, so new commits are not deployed by
     themselves. Use *Manual Deploy → Deploy latest commit*.
5. **Web — Vercel:** import the repository with **Root Directory = `apps/web`** and the framework preset **Next.js**.
   Add `NEXT_PUBLIC_API_URL=https://<your-api>.onrender.com` and `NEXT_PUBLIC_MIRA_IDLE_SECONDS=30`, then deploy.
   - If your Vercel account cannot import the repository (for example, because it belongs to another account), use the
     Vercel CLI from a clean export of `apps/web` (`git archive`), so no local `.env` files are uploaded:
     1. `npx vercel link`
     2. `npx vercel env add NEXT_PUBLIC_API_URL production` (and the same for `NEXT_PUBLIC_MIRA_IDLE_SECONDS`)
     3. `npx vercel deploy --prod`
   - Check that the project's framework preset is Next.js. With "Other", every page returns 404.
6. Put the final Vercel URL into Render's `CORS_ALLOWED_ORIGINS` and redeploy the API.

**Production safety built into the code:** with `APP_ENV=production` the API refuses to start if `JWT_SECRET` is shorter
than 32 characters, `ADMIN_PASSWORD` shorter than 10, `CORS_ALLOWED_ORIGINS` contains `*` or `localhost`, or
`DATABASE_URL` has no `sslmode=require`. It sends security headers (`X-Content-Type-Options`, `X-Frame-Options`,
`Referrer-Policy`, HSTS). `/metrics` listens on a separate port that Render does not expose; use
*Admin → Overview → System metrics* instead.

**Smoke test:** `https://<api>/health` shows postgres, valkey and nats `up` and `model: onnx:<version>`; the shop loads
products; DevTools shows `POST /api/v1/events → 200` without CORS errors; the admin dashboard works.

**Good to know:**
- Render free services sleep after about 15 minutes without traffic. Render warns that the first request can take 50 s
  or more; in our test (3 Dec 2026, after 18 idle minutes) it took 13.6 s, and the next one 0.17 s. Meanwhile the shop
  shows its loading state and the SDK retries.
- The free instance has 512 MB of memory and 0.15 CPU. The free plan does not show memory graphs; `docker stats` on
  the local Compose stack gives an estimate. On 3 Dec 2026 the API container used 88 MiB when idle and about 95 MiB and
  0.16 of a CPU core under the k6 load (39 requests/s), so memory is not a concern and the CPU limit only matters for
  sustained traffic.
- Training always happens locally; the model travels inside the Docker image.

---

## 12. Workflows

**Project workflow (one event's journey)**
browser action → SDK queue → batch sent → API validates → Valkey state updated → features → ONNX risk score →
policy decision → (maybe) intervention shown in the browser → shown/clicked/dismissed events → stored outcome →
dashboard.

**Shopper workflow**
open the store → search / filter / sort → open a product → add to cart → view cart → checkout → choose a (simulated)
payment method → place order → confirmation. If the shopper hesitates (for example stays idle with items in the cart), a
reminder, free-shipping note, recommendation or help message may appear once in a while.

**Admin (owner) workflow**
open `/admin` → log in → overview (KPIs, risk histogram, intervention outcomes, treated vs holdout, live metrics) →
sessions list (filter, search, paging) → session detail (risk over time, events, interventions, live features) → model
page (metrics, confusion matrix, feature importance, policy settings) → logout.

**Authentication**
- *Shoppers* are anonymous. The SDK creates an `anon_…` id in `localStorage`, calls `POST /api/v1/sessions` and gets a
  signed JWT (role `session`, valid 4 hours) that it sends as `Authorization: Bearer …` with every batch.
- *Admins* log in with the username/password from the environment and get a JWT (role `admin`, valid 8 hours), stored in
  `localStorage` by the dashboard.

**Authorization**
- `/api/v1/events` only accepts a `session` token, and every event must carry the same `session_id` as the token.
- `/api/v1/admin/*` (except login) only accepts an `admin` token. A wrong role gives 403, a missing or invalid token 401.
  When the dashboard gets a 401 it removes the token and sends the admin back to the login page.

**Search / filter workflow**
The search text, category and sort order live in the URL (`/?q=&category=&sort=`). The page calls
`GET /api/v1/products` with the same values; the API validates them and builds one parameterized SQL query.

**Intervention workflow**
risk band (low / medium / high) → evidence, budget and cooldown checks → list of actions that make sense right now →
skip dismissed types → decision stored (holdout sessions do not see it) → popup → outcome events → dashboard.

**ML training workflow**
simulator → sessions and events in PostgreSQL → dataset (one row per event, only past information) → group split by
session → three models → pick the best validation PR-AUC → ONNX export and check → metadata → API loads it and registers
the version.

**Not part of this project:** favorites/wishlists, user accounts for shoppers and file/image uploads.

---

## 13. API overview

| Method and path | Auth | Purpose |
|---|---|---|
| `GET /health` | none | status of postgres, valkey, nats and the model |
| `GET /api/v1/products?q=&category=&sort=&ids=` | none | catalogue, search, filter, sort (`relevance`, `price_asc`, `price_desc`, `rating`), compare (`ids`, max 4) |
| `GET /api/v1/products/:id` | none | one product |
| `GET /api/v1/products/:id/related` | none | 4 products from the same category |
| `GET /api/v1/categories` | none | categories with product counts |
| `GET /api/v1/store/settings` | none | currency, free-shipping threshold and shipping fee |
| `POST /api/v1/sessions` | IP rate limit | `{anonymous_user_id}` → `{session_id, token, expires_at}` |
| `POST /api/v1/events` | session JWT | batch of 1–50 events → `{accepted, duplicates, intervention}` |
| `POST /api/v1/admin/login` | IP rate limit (5/min) | `{username, password}` → `{token, expires_at, username}` |
| `GET /api/v1/admin/me` | admin JWT | who is logged in |
| `GET /api/v1/admin/overview?range=1h\|24h\|7d\|30d` | admin JWT | dashboard numbers and charts |
| `GET /api/v1/admin/sessions?status=&search=&page=&limit=` | admin JWT | session list |
| `GET /api/v1/admin/sessions/:id` | admin JWT | events, predictions and interventions of one session |
| `GET /api/v1/admin/sessions/:id/live` | admin JWT | current Valkey state and features |
| `GET /api/v1/admin/metrics` | admin JWT | latency percentiles, counters and rates |
| `GET /api/v1/admin/model` | admin JWT | model versions, metrics and policy settings |
| `GET /metrics` (port 9091) | private port | Prometheus metrics |

Example event batch:
```json
{
  "events": [
    {
      "event_id": "evt_3f1c2a9e-8b7d-4c21-9a55-0e6f7d1b2c3d",
      "session_id": "sess_5b9e1f0c2d7a4e3b8c6d1a2f",
      "event_type": "ADD_TO_CART",
      "timestamp": "2026-09-24T12:30:45.201Z",
      "page": "/product/112",
      "product_id": "112",
      "metadata": { "quantity": 1, "cart_items": 2, "cart_value": 3499 }
    }
  ]
}
```
Example response with an intervention:
```json
{
  "accepted": 1,
  "duplicates": 0,
  "intervention": {
    "intervention_id": "int_0a1b2c3d4e5f60718293a4b5",
    "type": "REMINDER", "priority": "low",
    "title": "Your items are waiting", "message": "Your selected items are still in your cart.",
    "cta_label": "Go to cart", "cta_url": "/cart"
  }
}
```
Errors always look like `{"error": "message"}` (400 invalid input, 401 no/invalid token, 403 wrong role, 404 not found,
409 `session_closed`, 413 body too large, 429 rate limited with `Retry-After`, 500 unexpected).

Event types: `SESSION_START`, `PAGE_VIEW`, `PRODUCT_VIEW`, `SEARCH`, `PRODUCT_CLICK`, `ADD_TO_CART`, `REMOVE_FROM_CART`,
`CART_UPDATE`, `CHECKOUT_START`, `CHECKOUT_EXIT`, `PURCHASE`, `IDLE`, `SESSION_END`, `INTERVENTION_SHOWN`,
`INTERVENTION_CLICKED`, `INTERVENTION_DISMISSED`.

---

## 14. Database and data model

| Table | What it stores |
|---|---|
| `products` | the 40 demo products (id, name, category, price in rupees, description, rating, stock) |
| `sessions` | one row per shopping session: start, last seen, end, status (`active` / `converted` / `abandoned`), total events, cart value, holdout flag |
| `events` | every event: client time (`event_time`) and server time (`received_at`), page, product, JSON metadata |
| `predictions` | every risk score with trigger event, model version, fallback flag and latency |
| `interventions` | every intervention decision (type, priority, reason, risk, holdout) and its outcome (shown, clicked, dismissed) |
| `model_versions` | trained models with metrics, feature names and which one is active |

**Session state in Valkey** (`session:{id}`, JSON, 30 min TTL): counters for page views, product views, clicks, searches,
idle events and cart changes, the unique viewed products, cart items and value, checkout start, timestamps of the last
activity / product view / cart change, the latest risk and model version, the holdout flag and the intervention history.

**The 24 features** (the same formulas in Go and Python, based on event time so they are reproducible):
`session_duration_sec`, `event_count`, `events_per_minute`, `page_views`, `products_viewed`, `unique_products`,
`product_repetition`, `click_count`, `search_count`, `searches_per_minute`, `cart_items`, `cart_value`,
`cart_additions`, `cart_removals`, `cart_changes`, `cart_instability`, `checkout_started`, `checkout_duration_sec`,
`checkout_exits`, `idle_count`, `time_since_last_activity_sec`, `time_since_product_view_sec`,
`time_since_cart_change_sec`, `session_stage`.

---

## 15. Machine learning

- **Data:** 3,000 simulated sessions (seed 2026) give 60,652 rows. 61.1 % of the rows come from abandoned sessions.
- **Label:** a session is `1` (abandoned) if it ended without a purchase, `0` if it converted.
- **No data leakage:** the dataset has one row per "model event" and each row only uses the events up to that moment.
  Purchase and session-end events never create rows, and the session status is never a feature.
- **Split:** train / validation / test = 70 / 15 / 15 **by session** (`GroupShuffleSplit`), so snapshots of one session
  never appear in two splits.
- **Candidates:** Logistic Regression (with scaling), Random Forest and XGBoost.
  - There is no class balancing. Abandoned is the bigger class, and balancing pushed every score about 0.1 below the
    real abandonment rate.
- **Selection:** highest validation PR-AUC (better than accuracy when classes are unbalanced).
- **Calibration:** Brier score 0.217 (always guessing the base rate gives 0.241) and expected calibration error 0.035.
  The scores are already close to the real abandonment rates, so there is no extra calibration step.
- **Thresholds:**
  - 37 threshold sets were tried on the validation split with the real policy rules.
  - 0.65 / 0.70 / 0.80 had the best session-level Youden J.
  - On the test split they reach 92.5 % of the abandoning sessions and 52.7 % of the converting ones. The old
    0.40 / 0.65 / 0.80 reached 97.2 % and 66.9 %.
- **Export:** the winner is converted to ONNX. The ONNX output is compared with the Python output on 2,000 rows
  (maximum difference 2.7·10⁻⁷).
- **Parity:** `tests/fixtures/feature_parity.json` contains real event sequences and the features Python computed;
  a Go test replays them and must get the same numbers.
- **Reports:** `ml/evaluation/reports/` has:
  - `results.md`, a summary of all experiments
  - `metrics.json`, `study.json` and the simulator reports
  - ROC, precision-recall, confusion-matrix, calibration and threshold plots

| Model | Split | ROC-AUC | PR-AUC | Precision | Recall | F1 |
|---|---|---|---|---|---|---|
| Logistic Regression | test | 0.625 | 0.692 | 0.630 | 0.920 | 0.748 |
| **Random Forest (selected)** | test | **0.670** | **0.725** | 0.640 | 0.915 | 0.753 |
| XGBoost | test | 0.665 | 0.722 | 0.642 | 0.885 | 0.745 |

- **Previous model:** the September model scores 0.661 / 0.712 on the same test sessions. Its earlier 0.739 / 0.818
  came from an older, smaller dataset (1,024 sessions).
- **Most important features:** search rate, number of searches, session duration and events per minute.
- **Weak point:** inside one persona the model can hardly separate buyers from abandoners (ROC-AUC 0.50–0.60). Most of
  its skill comes from recognising the persona.

---

## 16. Measured results

Measured on 3 Dec 2026 on a laptop (Windows 11 + WSL 2, 8 cores). The load test ran inside WSL next to the API.
More details are in `ml/evaluation/reports/results.md`.

| Metric | Target (spec) | Measured |
|---|---|---|
| Events API latency p95 (k6, 50 virtual shoppers, 10 events per request) | < 100 ms | **3.07 ms** (p50 1.93 ms, max 46.1 ms) |
| Throughput / errors in the load test | — | 39.3 requests/s ≈ 390 events/s, 0 % failed, 82,360 events received |
| Model inference | < 20 ms | p50 0.16 ms, p95 0.31 ms, p99 0.50 ms |
| Database write (background worker) | — | p50 7.2 ms, p95 10.0 ms, p99 13.1 ms |
| Valkey cache hit rate | — | 100 % |
| NATS backlog after the load test | — | 0 messages |
| Benchmark: feature extraction | — | 632 ns per call |
| Benchmark: policy decision | — | 127 ns per call |
| Benchmark: ONNX prediction (Random Forest) | — | 27.2 µs per call |
| Conversion of sessions with a decision, treated vs holdout (5,000 simulated sessions) | — | 23.7 % (1,643) vs 17.2 % (1,527): +6.6 points, p < 0.001 |
| The same with the fallback rules instead of the model | — | +1.1 points, p = 0.73 (not significant) |

- The treated-vs-holdout result comes from simulated shoppers whose click behaviour we programmed ourselves (§18).
- The measured +6.6 points matches the simulator's own log (6.8 points). So it shows that the measurement works; it is
  not a real business result.
- **Docker Compose run (3 Dec 2026, the whole stack in Docker Desktop, k6 as a container):**
  - Events API p95 3.26 ms (p50 2.10 ms, max 14.2 ms); 8,282 requests, 0 % failed.
  - Inference p95 0.30 ms; database write p95 12.8 ms.
  - The API container used 0.16 of a CPU core and about 95 MiB. Before the ONNX Runtime thread fix (§7) the same run
    used 2.7 cores and had a p95 of 7.17 ms.
- **Earlier run (September 2026, before the December updates):**
  - Events API p95 3.25 ms; inference p95 0.35 ms; database write p95 7.9 ms.
  - Benchmarks: 590 ns, 117 ns and 24.6 µs.
  - Treated vs holdout: 24.6 % vs 8.3 %, with only 24 holdout sessions.
- **Live deployment, light sample (3 Dec 2026, 48 events):**
  - Events API p50 6.0 ms and inference p50 0.20 ms on Render's free instance.
  - A browser round trip from our laptop took about 110–240 ms.

---

## 17. Testing

| Suite | How to run | What it covers |
|---|---|---|
| Go unit tests | `make test` (or `go test ./...` in `apps/api` with CGO) | validation, session state, tokens, rate limit, duplicate check, gzip, features, Go/Python parity, fallback, predictor, policy, metrics, production config |
| Integration tests | `cd tests/integration && go test -count=1 -v ./...` with the stack running | storage in Valkey and PostgreSQL, duplicates, gzip, invalid requests (400/401/403/413), rate limit (429), purchase → 409, predictions, no intervention for a closing page, intervention outcomes, admin auth on every admin route |
| Failure tests | same with `MIRA_FAILURE_TESTS=1` | Valkey stopped → API still answers and data is stored; NATS stopped → events arrive after restart |
| End-to-end | `cd tests/e2e && npm ci && npx playwright install chromium && npx playwright test` | shopping and checkout, a new visit recorded right away, offline → events delivered later, intervention click and dismiss, admin login and pages |
| Load | `make load` (or `k6 run tests/load/events_load.js`) | throughput, p95 latency and error rate |
| Benchmarks | `make bench` | feature extraction, policy decision, prediction |

**Test mode:** some tests need an intervention quickly. Start the API with `RISK_LOW_THRESHOLD=0.05`,
`MIN_EVENTS_FOR_INTERVENTION=3`, `HOLDOUT_PERCENT=0` and keep `RATE_LIMIT_EVENTS_PER_MINUTE=120` for the flood test; for
the load test raise both rate limits. Put `ADMIN_USERNAME`/`ADMIN_PASSWORD` in the environment for the admin tests.
Admin logins are limited to five per minute per IP address, so wait a minute between the integration tests and the
end-to-end admin test; otherwise the admin test's login can get `429`.

---

## 18. Assumptions

- All training data is **synthetic** — generated by the simulator with five shopper personas.
- The store is a simulator: prices are in Indian rupees, there are no real payments and checkout collects no personal data.
- The shopper's cart is kept in the browser (`localStorage`); the behavioral data is what matters and that goes to the database.
- In the simulator, clicking an intervention can turn some abandoning shoppers into buyers (15 %). This effect is made up
  so that the treated-vs-holdout measurement can be demonstrated.

## 19. Limitations

- Render's free plan sleeps when idle, so the first request after a pause is slow (13.6 s in our test).
- The free plans have limits:
  - Render: 512 MB and 0.15 CPU.
  - Neon: 100 compute-hours per month. While the API is awake, its sweeper keeps the database awake too.
  - Upstash: 500,000 commands per month.
  - Synadia Cloud: one NATS connection, so only one API instance can be connected at a time.
- Core NATS has no disk persistence. While the API knows that NATS is reconnecting it buffers messages and delivers them
  later, but a message published in the short moment before it notices a dead connection, or still in memory when the
  API process stops, is lost (JetStream would fix this).
- A visit that is closed before the API has created its session (for example during a Render cold start) is not
  recorded, because events can only be sent with a session token.
- Behind Render's proxy the per-IP rate limit is best effort; the per-session limit cannot be bypassed.
- The model is only as good as the synthetic data (ROC-AUC ≈ 0.67) and has never seen real shoppers. Inside one persona
  it can hardly separate buyers from abandoners.
- The treated-vs-holdout comparison only measures the effect that the simulator was programmed to have. It is not a
  causal proof for real shoppers.
- The API runs as a single instance; the sweeper and metrics assume that.
- Running the Go API outside Docker needs CGO and the ONNX Runtime library.

## 20. Future work

Edge inference in the browser, uplift / causal modelling, online learning and automatic retraining, NATS JetStream,
richer sequence models, reinforcement-learning policies and distributed session state — all intentionally left out of
this minor project.

## 21. Free third-party services

| Service | Used for | Link |
|---|---|---|
| Vercel (Hobby) | hosting the Next.js web app | https://vercel.com |
| Render (Free web service) | hosting the Go API as a Docker container | https://render.com |
| Neon (Free) | managed PostgreSQL | https://neon.tech |
| Upstash (Free), or Aiven for Valkey (Free) | managed Redis-protocol store for the session state | https://upstash.com · https://aiven.io |
| Synadia Cloud (Free) | managed NATS | https://www.synadia.com/cloud |
| GitHub | source code; Render builds the API image from the public repository | https://github.com |
