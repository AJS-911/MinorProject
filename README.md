# MIRA-Stream

**Real-time behavioral analytics and adaptive interventions for an online store.**

MIRA-Stream is our B.Tech minor project. It watches how a shopper behaves in a demo e-commerce store, predicts in real time
whether the shopper is about to leave without buying (cart / session abandonment), notices the moment the pointer heads
for the tab bar, and — only when it is really useful — takes one of 14 retention actions: a cart reminder, progress
towards free shipping, a real single-use coupon, the delivery date, the store's own help chat, a saved-cart link and
more. It learns which action works, serves many stores with their own settings, webhooks and models (pretrained on real
shopper data and fine-tuned per store), and shows everything on an admin dashboard.

**Live demo:** shop at https://mira-stream.vercel.app and API health at https://mira-api-29br.onrender.com/health.
Both run on free plans, so the first request after a quiet period can take up to a minute (see §11).

**Demo recordings:** videos and screenshots of the store and the admin dashboard, recorded from real runs, are in
[demo-recordings/](demo-recordings/).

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
| Raw events | A small browser SDK records page views, product views, searches, clicks, cart changes, checkout steps, inactivity and **exit intent** (the pointer leaving through the top of the page, or the tab being hidden). It batches, compresses and retries them. |
| Session state | Every event updates a live session record in **Valkey** (an in-memory store). If Valkey loses the data, the state is rebuilt from **PostgreSQL**. |
| Predict the outcome | 25 simple behavioral features are calculated and a machine learning model (Random Forest, exported to **ONNX**) gives a risk score between 0 and 1. A store can also get **its own model**: pretrained on real shoppers (the public REES46 dataset), fine-tuned on the store's sessions and calibrated. |
| Can an intervention help? | A separate **policy** only offers actions that fit the moment: 14 actions, each with a rule and a minimum risk band (a coupon needs high risk and a cart above the minimum, free-shipping add-ons need a cart below the threshold, help chat needs a checkout in progress). Exit intent with a cart counts as high risk. Types the shopper dismissed or already saw are skipped. A **holdout group** (10 % of sessions) lets us measure whether interventions really change conversion. |
| Which action? | The store chooses **fixed rules**, a **random test** or **learning from its rules**: start with the action the rules pick and switch only when another action has clearly sold more to the same kind of shoppers. The random test and the learning mode may also **show nothing**, so MIRA learns where a popup does more harm than good. Actions are compared per situation: where the shopper is (browsing, cart, checkout) and how they act (comparing, hesitating, going straight ahead). Every decision logs the options it had and the probability of its choice, so the effect of each action can be estimated later against the holdout and other policies can be replayed offline. |
| Many stores | Each store (a *site*) has a public key, allowed origins, action switches, offers, button links, **signed webhooks** to its own backend, a product feed and its own model. A one-line script (`mira.js`) adds MIRA to any store; actions the store wants to show itself (for example its own chat) arrive as browser events. |
| Latency | The fast path only touches Valkey and the in-process model. Saving to the database happens in the background through **NATS**. If the model is slow, simple rules are used instead. |
| Uncertainty | No intervention until the shopper has done at least 5 things; the rule-based fallback is only allowed to show low-priority messages. |
| Cost | Interventions cost the shopper's attention, so there is a 60 s cooldown, a maximum of 2 per session and no repeat of a type. Coupons cost money: single use, one per shopper per week, within a daily budget. Messages only state facts from the store (real stock, real cart counts, real delivery dates), never fake urgency. |

The purpose of the project is to show a complete, measurable, production-style system — from the browser to the model and
back — while keeping the code simple enough to explain line by line.

---

## 2. Features

**Demo store (shopper side)**
- Product catalogue with 40 products in 5 categories, search, category filter and sorting
- Product page with quantity selector, honest stock status ("Only 8 left" at 10 or less), delivery dates and related products
- Compare page (2–4 products side by side)
- Cart with quantity changes, shipping calculation and a free-shipping progress bar
- Checkout through the API: server-side prices and stock, coupon codes, cash on delivery, UPI, card and card EMI
  (simulated, from ₹3,000), the order-by time and the delivery window, and an order confirmation with the discount
- Saved carts: a link that restores the cart on any device, emailed only with the shopper's consent
- A rule-based help chat that answers from the store's real settings (delivery, shipping, returns, payment, coupons, cart)
- A webhook receiver (`/api/mira/webhook`) that checks MIRA's signature and sends saved-cart and abandoned-cart emails

**Retention actions (chosen by MIRA)**

| Action | When it can be used | What the shopper sees |
|---|---|---|
| Help chat | high risk, at checkout | the store's own chat opens with an offer to help |
| Coupon | high risk, cart above the minimum, budget left | a single-use code, applied at checkout |
| Save cart | high risk, items in the cart | a form to save the cart (email optional, with consent) |
| Checkout or compare help | medium risk | a link to finish the order, or to compare the products viewed |
| Payment and returns | medium risk, items in the cart | cash on delivery, UPI and cards, free returns, prices include GST |
| Cheaper alternative | medium risk | a similar in-stock product at least 20 % cheaper |
| Low stock | medium risk | the real number left (10 or less) |
| Pay later / EMI | medium risk, cart above the EMI minimum | the store's EMI message |
| Free-shipping progress | low risk, cart below the threshold | how much is missing and cheap in-stock add-ons with an Add button |
| Free shipping unlocked | low risk, cart above the threshold | that this order ships free |
| Delivery date | low risk, items in the cart | "order in the next 2 h 15 min, arrives Wed – Fri" |
| Popular product | low risk | how many carts a product was added to this week (only 3 or more) |
| Recommendation | low risk | similar products to the one viewed last |
| Cart reminder | low risk | the items are still in the cart |

**MIRA event SDK (inside the web app, and as `mira.js` for other stores)**
- Anonymous user id, a site key and a signed session token
- Event batching (every 5 s or 10 events), immediate sending of important events
- gzip compression for larger batches, retries with exponential backoff, re-queueing while offline
- Inactivity (idle) detection, exit-intent detection and a best-effort "session end" when the tab is closed
- `mira.js`: one script tag for any store; decisions also arrive as `mira:intervention` browser events, and actions a
  store shows itself (for example its own chat) are sent only there

**Backend (Go)**
- Validation, size limits, gzip support, JWT authentication, rate limiting and duplicate-event protection
- Sites: public keys, allowed origins (checked when a session starts), settings, product feeds and data kept per site
- Live session state in Valkey, rebuilt from PostgreSQL when needed
- Asynchronous persistence through NATS with retries
- A sweeper that marks inactive sessions as abandoned, sends the `session.abandoned` webhook and deletes expired saved carts
- 25-feature engine, ONNX Runtime inference with timeout and rule-based fallback
- Model registry: a store's own models are kept in PostgreSQL, served per site, tested as a challenger on a share of new
  sessions and rolled back with one click; site models can carry calibration and their own risk bands
- Intervention policy: risk bands, exit intent, eligibility per action, evidence gate, cooldown, budget, holdout, and
  rules / random / rules-first learning with logged propensities; the last two can also choose to show nothing
