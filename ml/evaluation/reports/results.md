# Evaluation results (3 Dec 2026)

All numbers here come from simulated shoppers (the traffic simulator with five personas). They show that the
pipeline and the measurements work. They are not results from real customers.

The raw numbers are in the JSON files next to this file:
- `metrics.json`: training and model comparison
- `study.json`: calibration, thresholds and personas
- `simulated_sessions.json`, `holdout_experiment.json` and `fallback_experiment.json`: simulator runs

## 1. Dataset

- 3,000 simulated sessions (seed 2026) and 60,652 rows, one row per model event.
- 61.1 % of the rows belong to sessions that were abandoned.
- The split is by session (70 / 15 / 15):

| Split | Sessions | Rows |
|---|---|---|
| Train | 2,100 | 42,107 |
| Validation | 450 | 9,315 |
| Test | 450 | 9,230 |

## 2. Model comparison

Test split, decision threshold 0.5. The model with the best validation PR-AUC is selected:
Random Forest 0.743, XGBoost 0.742, Logistic Regression 0.714.

| Model | ROC-AUC | PR-AUC | Precision | Recall | F1 |
|---|---|---|---|---|---|
| Logistic Regression | 0.625 | 0.692 | 0.630 | 0.920 | 0.748 |
| **Random Forest (selected)** | **0.670** | **0.725** | 0.640 | 0.915 | 0.753 |
| XGBoost | 0.665 | 0.722 | 0.642 | 0.885 | 0.745 |

**No class weights.** Abandoned is the bigger class (61 %), so class balancing pushed every score about 0.1 below
the real abandonment rate. The models are now trained without it.

**Compared with the September model** (`data/previous_model.onnx`) on the same test rows:

| Model | ROC-AUC | PR-AUC | Brier score | Calibration error |
|---|---|---|---|---|
| September model | 0.661 | 0.712 | 0.227 | 0.083 |
| New model `random_forest-20261203-0744` | 0.670 | 0.725 | 0.217 | 0.035 |

- The September model scored 0.739 / 0.818 on its own, older test split. On the new test sessions it gets only
  0.661 / 0.712, so the new data is harder for both models.
- A duplicate check found only 2 identical sessions, so leakage does not explain the old score.

The most important features are `searches_per_minute`, `search_count`, `session_duration_sec` and
`events_per_minute`.

## 3. Calibration

- Test split: Brier score 0.217; always predicting the base rate gives 0.241.
- Expected calibration error: 0.035.
- The scores are close enough to the real abandonment rate, so no extra calibration step was added.

Plot: `calibration_random_forest.png`.

| Score range | Rows | Mean score | Real abandon rate |
|---|---|---|---|
| 0.0–0.1 | 231 | 0.071 | 0.069 |
| 0.1–0.2 | 228 | 0.139 | 0.158 |
| 0.2–0.3 | 51 | 0.230 | 0.176 |
| 0.3–0.4 | 53 | 0.367 | 0.604 |
| 0.4–0.5 | 776 | 0.455 | 0.483 |
| 0.5–0.6 | 2,073 | 0.556 | 0.494 |
| 0.6–0.7 | 2,233 | 0.644 | 0.612 |
| 0.7–0.8 | 3,032 | 0.750 | 0.732 |
| 0.8–0.9 | 505 | 0.828 | 0.778 |
| 0.9–1.0 | 48 | 0.933 | 0.917 |

## 4. Threshold study

- **Setup:**
  - The policy rules stay the same: at least 5 events, at most 2 interventions per session, 60 s cooldown.
  - 37 threshold sets were tried on the validation split.
- **Choice:** the set with the highest session-level Youden J (share of abandoning sessions reached minus share of
  converting sessions reached).
- **Result:** low 0.65, medium 0.70, high 0.80, now the defaults in the API.

Plot: `thresholds_random_forest.png`.

| Thresholds | Split | Abandoning sessions reached | Converting sessions reached | Youden J | Interventions per session |
|---|---|---|---|---|---|
| old 0.40 / 0.65 / 0.80 | validation | 96.5 % | 63.0 % | 0.335 | 1.41 |
| new 0.65 / 0.70 / 0.80 | validation | 92.3 % | 50.3 % | 0.420 | 1.18 |
| old 0.40 / 0.65 / 0.80 | test | 97.2 % | 66.9 % | 0.303 | 1.41 |
| new 0.65 / 0.70 / 0.80 | test | 92.5 % | 52.7 % | 0.399 | 1.15 |

On validation, the new thresholds reach 12.7 points fewer converting sessions and only 4.2 points fewer abandoning
sessions.

## 5. Results per persona

Test split, new model.

| Persona | Sessions | Abandon rate | ROC-AUC | PR-AUC | Mean score | Reached (old thresholds) | Reached (new) |
|---|---|---|---|---|---|---|---|
| cart_abandoner | 66 | 72.7 % | 0.541 | 0.700 | 0.717 | 100 % | 100 % |
| checkout_hesitator | 73 | 61.6 % | 0.500 | 0.648 | 0.694 | 100 % | 100 % |
| comparer | 87 | 50.6 % | 0.549 | 0.539 | 0.596 | 100 % | 73.6 % |
| focused_buyer | 84 | 15.5 % | 0.604 | 0.357 | 0.397 | 33.3 % | 17.9 % |
| window_shopper | 140 | 93.6 % | 0.516 | 0.922 | 0.695 | 94.3 % | 93.6 % |

Inside one persona the model can hardly tell buyers from abandoners (ROC-AUC 0.50–0.60). Most of its skill comes from
recognising the persona from the behaviour. This is a limit of the simulated data: within a persona the outcome is
mostly random.