- Store endpoints: orders, coupons with a daily budget, saved carts, delivery estimate and the help assistant
- A webhook outbox that signs every message (HMAC-SHA256 with a timestamp) and retries for up to about 3 hours

**Machine learning (Python)**
- A traffic simulator with 5 shopper personas that sends sessions through the real API; each persona reacts differently
  to each action, and most leavers show exit intent first. The pauses between product views and cart additions are
  sampled from real REES46 sessions, and a seed gives every policy the same shoppers
- Leak-free training dataset built by replaying events
- Logistic Regression vs Random Forest vs XGBoost comparison, plots and metrics
- ONNX export with a correctness check, and a Go/Python feature-parity test
- Real data: the public **REES46** e-commerce dataset is streamed and converted into the same events and features;
  importers for **GA4 BigQuery exports** and **Segment** e-commerce events use the same converter
- Pretraining on REES46, per-site fine-tuning (continued XGBoost training), Platt calibration, threshold choice and a
  data-scarcity study, with upload to the API
- Policy experiments (fixed rules, a random test, Thompson sampling and two versions of rules-first learning, cold or
  started from a random test) on the same simulated shoppers: the exact effect of each policy, paired comparisons, how
  close each policy gets to the best action per situation, how often it follows the rules, uplift per situation and
  action, and off-policy estimates (IPS, SNIPS, direct method, doubly robust)

**Admin dashboard**
- Login and a site selector
- Overview with KPIs, risk histogram, intervention outcomes, treated vs holdout comparison and live system metrics
- Sessions explorer with filters, search and paging
- Session detail with risk-over-time chart, event timeline, live state, and for every decision: the action, why, which
  options it had, how it was chosen and with what probability, and the coupon if one was given
- Learning page: purchases after each action against the holdout, per situation; what the rules pick, what the
  learning mode shows and the comparisons behind it; and a "start learning again" button
- Settings: demo mode, selection mode, every action on or off (or shown by the store's own page), offers, button links,
  webhooks (secret, test event, delivery log), product feed, the script tag for the store, and new sites
- Model page: which model serves the site, challenger tests, rollback, sessions by model, and the base model's metrics

**Observability and testing**
- Prometheus metrics endpoint and a Grafana dashboard (Docker Compose)
- Mailpit in Docker Compose to read the emails the demo store sends
- Go unit tests, integration tests, failure tests, Playwright end-to-end tests, Python importer tests, k6 load test and
  Go benchmarks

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
| Real shopper data | REES46 multi-category store events (October 2019), streamed from data.rees46.com |
| Email | nodemailer in the store's webhook receiver; Mailpit catches the emails locally |
| SDK bundle | esbuild builds `mira.js` for other stores |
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
| `nodemailer` | the demo store's webhook receiver sends saved-cart and abandoned-cart emails over SMTP |
| `esbuild` | bundles the SDK into `public/mira.js` for other stores (`npm run build:sdk`) |

**npm — `tests/e2e/package.json`:** `@playwright/test` (browser tests) and `@types/node`.

**Python — `ml/requirements.txt`**

| Package | Why |
|---|---|
| `pandas`, `numpy` | working with the dataset |
| `psycopg[binary]` | reading sessions and events from PostgreSQL |
| `python-dotenv` | loading `ml/.env` |
| `requests` | the simulator sends HTTP requests to the API |
| `scikit-learn` | Logistic Regression, Random Forest, data splits and metrics |
| `scipy` | significance tests (binomial, Fisher's exact, normal) in the policy and simulation reports |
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
   │  MIRA SDK: site key, batches, gzip, retries, exit intent; other stores load /mira.js
   ▼
 Go API  http://localhost:8080  (container "api")
   ├─ validation · JWT · rate limit · duplicate check · site key and origin
   ├─ FAST PATH ─► Valkey (session state) ─► 25 features ─► the site's ONNX model ─► policy ─► response
   ├─ ASYNC PATH ─► NATS ─► persistence worker (same process) ─► PostgreSQL
   ├─ WEBHOOKS ─► outbox table ─► signed POST to the store's backend ─► web /api/mira/webhook ─► Mailpit (:8025)
   └─ :9091/metrics ─► Prometheus (:9090) ─► Grafana (:3001)

 Python (ml/, runs on your machine):
   simulator ─► API ;  PostgreSQL ─► dataset ─► training ─► ONNX file ─► API image
   REES46 ─► base model ;  a site's sessions (or GA4 / Segment export) ─► fine-tuned model ─► upload to the API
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
7. If the batch contains a "model event" (including `EXIT_INTENT`), the 25 features are calculated, the session's
   model (the site's own model, or the base model) gives a risk score (with a 50 ms timeout and rule-based fallback),
   and the prediction is published to NATS.
8. The policy checks the gates, finds the risk band, lists the eligible actions from the store's facts (catalogue,
   stock, cart counts, delivery dates, coupon budget) and chooses one with the site's selection mode. For a coupon the
   API first issues a real single-use code. The decision is published to NATS; the browser gets the message only if
   the session is not in the holdout group.
9. The state is saved back to Valkey and a session snapshot is published.

### Async path

`mira.events.raw`, `mira.events.session`, `mira.predictions` and `mira.interventions` are consumed by the persistence
worker (queue group `mira-persistence`), which writes to PostgreSQL with up to 3 attempts. A sweeper runs every minute and
marks sessions as `abandoned` after 30 minutes of inactivity (or 2 minutes after a `SESSION_END`); for sessions with a
cart it queues the `session.abandoned` webhook. A webhook dispatcher sends queued webhooks every 2 seconds and retries
failed ones after 1 minute, 5 minutes, 30 minutes and 2 hours. Sites, the product catalogue and the learning statistics
are cached in memory and refreshed every 30–60 seconds.

---

## 6. Folder and file structure

```text
Mira Stream/
├── README.md                     this file
├── docker-compose.yml            local stack: postgres, valkey, nats, api, web, mailpit, prometheus, grafana (+ k6 profile)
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
│   │       ├── sites/            sites, their settings and validation, and the in-memory site registry (+ tests)
│   │       ├── shop/             catalogue, store settings, orders, coupons, saved carts, delivery estimate, help assistant (+ tests)
│   │       ├── webhooks/         signed webhook outbox with retries (+ tests)
│   │       ├── learning/         each action compared with the rules' choice per site and situation, for the learning mode
│   │       ├── money/            rupee formatting with Indian digit grouping (+ tests)
│   │       ├── events/           event struct, event types, batch validation (+ tests)
│   │       ├── sessions/         session state and its update rules, Valkey store, SQL, sweeper (+ tests)
│   │       ├── features/         the 25 features and the Go/Python parity test
│   │       ├── inference/        ONNX model loading, fallback, predictor, calibration, base and site models (+ tests)
│   │       ├── policy/           the action table, gates, selection (rules, random, rules-first learning) and texts (+ tests)
│   │       ├── ingest/           the fast path: create session, process a batch, store facts and intervention decisions
│   │       ├── worker/           NATS subscribers that write to PostgreSQL
│   │       ├── admin/            admin login, dashboard queries, sites, learning and model handlers
│   │       └── metrics/          counters, latency percentiles and the Prometheus handler (+ tests)
│   │
│   └── web/                      Next.js app (shop + SDK + admin)
│       ├── Dockerfile            production image (standalone Next.js server)
│       ├── .env.example          API URL, site key, idle time, and the webhook receiver's secret and SMTP settings
│       ├── scripts/build-sdk.mjs builds public/mira.js (generated, not in git) with esbuild
│       ├── public/images/categories/   one SVG icon per product category
│       └── src/
│           ├── app/
│           │   ├── layout.tsx, globals.css, icon.svg     root layout, Tailwind, site icon
│           │   ├── (shop)/        store pages: catalog, product/[id], cart, cart/restore/[token], checkout, order-success, compare
│           │   ├── api/mira/webhook/  the store's webhook receiver (signature check, emails)
│           │   └── admin/         dashboard pages: login, overview, sessions, sessions/[id], learning, settings, model
│           ├── components/
│           │   ├── common/        Loading and ErrorMessage
│           │   ├── shop/          header, search, filters, product card/grid/image, cart row, order summary, help chat, …
│           │   ├── mira/          MiraProvider, InterventionPopup, save-cart form, copy button
│           │   └── admin/         nav, site selector, panels, charts, tables, settings, webhooks, models, integration snippet
│           └── lib/
│               ├── api.ts         API base URL, fetch helper and ApiError
│               ├── useApi.ts      data/loading/error hook with optional polling
│               ├── cart.ts        cart store (localStorage) and useCart()
│               ├── lastOrder.ts   last order summary for the success page
│               ├── pricing.ts, format.ts, types.ts
│               ├── adminAuth.ts, adminTypes.ts, adminSite.ts   admin token, dashboard types, selected site
│               ├── storeApi.ts, coupon.ts, chat.ts, actions.ts   session calls, remembered coupon, chat state, action names
│               └── mira/          the event SDK: config, ids, session, transport, tracker, types, embed (mira.js)
│
├── ml/                           Python machine learning (run commands from inside ml/)
│   ├── requirements.txt, .env.example
│   ├── src/                      config, database and admin API access, Python feature rules, dataset builder, parity fixture
│   ├── simulator/                shopper personas (with responses per action) and the traffic simulator
│   ├── training/                 train.py (three models on simulated data), pretrain.py (base model on REES46)
│   ├── realdata/                 shared event converter, REES46 streaming import, GA4 and Segment importers, comparison
│   ├── sites/finetune.py         fine-tunes the base model on one site, calibrates, picks thresholds, exports, uploads
│   ├── evaluation/               evaluate.py, study.py, simulation_report.py, policy_experiment.py, policy_report.py,
│   │                             policy_replay.py
│   │                             + reports/ (results.md, JSON, PNG plots)
│   ├── export/export_onnx.py     converts the best model to ONNX and checks it
│   ├── models/                   mira_risk_model.onnx + model_metadata.json (base model in the API image),
│   │                             base/ (REES46 booster and report), sites/<site>/ (fine-tuned ONNX and metadata)
│   ├── tests/                    importer and converter tests (python -m unittest)
│   └── data/                     datasets and run logs (generated, not in git)
│
├── schemas/features.json         the ordered list of the 25 features shared by Go and Python
├── infrastructure/               Prometheus config, Grafana data source, dashboard provider and dashboard JSON
├── demo-recordings/              videos and screenshots of the store and the admin dashboard (see its README)
└── tests/
    ├── fixtures/feature_parity.json   events + expected features created by Python, checked by Go
    ├── integration/              black-box Go tests against the running stack (incl. failure tests)
    ├── e2e/                      Playwright tests (shop, interventions, retention flows, mira.js on another site, admin)
    └── load/events_load.js       k6 load test
```

**Most important files in simple words**

| File | Purpose |
|---|---|
| `apps/api/cmd/api/main.go` | Starts the API: loads config, connects to PostgreSQL/Valkey/NATS, creates the schema, loads the model, starts the worker, the sweeper and both HTTP servers. |
| `apps/api/internal/ingest/service.go` | The heart of the fast path — processes one batch of events from start to finish. |
| `apps/api/internal/sessions/state.go` | How each event changes the session state (the same rules exist in `ml/src/features.py`). |
| `apps/api/internal/features/features.go` | Turns the session state into the 25 model features. |
| `apps/api/internal/inference/predictor.go` | Runs the ONNX model with a timeout and falls back to rules when needed. |
| `apps/api/internal/inference/models.go` | Keeps the base model and every site's own models, and picks one per session. |
| `apps/api/internal/policy/policy.go` | The action table: which actions fit the moment, the gates and the risk bands. |
| `apps/api/internal/policy/selection.go` | Rules, random and rules-first learning with propensities; the comparisons behind each switch. |
| `apps/api/internal/ingest/interventions.go` | Gathers the store facts, asks the policy, issues coupons and logs the decision. |
| `apps/api/internal/sites/model.go` | Site settings, defaults for new sites and the demo store, and validation. |
| `apps/api/internal/webhooks/outbox.go` | Signs and sends webhooks with retries. |
| `apps/api/internal/database/schema.go` | All tables and indexes (created automatically on start). |
| `apps/web/src/lib/mira/tracker.ts` | The browser SDK: queue, batching, idle detection, flushing and intervention callbacks. |
| `apps/web/src/components/mira/InterventionPopup.tsx` | Shows an intervention and reports shown / clicked / dismissed. |
| `apps/web/src/lib/mira/embed.ts` | The `mira.js` script for other stores. |
| `ml/simulator/simulate_traffic.py` | Creates realistic sessions through the real API. |
| `ml/training/train.py` and `ml/export/export_onnx.py` | Train, compare, pick and export the model. |
| `ml/realdata/rees46.py` and `ml/sites/finetune.py` | Real data import, and fine-tuning a model for one site. |
| `ml/evaluation/policy_report.py` | Compares selection modes and replays policies offline. |
| `ml/evaluation/policy_replay.py` | Replays rules-first learning on logged decisions to show how much evidence it needs and which way of counting it learns fastest. |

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
  and inserts the 40 demo products (an existing product keeps its data; its stock is topped up to the seed level). This works the same on local PostgreSQL and on Neon.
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
| `HOLDOUT_PERCENT` | `10` | share of sessions in the holdout group (0–50); demo mode uses 0 for its site |
| `LEARNING_DELAY_SECONDS` | `300` | a decision's outcome only counts for the learning mode after this long, so purchases do not count before abandonments are closed |
| `DEMO_WEBHOOK_URL` / `DEMO_WEBHOOK_SECRET` | empty | webhook URL and secret (≥ 32 characters) for the demo store; set both or neither |
| `METRICS_PORT` | `9091` | private port for `/metrics` |

### Web app (`apps/web/.env.local`, Vercel, Compose build args)

| Variable | Default | Meaning |
|---|---|---|
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | API base URL as seen by the browser (built into the bundle and into `mira.js`) |
| `NEXT_PUBLIC_MIRA_SITE_KEY` | `pk_demo_store` | the demo store's site key |
| `NEXT_PUBLIC_MIRA_IDLE_SECONDS` | `30` | seconds without activity before the SDK sends `IDLE` |
| `MIRA_WEBHOOK_SECRET` | empty | server-only; the demo site's webhook secret (same value as `DEMO_WEBHOOK_SECRET`). Without it the receiver answers 503 |
| `SMTP_URL` | empty | server-only; for example `smtp://mailpit:1025`. Without it webhooks are accepted but no email is sent |
| `STORE_URL` | the request's origin | server-only; public store URL used in email links |
| `MAIL_FROM` | `MIRA Store <no-reply@localhost>` | server-only; sender of the emails |

### Docker Compose (`.env` in the repository root)
`POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `NEXT_PUBLIC_API_URL`, `NEXT_PUBLIC_MIRA_IDLE_SECONDS`,
`JWT_SECRET`, `ADMIN_USERNAME`, `ADMIN_PASSWORD`, the rate limits, the policy variables, `GRAFANA_ADMIN_PASSWORD` and
`DEMO_WEBHOOK_SECRET` (optional; when set, Compose connects the API to the web container's webhook receiver and Mailpit).
Compose builds the internal URLs itself (for example `DATABASE_URL=postgres://…@postgres:5432/…`). Use only letters and
digits in the local Postgres password.

### Machine learning (`ml/.env`)
| Variable | Meaning |
|---|---|
| `DATABASE_URL` | PostgreSQL to read sessions and events from (e.g. `postgresql://mira:…@localhost:5432/mira`) |
| `API_URL` | API used by the simulator (default `http://localhost:8080`) |
| `ADMIN_USERNAME` / `ADMIN_PASSWORD` | admin login used by the policy experiments and by `sites.finetune --register` |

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
- Mailpit (emails sent by the demo store): http://localhost:8025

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
python -m simulator.simulate_traffic --sessions 3000 --seed 2026   (set RATE_LIMIT_SESSIONS_PER_MINUTE high first;
                                                                    --timing simple for the old fixed pauses)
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

**Which action works (policy experiments):** start the API with `HOLDOUT_PERCENT=10`, `SESSION_END_GRACE_MINUTES=0`,
`LEARNING_DELAY_SECONDS=75` and high rate limits, put `ADMIN_USERNAME` / `ADMIN_PASSWORD` in `ml/.env`, switch the
demo site's own model off in Admin → Model (the recorded runs used the base model), then:
```bash
python -m evaluation.policy_experiment --selection random --seed 2027 --sessions 10000 --delay 0.05 --log-file data/policy_v3_random.csv
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --keep-learning --log-file data/policy_v3_rules_first_warm.csv
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --log-file data/policy_v3_rules_first_cold.csv
python -m evaluation.policy_experiment --selection rules  --seed 2027 --sessions 10000 --delay 0.05 --log-file data/policy_v2_rules.csv
python -m evaluation.policy_report --run random=data/policy_v2_random.csv --run thompson_warm=data/policy_v2_bandit_warm.csv \
  --run rules=data/policy_v2_rules.csv --run thompson_cold=data/policy_v2_bandit_cold.csv \
  --run random_repeat=data/policy_v3_random.csv --run rules_first_warm=data/policy_v3_rules_first_warm.csv \
  --run rules_first_cold=data/policy_v3_rules_first_cold.csv
python -m evaluation.policy_replay --contexts data/policy_v2_rules.csv --random-run data/policy_v2_random.csv --passes 2,5,10,20 --seeds 6
python -m evaluation.policy_experiment --selection random --seed 3001 --sessions 10000 --delay 0.05 --log-file data/policy_v4_random_3001.csv
for seed in 3002 3003 3004 3005; do
  python -m evaluation.policy_experiment --selection random --seed $seed --sessions 10000 --delay 0.05 --keep-learning --log-file data/policy_v4_random_$seed.csv
done
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --keep-learning --log-file data/policy_v4_warm.csv
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --keep-learning --log-file data/policy_v4_third_round_warm.csv
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --log-file data/policy_v4_cold.csv
python -m evaluation.policy_report --run rules=data/policy_v2_rules.csv --run r3_warm=data/policy_v3_rules_first_warm.csv \
  --run r3_cold=data/policy_v3_rules_first_cold.csv --run r4_warm=data/policy_v4_warm.csv \
  --run r4_old_rule_warm=data/policy_v4_third_round_warm.csv --run r4_cold=data/policy_v4_cold.csv \
  --output evaluation/reports/policy_experiment_round4.json
```
- Each run switches the demo site's selection mode, switches "show nothing" on and switches the site's webhook events
  off (so simulated abandoned carts do not reach the store). It restarts the site's learning window unless
  `--keep-learning` is given, so the warm run starts from what the random test showed. Put the site back in
  Admin → Settings afterwards.
- The `policy_v2_*` runs are from the second round; the two Thompson-sampling runs need the code of commit `07797f3`.
  The third round's rules-first runs need the code of commit `e692415`. In the fourth round the five random tests use
  other shoppers (seeds 3001 to 3005) and keep one learning window; `policy_v4_third_round_warm` runs the code of
  `e692415` after the site's `learning_since` is set back to the start of the first random test, so it learns from
  the same random tests and also from the new rule's warm run.
- `evaluation.policy_replay` replays the rules run's decisions with simulated purchases to show how much evidence the
  learning mode needs: it starts from no random test, from the logged random run, or from simulated random tests of
  several sizes. It compares six ways to count the evidence (`--variants`): only decisions where the rules picked the
  same action or every decision in the situation, plain purchases or purchases against expectations, shared across
  situations as far as they agree, and, as a ceiling no store can reach, knowing who would have bought anyway. It saves
  `policy_replay.json`.
- The same `--seed` gives every run the same shoppers (persona, plan and reactions), so runs are compared session by
  session. The runs keep `--timing simple` (the default here) so they stay comparable with earlier runs.
- The report uses each shopper's planned outcome to count exactly the purchases a policy added or lost, compares runs
  on the same shoppers, and measures how close each policy gets to the best action per situation. It saves
  `policy_experiment.json` (rounds two and three) or the file given with `--output` (`policy_experiment_round4.json`).

**Real data and per-site models:**
```bash
python -m realdata.rees46                  (streams the start of the public REES46 October 2019 file, about 2.4 M events)
python -m training.pretrain                (base XGBoost model → models/base/)
python -m sites.finetune --site demo --register --activate
python -m sites.upload --site demo --activate --api-url https://<api>   (upload the saved model elsewhere, no retraining)
python -m realdata.profile                 (pauses between real product views and cart additions → simulator/real_gaps.json)
python -m realdata.compare --site demo     (real vs simulated sessions; repeat --site to compare several sites)
python -m unittest discover -s tests -t .  (importer tests)
```
`sites.finetune` reads the site's finished sessions from PostgreSQL. A store can bring its own history instead:
`--source ga4 --input events.jsonl` (a BigQuery export of the GA4 `events_*` table as JSON lines) or
`--source segment --input tracks.jsonl` (Segment page and e-commerce track calls), with `--currency-rate` to convert
prices to rupees. With `--register` the model is uploaded to the API (`--api-url` for another server); `--activate`
serves it right away. The admin's Model page can also test it as a challenger or roll it back.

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

**npm scripts (`apps/web`):** `dev` and `build` (both build `mira.js` first), `build:sdk`, `start`, `lint`.
**npm scripts (`tests/e2e`):** `test`, `report`. **Python tests (`ml`):** `python -m unittest discover -s tests -t .`.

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
- Training always happens locally; the base model travels inside the Docker image.
- A site's own model is uploaded to the running API and stored in PostgreSQL, so it survives redeploys without a new
  image: `python -m sites.upload --site demo --activate --api-url https://<your-api>.onrender.com` sends the saved model
  in `ml/models/sites/demo/` (put the production admin login in `ml/.env` for that command only).
- Webhooks for the demo store are optional. To use them, set the same random secret as `DEMO_WEBHOOK_SECRET` on Render
  and `MIRA_WEBHOOK_SECRET` on Vercel, and `DEMO_WEBHOOK_URL=https://<your-web>.vercel.app/api/mira/webhook` on Render.
  Without `SMTP_URL` the receiver accepts webhooks but sends no email.

---

## 12. Workflows

**Project workflow (one event's journey)**
browser action → SDK queue → batch sent → API validates → Valkey state updated → features → ONNX risk score →
policy decision → (maybe) intervention shown in the browser → shown/clicked/dismissed events → stored outcome →
dashboard.

**Shopper workflow**
open the store → search / filter / sort → open a product → add to cart → view cart → checkout → enter or keep a coupon →
choose a (simulated) payment method → place order (the API checks prices, stock and the coupon) → confirmation. If the
shopper hesitates or moves to leave, MIRA may step in once in a while, for example:
- exit intent with a ₹5,499 cart → a 5 % coupon → "Apply at checkout" → the discount appears in the order summary
- a ₹599 cart → "You are ₹400 away from free shipping" with three cheap add-ons and an Add button
- moving to leave at checkout → the store's own help chat opens and answers delivery, returns and payment questions
- moving to leave with a cart → "Save my cart" → a restore link, emailed only after the shopper ticks the consent box;
  if the shopper does not come back, the store sends one reminder when the session is closed as abandoned

**Admin (owner) workflow**
open `/admin` → log in → pick a site → overview (KPIs, risk histogram, intervention outcomes, treated vs holdout, live
metrics) → sessions list → session detail (risk over time, events, every decision with its options and probability,
live features) → learning (purchases after each action vs the holdout) → settings (actions, selection mode, demo mode,
offers, links, webhooks, product feed, script tag, new sites) → model page (serve, test as challenger or roll back a
site model; base model metrics) → logout.

**Adding another store**
Admin → Settings → *Add a site* (name and origin) → copy the script tag into the store's pages → send product and cart
events with `mira.track(...)` → upload the product feed for product-based actions → switch on actions, set the links and
offers → optionally set a webhook URL and secret for the store's backend → after enough sessions, fine-tune and upload a
model for the store.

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
evidence, budget and cooldown checks → risk band (low / medium / high; exit intent with a cart → high) → the actions
that fit right now and are switched on → skip dismissed or already-used types → choose (rules, random or learning
from the rules; the last two may choose to show nothing) → for a coupon, issue a code → decision stored with its options
and probability (holdout sessions do not see it) → popup, or the store's own UI for actions it shows itself → outcome
events → learning statistics → dashboard.

**Learning workflow**
every shown decision (and every decision to show nothing) and whether the session ended in a purchase → after
`LEARNING_DELAY_SECONDS`, each other action is compared with the rules' choice per site and situation (stage and
behaviour), on every decision where both could have been shown, weighted by 1/propensity, with each purchase counted
against the purchase rate expected for shoppers in the same risk band and with the same trigger → the rules' choice
stays until another action is clearly better (95 %, adjusted for the number of actions compared), with 5 % of
decisions trying another action → the Learning page shows each comparison and the holdout.

**Model workflow for one store**
the store's sessions (or a GA4 / Segment export) → features → continued training of the REES46 base model → Platt
calibration and risk bands on the store's validation sessions → ONNX export and check → upload → serve, or test as a
challenger on a share of new sessions → compare sessions by model on the Model page → keep or roll back.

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
| `GET /api/v1/store/settings` | none | currency, free-shipping threshold, shipping fee, returns, EMI minimum, payment methods |
| `GET /api/v1/store/delivery-estimate` | none | minutes left before the dispatch cut-off and the delivery window |
| `POST /api/v1/store/assistant` | IP rate limit (30/min) | `{message, cart_value}` → `{reply, suggestions}` from the help assistant |
| `GET /api/v1/saved-carts/:token` | none | a saved cart with today's prices and stock |
| `POST /api/v1/sessions` | IP rate limit | `{anonymous_user_id, site_key}` → `{session_id, token, expires_at}`; without a key the session belongs to the demo store; a browser origin must be allowed for the site |
| `POST /api/v1/events` | session JWT | batch of 1–50 events → `{accepted, duplicates, intervention}` |
| `POST /api/v1/orders` | session JWT | `{items, payment_method, coupon_code}` → the order with server-side totals; reduces stock and uses the coupon |
| `POST /api/v1/coupons/check` | session JWT | `{code, subtotal}` → `{coupon, discount}` |
| `POST /api/v1/saved-carts` | session JWT | `{items, email, consent}` → `{token, items, cart_value, expires_at}`; with consent the site's backend gets `cart.saved` |
| `POST /api/v1/admin/login` | IP rate limit (5/min) | `{username, password}` → `{token, expires_at, username}` |
| `GET /api/v1/admin/me` | admin JWT | who is logged in |
| `GET /api/v1/admin/overview?range=1h\|24h\|7d\|30d` | admin JWT | dashboard numbers and charts |
| `GET /api/v1/admin/sessions?status=&search=&page=&limit=` | admin JWT | session list |
| `GET /api/v1/admin/sessions/:id` | admin JWT | events, predictions and interventions of one session |
| `GET /api/v1/admin/sessions/:id/live` | admin JWT | current Valkey state and features |
| `GET /api/v1/admin/metrics` | admin JWT | latency percentiles, counters and rates |
| `GET /api/v1/admin/model?site=` | admin JWT | base and site model versions, which one serves the site, sessions by model, policy settings |
| `POST /api/v1/admin/models` | admin JWT | `{site_id, metadata, onnx}` (base64) → stores a site model after loading and testing it |
| `PUT /api/v1/admin/sites/:id/models` | admin JWT | `{active, challenger, challenger_percent}` → serve, test or roll back models |
| `GET /api/v1/admin/actions` | admin JWT | the 14 actions in rule order with their minimum risk band |
| `GET` / `POST /api/v1/admin/sites`, `PUT /api/v1/admin/sites/:id` | admin JWT | list, create and update sites (name, origins, settings, webhook URL) |
| `POST /api/v1/admin/sites/:id/webhook-secret` | admin JWT | create a new webhook secret (shown once) |
| `POST /api/v1/admin/sites/:id/webhook-test`, `GET …/webhooks` | admin JWT | queue a test event; list the last 50 deliveries |
| `PUT /api/v1/admin/sites/:id/products` | admin JWT | upload a product feed (1–500 products) |
| `GET /api/v1/admin/sites/:id/learning`, `POST …/learning/restart` | admin JWT | outcomes per situation and action; start learning again from now |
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
    "intervention_id": "int_c61e1521878fcb366fd4b458",
    "type": "COUPON", "priority": "high", "channel": "popup",
    "title": "5% off this order",
    "message": "Use code SAVE5-6JVASK at checkout to save up to ₹300. It works once and expires in 30 minutes.",
    "cta_label": "Apply at checkout", "cta_url": "/checkout?coupon=SAVE5-6JVASK", "cta_action": "link",
    "products": [],
    "coupon": { "code": "SAVE5-6JVASK", "percent": 5, "max_discount": 300, "min_cart": 1499, "expires_at": "2026-12-06T01:53:11+05:30" }
  }
}
```
`channel` is `host` when the store shows the action itself; `cta_action` is `link`, `open_chat` or `save_cart`.

**Webhooks.** MIRA sends `POST` requests with a JSON envelope `{delivery_id, event, site_id, created_at, data}` and the
headers `X-Mira-Event` and `X-Mira-Signature: t=<unix time>,v1=<hex HMAC-SHA256(secret, "<t>." + body)>`. Events:
`intervention.decided` (a shown decision), `cart.saved` (a consented email and the restore path), `session.abandoned`
(a session with a cart closed as abandoned; the saved cart and email only if the shopper consented) and `test`. Answer
with a 2xx status; other answers are retried.
Errors always look like `{"error": "message"}` (400 invalid input, 401 no/invalid token, 403 wrong role, 404 not found,
409 `session_closed`, 413 body too large, 429 rate limited with `Retry-After`, 500 unexpected).

Event types: `SESSION_START`, `PAGE_VIEW`, `PRODUCT_VIEW`, `SEARCH`, `PRODUCT_CLICK`, `ADD_TO_CART`, `REMOVE_FROM_CART`,
`CART_UPDATE`, `CHECKOUT_START`, `CHECKOUT_EXIT`, `PURCHASE` (payment `cod`, `upi`, `card` or `emi`), `IDLE`,
`SESSION_END`, `EXIT_INTENT` (metadata `signal`: `pointer` or `tab_hidden`), `INTERVENTION_SHOWN`,
`INTERVENTION_CLICKED`, `INTERVENTION_DISMISSED`.

---

## 14. Database and data model

| Table | What it stores |
|---|---|
| `sites` | one row per store: key, allowed origins, settings (JSON), webhook URL and secret |
| `products` | each site's catalogue (the demo store's 40 products, and uploaded feeds); stock goes down with orders and is topped up to the seed level on start |
| `sessions` | one row per shopping session: site, start, last seen, end, status (`active` / `converted` / `abandoned`), total events, cart value, holdout flag, assigned model |
| `events` | every event: client time (`event_time`) and server time (`received_at`), page, product, JSON metadata |
| `predictions` | every risk score with trigger event, model version, fallback flag and latency |
| `interventions` | every decision (type, priority, reason, risk, holdout, trigger event, eligible actions, propensity, selection mode, segment, channel) and its outcome (shown, clicked, dismissed) |
| `model_versions` | the base model and site models with metrics, feature names, and for site models the ONNX file and metadata (calibration, thresholds) |
| `coupons` | issued coupons: code, site, session, shopper, discount, minimum cart, expiry, redemption |
| `orders` | placed orders with line items, totals, discount, payment method and coupon |
| `saved_carts` | saved carts with a random token, items and (only with consent) an email; deleted after 7 days |
| `webhook_deliveries` | the webhook outbox: event, payload, status, attempts, last answer |

**Session state in Valkey** (`session:{id}`, JSON, 30 min TTL): counters for page views, product views, clicks, searches,
idle events and cart changes, the unique viewed products, cart items and value, checkout start, timestamps of the last
activity / product view / cart change, the latest risk and model version, the holdout flag and the intervention history.

**The 25 features** (the same formulas in Go and Python, based on event time so they are reproducible; the base model
in the API image was trained before `exit_intents` was added and uses the other 24 — a model only reads the features
listed in its metadata):
`session_duration_sec`, `event_count`, `events_per_minute`, `page_views`, `products_viewed`, `unique_products`,
`product_repetition`, `click_count`, `search_count`, `searches_per_minute`, `cart_items`, `cart_value`,
`cart_additions`, `cart_removals`, `cart_changes`, `cart_instability`, `checkout_started`, `checkout_duration_sec`,
`checkout_exits`, `idle_count`, `exit_intents`, `time_since_last_activity_sec`, `time_since_product_view_sec`,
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

**Real shopper data and a model per store**
- **Source:** the public REES46 multi-category store events (October 2019). `realdata.rees46` streams the start of the
  file (no copy is kept), keeps every session with a cart and 10 % of the browsing sessions with at least three views,
  and stops at 40,000 sessions.
- **Conversion to MIRA events:** a view becomes `PAGE_VIEW` + `PRODUCT_VIEW`, a cart event `ADD_TO_CART` (with the
  running cart total in rupees), a removal `REMOVE_FROM_CART` and the first purchase ends the session as converted. A
  gap of more than 30 s adds one `IDLE`, exactly as the SDK would. The same converter handles GA4 and Segment exports.
- **Base model:** XGBoost with early stopping on the REES46 sessions (same features, same session split).
- **Fine-tuning for one store:** `sites.finetune` builds the store's dataset (from MIRA's database or an export),
  continues training the base model on it (XGBoost training continuation, early stopping on the store's validation
  sessions) and also trains a model only on the store's data. The better one on validation PR-AUC is deployed. Platt
  scaling is fitted on the validation sessions and kept only if it lowers the validation Brier score. The risk bands
  come from the same threshold study as above, on the store's own validation sessions.
- **Data scarcity:** the same comparison is repeated with 2, 5, 10, 25, 50 and 100 % of the store's training sessions
  (three random draws for the small shares), to show how much store data is needed and when pretraining helps.
- **Serving:** the ONNX file and its metadata (features, calibration, risk bands) are uploaded to the API, stored in
  PostgreSQL and loaded at start-up. New sessions of the store are scored by the store's model, a challenger can take a
  share of new sessions, and the Model page compares sessions by model.

**Learning which action works**
- Every decision stores the eligible actions, the chosen one, the probability of choosing it (the propensity), the
  selection mode and the situation: the session stage (browsing, cart, checkout) and the shopper's behaviour:
  **comparing** (6 or more product views or 2 searches), **hesitating** (a pause, a removed item or a checkout they
  left) or **direct** (neither). The risk band only decides which actions are allowed.
- The random test and the learning mode can also choose **NONE** (show nothing) next to the real actions. The
  decision is logged like any other, nothing reaches the page, and no webhook is sent; fixed rules never choose it.
- The learning mode (`selection: bandit`) starts from the rules. For each site, situation and rules' choice r (the
  first eligible action), it compares every other eligible action a with r, using every decision in that situation
  where both were eligible, whichever action the rules put first there, made by the random test or the learning mode.
  Each decision counts 1/propensity within its group (the selection mode, and whether the action was the mode's main
  choice or a try); per group, (Σw)²/Σw² is the number of decisions it is worth, and the groups are pooled by that
  number, so a few rare tries do not drown out a whole random test or hundreds of main choices.
- Each purchase counts against what was expected for that shopper: the purchase rate of all decisions with the same
  risk band (tenths of the risk score) and the same trigger event, pulled towards the site's rate as if it had 20 more
  decisions. That removes part of the noise of shoppers who would have bought anyway and corrects for different
  shoppers behind different rules' choices. Both sides start at their combined result, worth 10 decisions each, and
  each side's spread is estimated from its own results; for plain purchases this is exactly a Beta estimate.
- It switches to a only when P(a sells more than r) ≥ 1 − 0.05 / (number of alternatives): 95 % for one alternative,
  99 % for five. Among the actions that pass, it takes the one with the largest estimated gain; otherwise it shows r.
  In 5 % of decisions it tries an eligible action at random, so the logged propensity is exactly 0.95 + 0.05/k for its
  choice and 0.05/k for the others. It counts only shown decisions (and decisions to show nothing) in finished sessions
  older than `LEARNING_DELAY_SECONDS`, refreshed every 30 seconds and when learning restarts. Until 6 Dec 2026 the
  learning mode was Thompson sampling with estimates pooled across situations, and until 7 Dec it compared only
  decisions where the rules put the same action first, with plain purchases (`results.md` §9).
- The random test logs propensity 1/k for k eligible actions. From those logs, `evaluation.policy_report` estimates the
  value of other policies offline (inverse propensity scoring, its self-normalised version, the direct method and the
  doubly robust estimate, with the reward model and learned policies fitted on the other half of the data).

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
- **After the retention platform (6 Dec 2026, Docker Compose on Apple Silicon):** k6 p95 5.20 ms with 0 % failed
  (8,264 requests); inference p95 0.56 ms with the demo store's own model; the API container used about 137 MiB.
  After "show nothing", the behaviour situations and the pooled bandit estimates: k6 p95 5.01 ms with 0 % failed
  (8,255 requests), API about 133 MiB; a Thompson-sampling decision takes 52 µs (51.7 µs before). With learning from
  the rules: k6 p95 5.62 ms with 0 % failed (8,255 requests), API about 136 MiB; a learning decision takes 590 ns.
  With the fourth round's learning: k6 p95 6.31 ms with 0 % failed (8,255 requests), API about 116 MiB; a learning
  decision takes 618 ns.

**Which action works (6 and 7 Dec 2026, simulated shoppers; details in `ml/evaluation/reports/results.md` §9):**

| Selection mode (the same 10,000 shoppers in every run) | Purchases added per 100 treated sessions (exact) | Value per 100 decisions, first → last third |
|---|---|---|
| Random test | +2.06 (95 % CI 1.76 to 2.36) | 1.83 → 1.91 |
| Thompson sampling, started from the random test | +2.68 (2.33 to 3.02) | 2.10 → 2.56 |
| Thompson sampling from zero | +2.43 (2.11 to 2.76) | 1.94 → 2.28 |
| Learning from the rules (third round), after a random test of 10,864 decisions | +3.23 (2.86 to 3.60) | 2.81 → 3.02 |
| Learning from the rules (third round), from zero | +3.38 (3.00 to 3.75) | 2.84 → 3.06 |
| Fixed rules | +3.35 (2.97 to 3.73) | 2.88 → 3.11 |
| Learning from the rules (fourth round), after random tests of 54,207 decisions | **+3.70** (3.31 to 4.09) | 3.13 → 3.39 |
| Learning from the rules (third round's rule), after the same random tests and the run above | +3.79 (3.39 to 4.19) | 3.13 → 3.42 |
| Learning from the rules (fourth round), from zero | +3.22 (2.84 to 3.59) | 2.77 → 3.01 |

- The simulator knows each shopper's planned outcome, so these are exact counts of purchases added minus purchases lost.
  Because every run met the same shoppers, a difference of half a purchase per 100 sessions is clear: in the third
  round, learning from the rules beat Thompson sampling by 0.55 (warm) and 0.86 (cold) per 100 sessions (p < 0.001) and
  stayed within 0.1 of the rules, which were ahead by 0.09 and 0.05: the cost of its 5 % tries. A repeated random test
  on the same shoppers matched the first (+0.13, p = 0.36).
- After random tests of 54,207 decisions on other shoppers, learning beats the fixed rules on the same shoppers:
  +0.27 per 100 sessions with the fourth round's rule (95 % CI 0.10 to 0.44, p = 0.002) and +0.39 with the third
  round's rule, which also learned from the fourth round's run (p < 0.001). Online the two rules cannot be told apart
  (−0.10, p = 0.23). In the replay, with the same data for both, the fourth round's rule (every decision of the
  situation, purchases against expectations) needs about a third less random-test data (3.39 vs 3.24 per 100 decisions
  after 54,390 random decisions; 3.81 vs 3.72 after 217,560). Of its 10 switches online, 2 small ones were wrong
  (0.01 per 100 decisions); the right ones added 0.35.
- Without a large random test (none, or 10,864 decisions), learning never switched in 10,000 sessions: action effects
  are a few points on purchase rates of 20 to 40 %, so purchases alone teach slowly, and it stays up to 0.1 behind the
  rules (the cost of its 5 % tries). A random test costs about 1.1 purchases per 100 decisions while it runs (about 590
  for 54,207 decisions), which a gain of 0.3 per 100 decisions repays after about 200,000 decisions. The best action per
  situation would be worth about 4.5 per 100 decisions, the ideal choice for each persona 4.9.
- A less noisy signal from the model is limited: inside a situation the risk score explains about 5 % of the noise,
  while knowing who would buy anyway would explain 80 %. Sharing evidence across situations did not help, because the
  best action really differs between situations.
- Thompson sampling, the learning mode of the second round, learned during its runs but lost to the rules by 0.70
  (warm) and 0.91 (cold) per 100 sessions.
- The first round (3,000 sessions, different shoppers per run) could not tell the policies apart: random 21.2 %,
  bandit 23.3 % and rules 23.0 % purchases after a shown decision.

**Real data and the store's own model (6 Dec 2026; `results.md` §10):**
- REES46: 40,000 real sessions (2.4 M events); base model test ROC-AUC 0.692, PR-AUC 0.881.
- On the demo store the base model alone scores ROC-AUC 0.518 (the shops are very different). Trained on the store's
  19,380 sessions: ROC-AUC 0.709, PR-AUC 0.791, calibration error 0.008; this model now serves the demo store.
- Fine-tuning the real-data model beats store-only training while the store has fewer than about 1,500 sessions
  (PR-AUC 0.741 vs 0.732 with 271 sessions); with more store data they are equal.
- The simulator now takes its pauses from REES46 (median 31 s between product views). On the same 8,000 shoppers this
  brings idle periods per session from 1.0 to 4.0 (REES46: 3.4) and the 90th-percentile session from 426 s to
  1,063 s (REES46: 1,055 s). The real-data model then does slightly better than chance on the store (ROC-AUC 0.521 →
  0.534), so timing was only a small part of the gap between the shops.

- **Live deployment, light sample (3 Dec 2026, 48 events):**
  - Events API p50 6.0 ms and inference p50 0.20 ms on Render's free instance.
  - A browser round trip from our laptop took about 110–240 ms.

---

## 17. Testing

| Suite | How to run | What it covers |
|---|---|---|
| Go unit tests | `make test` (or `go test ./...` in `apps/api` with CGO) | validation, session state, tokens, rate limit, duplicate check, gzip, features, Go/Python parity, fallback, predictor, calibration, site models loaded from bytes, policy (every action's rule, exit intent, gates, rules / random / rules-first learning and their propensities, "show nothing", the evidence needed to switch, weighted comparisons, purchases against expectations), the shopper's behaviour, site settings validation, delivery dates, coupons, help assistant, catalogue facts, webhook signatures, abandoned-cart payload, metrics, production config |
| Integration tests | `cd tests/integration && go test -count=1 -v ./...` with the stack running | storage in Valkey and PostgreSQL, duplicates, gzip, invalid requests (400/401/403/413), rate limit (429), purchase → 409, predictions, no intervention for a closing page, intervention outcomes, admin auth on every admin route, site key and origin checks, exit intent and the decision log, a random test that shows nothing, the learning mode starting from the rules with exact propensities, orders with server prices, stock and coupons, saved carts, the assistant, a partner site with a product feed and a signed webhook received by the test, and a site model uploaded, assigned and used for new sessions |
| Failure tests | same with `MIRA_FAILURE_TESTS=1` | Valkey stopped → API still answers and data is stored; NATS stopped → events arrive after restart |
| End-to-end | `cd tests/e2e && npm ci && npx playwright install chromium && npx playwright test` | shopping and checkout, a new visit recorded right away, offline → events delivered later, intervention click and dismiss, exit intent → coupon → discounted order, saved cart opened on another device, MIRA opening the store's help chat, free-shipping add-on from the popup, `mira.js` on another site's page, admin login and pages |
| Python | `cd ml && python -m unittest discover -s tests -t .` | the shared event converter, REES46 rows, GA4 and Segment importers, the off-policy estimators on logs with a known answer, the exact policy effect, paired comparisons, the value per decision and how often a policy follows the rules, the replay of rules-first learning (the same switching rule as the API, purchases against expectations, pooling within and across situations), and the simulator (the same shoppers for every seed, real pauses) |
| Load | `make load` (or `k6 run tests/load/events_load.js`) | throughput, p95 latency and error rate |
| Benchmarks | `make bench` | feature extraction, policy decision, prediction |

**Latest run (7 Dec 2026, Docker Compose):** Go unit tests in all 14 packages that have tests, integration 20/20 plus both failure
tests, Playwright 11/11, Python 26/26, k6 thresholds met.

**Test mode:** some tests need an intervention quickly. Start the API with `RISK_LOW_THRESHOLD=0.05`,
`MIN_EVENTS_FOR_INTERVENTION=3`, `HOLDOUT_PERCENT=0` and keep `RATE_LIMIT_EVENTS_PER_MINUTE=120` for the flood test; for
the load test raise both rate limits. Put `ADMIN_USERNAME`/`ADMIN_PASSWORD` in the environment for the admin tests.
The retention and `mira.js` end-to-end tests switch the demo site (or a test site) to demo mode with one action on, and
put the demo site's settings back afterwards. When the API runs in Docker, set `MIRA_WEBHOOK_HOST=host.docker.internal`
so the API can reach the integration test's webhook receiver. Orders in the tests lower the stock; the API tops it up
to the seed level when it starts.
Admin logins are limited to five per minute per IP address, so wait a minute between the integration tests and the
end-to-end admin test; otherwise the admin test's login can get `429`.

---

## 18. Assumptions

- The base model in the API image is trained on **synthetic** data from the simulator with five shopper personas. The
  pretrained model uses **real** REES46 sessions; a site's own model is fine-tuned on that site's sessions.
- REES46 prices are in US dollars and are converted at ₹71 per dollar (October 2019). REES46 has no searches or
  checkout steps, so those features are zero for its sessions; idle periods are added from the time gaps, exactly as the
  SDK would send them.
- The store is a simulator: prices are in Indian rupees and there are no real payments. Checkout collects no personal
  data; an email is only stored when a shopper saves a cart and ticks the consent box, and it is deleted after 7 days.
- The shopper's cart is kept in the browser (`localStorage`); the behavioral data is what matters and that goes to the database.
- In the simulator, each persona has its own click and conversion probability for each action (for example a coupon
  rescues 40 % of the cart abandoners who click it, help chat 35 % of the checkout hesitators), and a modal can drive 5 %
  of focused buyers away. These numbers are made up so that the measurement and the learning loop can be demonstrated.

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
- The base model is only as good as the synthetic data (ROC-AUC ≈ 0.67). Inside one persona it can hardly separate
  buyers from abandoners.
- The REES46 model transfers poorly to the simulated store as it is (the stores behave differently, see §16); its value
  is as a starting point that a store's own data then fine-tunes.
- The treated-vs-holdout comparison, the uplift per action and the learning mode only measure the effects that the
  simulator was programmed to have. They show that the measurement and the learning work; they are not causal proof for
  real shoppers.
- The learning mode compares actions per situation (stage and behaviour), not per shopper, and only from purchases in
  the same session; a saved cart that leads to a purchase days later is not counted. Purchases are a noisy signal, so
  it needs far more than 10,000 sessions to prove that another action beats the rules (`results.md` §9).
- Coupons, saved carts, delivery dates and the help chat need the store's own backend. For the demo store this is the
  same API; another store gets the decision (popup, browser event or webhook) and must implement the action itself.
- Product-based actions for another store need its product feed; stock and prices are only as fresh as the last upload.
- Shopify's abandoned-checkout API only has checkouts with contact details, not a click stream, so there is no Shopify
  importer; GA4, Segment and MIRA's own events are supported.
- The API runs as a single instance; the sweeper and metrics assume that.
- Running the Go API outside Docker needs CGO and the ONNX Runtime library.

## 20. Future work

Done in December: per-action uplift against the holdout, a learning policy that starts from the rules, real-data
pretraining and per-store fine-tuning. Still open:
- Individual uplift models (T- or X-learners on the features at decision time) and contextual bandits on more than the
  stage and behaviour
- Cheaper evidence for the learning mode: tries aimed at the actions that could still beat the rules, and a model of
  who will buy anyway that knows more than the risk score (it explains about 5 % of the noise); with purchases alone it
  still needs a random test of about 40,000 to 50,000 decisions to beat the rules
- Rewards that include later purchases from saved carts and recovery emails
- Automatic retraining and promotion of a challenger when it wins, and federated training across stores without
  sharing raw data
- An LLM-based help chat as an option next to the rule-based one
- Edge inference in the browser, richer sequence models, NATS JetStream and distributed session state

## 21. Free third-party services

| Service | Used for | Link |
|---|---|---|
| Vercel (Hobby) | hosting the Next.js web app | https://vercel.com |
| Render (Free web service) | hosting the Go API as a Docker container | https://render.com |
| Neon (Free) | managed PostgreSQL | https://neon.tech |
| Upstash (Free), or Aiven for Valkey (Free) | managed Redis-protocol store for the session state | https://upstash.com · https://aiven.io |
| Synadia Cloud (Free) | managed NATS | https://www.synadia.com/cloud |
| GitHub | source code; Render builds the API image from the public repository | https://github.com |