## 6. Holdout experiment

- **Fixed before the run:**
  - The API ran with `HOLDOUT_PERCENT=50` and the new thresholds.
  - 5,000 simulated sessions (seed 4040), logged to `data/holdout_experiment.csv`.
  - Primary metric: conversion of sessions with at least one intervention decision, treated vs holdout.
  - Tests: two-sided two-proportion z-test and Fisher's exact test, α = 0.05, with 95 % confidence intervals.
- **Sample size:** the simulator's programmed effect should add about 4.5 points. About 1,400 sessions with a
  decision per group give roughly 80 % power.

| Group | Sessions with a decision | Converted | Conversion | 95 % CI |
|---|---|---|---|---|
| Treated | 1,643 | 390 | 23.7 % | 21.7–25.9 % |
| Holdout | 1,527 | 262 | 17.2 % | 15.4–19.1 % |

- **Primary result:**
  - Difference: +6.6 points (95 % CI 3.8 to 9.4).
  - z = 4.58, p = 4.7·10⁻⁶; Fisher's exact test p = 4.7·10⁻⁶.
- **All finished sessions (secondary):** 35.9 % of 2,574 vs 33.8 % of 2,426.
  - Difference +2.1 points (95 % CI −0.6 to 4.7), p = 0.12, so not significant.
  - About a third of the sessions never get a decision, which dilutes the effect.
- **Check against the simulator's own log:**
  - In the treated group, 111 sessions were turned into purchases by a click (6.8 points of 1,643); in the holdout
    group, 0.
  - The measured +6.6 points is close to this real effect.
- **Policy numbers:**
  - 0.90 interventions per session and a click rate of 34.8 %.
  - 78.1 % of the shoppers who planned to abandon were reached, and 33.1 % of the planned buyers.

The click effect is programmed into the simulator (README §18). So this experiment shows that the treated-vs-holdout
measurement works. It is not proof of a real business effect.

## 7. Model vs fallback rules (ablation)

This was the same setup (`HOLDOUT_PERCENT=50`, 5,000 sessions, seed 4040). The API was started with a missing model
file, so every score came from the fallback rules `rules-v1`.

| | Model | Fallback rules |
|---|---|---|
| Sessions with an intervention decision | 63.4 % | 18.5 % |
| Planned abandoners reached | 78.1 % | 20.0 % |
| Planned buyers reached | 33.1 % | 15.6 % |
| Interventions per session | 0.90 | 0.29 |
| Sessions turned into purchases (treated) | 111 | 26 |
| Lift for sessions with a decision | +6.6 points (p < 0.001) | +1.1 points (p = 0.73) |

With the 0.65 threshold, the rules only fire when several signals add up, for example idle time plus leaving the
checkout. So they reached 97.5 % of the checkout hesitators but none of the cart abandoners or window shoppers.

## 8. System measurements

Laptop with Windows 11 and WSL 2 (8 cores). The native stack ran in WSL, and the load test ran inside WSL next to the
API.

- **k6 load test** (50 virtual shoppers, 10 events per request):
  - 8,286 requests (39.3 per second, about 390 events/s), 0 % failed, all checks passed.
  - Request latency: p50 1.93 ms, p95 3.07 ms, max 46.1 ms.
- **API metrics after the load test** (p50 / p95 / p99):
  - Events API: 1.5 / 2.7 / 3.9 ms.
  - Inference: 0.16 / 0.31 / 0.50 ms.
  - Database write: 7.2 / 10.0 / 13.1 ms.
  - 82,360 events received, 0 fallback predictions, Valkey hit rate 100 %, NATS backlog 0, 0 database write errors.
- **The same load test in Docker Compose** (the whole stack in Docker Desktop, k6 as a container):
  - 8,282 requests, 0 % failed; request latency p50 2.10 ms, p95 3.26 ms, max 14.2 ms.
  - Events API 1.70 / 2.72 / 3.54 ms; inference 0.16 / 0.30 / 0.51 ms; database write 7.97 / 12.8 / 27.9 ms.
  - The API container used 0.16 of a CPU core and about 95 MiB of memory (88 MiB when idle).
  - The first Docker run used 2.7 cores with a p95 of 7.17 ms, because ONNX Runtime's default thread pool kept its
    idle threads spinning. The API now gives each session one intra-op thread.
- **Go benchmarks** (time per call): feature extraction 632 ns, policy decision 127 ns, ONNX prediction 27.2 µs.
- **Persistence worker:** writes about 250 messages per second. A burst of about 975 events/s queued about 15,000
  messages in NATS, and they were written within about 70 s.

## 9. How to reproduce

Run the API with `RATE_LIMIT_SESSIONS_PER_MINUTE` raised (see README §9). Then, in `ml/` with the virtual environment
active:

```bash
python -m simulator.simulate_traffic --sessions 3000 --seed 2026
python -m src.dataset
python -m src.parity
python -m training.train
python -m evaluation.study --compare-with data/previous_model.onnx
python -m export.export_onnx
```

`data/previous_model.onnx` is a copy of the old `models/mira_risk_model.onnx`, made before the export overwrote it.

**Holdout experiment:**
1. Restart the API with the new model and `HOLDOUT_PERCENT=50`.
2. Run:

```bash
python -m simulator.simulate_traffic --sessions 5000 --seed 4040 --log-file data/holdout_experiment.csv
python -m evaluation.simulation_report --log-file data/holdout_experiment.csv
```

**Fallback run:** start the API with `MODEL_PATH` pointing to a missing file, and use
`--log-file data/fallback_experiment.csv` in both commands.

Wait about 3 minutes after a simulator run before the report, so the abandoned sessions get closed.
