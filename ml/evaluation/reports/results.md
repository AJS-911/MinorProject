# Evaluation results (3 Dec 2026, extended 6 Dec 2026)

Sections 1–9 use simulated shoppers (the traffic simulator with five personas). They show that the pipeline and the
measurements work; they are not results from real customers. Section 10 adds real shopper data from the public
REES46 dataset.

The raw numbers are in the JSON files next to this file:
- `metrics.json`: training and model comparison
- `study.json`: calibration, thresholds and personas
- `simulated_sessions.json`, `holdout_experiment.json` and `fallback_experiment.json`: simulator runs
- `policy_experiment.json`: random, bandit, rules and focused runs, uplift and off-policy estimates
- `finetune_demo.json` and `real_vs_simulated.json`: real data and the demo store's own model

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

- **After the retention platform (6 Dec 2026, Docker Compose on Apple Silicon, OrbStack):**
  - k6: 8,264 requests (39.3 per second), 0 % failed; events request p50 2.30 ms, p95 5.20 ms, max 19.9 ms.
  - API metrics: events API p50 2.1 / p95 5.0 / p99 7.8 ms; inference p50 0.09 / p95 0.56 / p99 1.25 ms (the demo
    store's own XGBoost model); database write p95 5.6 ms; 0 fallback predictions, Valkey hit rate 100 %, NATS
    backlog 0. The API container used about 137 MiB (two models and the catalogue cache in memory).
  - Go benchmarks (native, Apple M5): feature extraction 297 ns, rules decision 380 ns, Thompson-sampling decision
    51.7 µs, ONNX prediction 5.7 µs. These are a different machine from the Windows numbers above.

## 9. Which action works: policy experiments (6 Dec 2026)

All numbers come from simulated shoppers. Each persona reacts differently to each action (`ml/simulator/personas.py`);
those reactions are made up, so this section shows that logging, learning and measurement work, not real effects.

- **Setup:** the API ran with `HOLDOUT_PERCENT=20`, `SESSION_END_GRACE_MINUTES=0`, `LEARNING_DELAY_SECONDS=90` and the
  normal risk bands. For each run, `evaluation.policy_experiment` switched the demo site to one selection mode, restarted
  its learning window and raised the coupon budget, so coupons stayed available in every run. 3,000 sessions per run
  (seeds 101, 202, 303), about 4 sessions per second.
- **A first attempt was discarded:** the random run used up the normal ₹5,000 daily coupon budget, so the later runs
  could not offer coupons at all and the runs were not comparable.

**Sessions with a decision, treated vs holdout**

| Selection | Purchases after a shown decision | Treated sessions | Holdout sessions | Difference (95 % CI) | p (z-test) |
|---|---|---|---|---|---|
| Random test | 21.2 % (2,854) | 22.8 % (1,868) | 22.2 % (491) | +0.6 points (−3.6 to 4.7) | 0.80 |
| Thompson sampling | 23.3 % (2,940) | 24.6 % (1,914) | 18.4 % (473) | +6.2 points (2.2 to 10.2) | 0.005 |
| Fixed rules | 23.0 % (2,892) | 24.3 % (1,879) | 19.7 % (481) | +4.5 points (0.5 to 8.6) | 0.04 |

- Choosing at random among all eligible actions does not help on average: many actions barely move these personas.
- The rule order (strongest action first) and the bandit both beat their holdout, and they are about equal per shown
  decision (23.0 % and 23.3 %). The three holdout groups differ by up to 3.8 points from sampling noise alone, so the
  differences between the three treated groups are not significant.

**Uplift per situation (random run, actions shown at least 40 times)**

| Situation | Action | Shown | Bought after | Holdout | Difference (95 % CI) |
|---|---|---|---|---|---|
| Browsing, medium risk | Cheaper alternative | 347 | 21.3 % | 16.4 % | +5.0 (−0.7 to 10.7) |
| Browsing, medium risk | Popular product | 346 | 19.1 % | 16.4 % | +2.7 (−2.9 to 8.3) |
| Browsing, medium risk | Compare help | 322 | 18.9 % | 16.4 % | +2.6 (−3.1 to 8.3) |
| Browsing, medium risk | Recommendation | 301 | 14.9 % | 16.4 % | −1.4 (−6.9 to 4.1) |
| Cart, medium risk | Payment and returns | 40 | 30.0 % | 11.4 % | +18.6 (2.8 to 34.4) |
| Cart, medium risk | Cart reminder | 42 | 26.2 % | 11.4 % | +14.8 (−0.2 to 29.8) |

- Most per-action differences are a few points with wide intervals. Telling apart two actions that differ by 3 points
  at a 20 % purchase rate needs about 2,900 shown decisions per action (80 % power, α = 0.05); 3,000 sessions give
  100–350 per action and situation.
- That is also why the bandit, with all 14 actions on, did not settle on one action per situation within 3,000 sessions
  (its share of the random run's best action fell from 30 % to 13 %; the random run's "best" is itself uncertain).

**Replaying other policies on the random run's logs (2,854 shown decisions, propensity 1/k)**

| Policy | IPS | Self-normalised IPS | Doubly robust | Measured online |
|---|---|---|---|---|
| Logged random policy | — | — | — | 21.2 % |
| Fixed rules | 24.5 % | 23.7 % | 24.0 % | 23.0 % (rules run) |
| Best action per situation, learned from the other half | 24.6 % | 24.2 % | 24.9 % | — |
| Best action per situation, learned by the bandit run | 22.6 % | 22.8 % | 22.4 % | — |

- The replay predicted the rules policy at 23.7–24.5 % per shown decision before it ran; the rules run then measured
  23.0 %, within about one point. So the random logs and their propensities are enough to judge a new policy before
  switching it on.
- The direct method alone over-estimates the learned greedy policy (30.9 %), because it trusts the same noisy
  averages that chose the action; the doubly robust estimate corrects this with the logged outcomes.

**Focused bandit run (6,000 sessions, seed 404, only coupon, save cart and cart reminder switched on).** These three
actions differ a lot for the simulated cart abandoners, so this run shows the bandit learning where the effect is large.

| High-risk cart situation | First third | Second third | Last third | Bought after (all 685 shown) |
|---|---|---|---|---|
| Save cart | 43 % | 15 % | 14 % | 16.3 % (166) |
| Coupon | 30 % | 46 % | 48 % | 26.8 % (284) |
| Cart reminder | 26 % | 39 % | 38 % | 40.0 % (235) |

- The bandit dropped "save cart", which led to the fewest purchases, within about 230 decisions.
- When all three actions were offered (185 decisions), it settled on the cart reminder (57 % → 85 % → 97 % of those
  choices). Coupons are only offered for carts of ₹1,499 or more, and a session's purchase counts for both of its
  decisions, so the raw rates above mix different carts; they are not a clean coupon-vs-reminder comparison.
- Sessions with a decision: 27.6 % bought when treated (1,881) vs 22.1 % in the holdout (512), +5.5 points
  (1.4 to 9.6), p = 0.012.


## 10. Real shopper data and a model per store (6 Dec 2026)

**REES46 import (`realdata.rees46`).** The start of the public REES46 multi-category store file for October 2019 was
streamed from data.rees46.com; no copy is kept. 2.4 million events gave 40,000 sessions: every session with a cart
(18,407) and 10 % of the browsing sessions with at least three views (21,593). They became 679,206 feature rows.

| | REES46 (real) | Demo store (simulated) |
|---|---|---|
| Sessions | 39,967 | 19,380 |
| Abandonment | 69.2 % | 64.1 % |
| Median session length | 197 s | 204 s |
| 90th percentile length | 1,055 s | 427 s |
| Products viewed per session | 6.4 | 4.5 |
| Idle periods per session | 3.4 | 1.0 |
| Searches per session | 0 (not recorded) | 0.9 |
| Sessions that reach checkout | 0 (not recorded) | 48.2 % |

The overall abandonment and the median session length are close, but real shoppers pause much more, browse longer and
the REES46 data has no searches or checkout steps.

**Base model (`training.pretrain`).** XGBoost with early stopping stopped at 137 trees. Test split (5,996 sessions):
ROC-AUC 0.692, PR-AUC 0.881 (80 % of the rows are abandoned), Brier score 0.144 (base rate 0.162), calibration error
0.004. The most important features are the time since the last cart change, page views, cart value and cart items.

**Fine-tuning for the demo store (`sites.finetune --site demo`).** The store's own data are its 19,380 finished
simulated sessions (399,734 rows), split by session 70 / 15 / 15.

| Model (test split) | ROC-AUC | PR-AUC | Brier | Calibration error |
|---|---|---|---|---|
| REES46 base model as it is | 0.518 | 0.626 | 0.269 | 0.178 |
| Trained only on the store's sessions | **0.709** | **0.791** | 0.200 | 0.008 |
| Base model fine-tuned on the store's sessions | 0.707 | 0.789 | 0.201 | 0.010 |

- The real-data model alone does not transfer to the simulated store: the two stores behave too differently (table
  above).
- With all of the store's data, training from scratch is as good as fine-tuning, so the pipeline chose it on
  validation PR-AUC (0.796 vs 0.795). Platt scaling did not lower the validation Brier score, so no calibration was
  added. The threshold study picked 0.75 / 0.85 / 0.85.
- The model `demo-xgb-site-20261206-0733` was uploaded to the API and now serves the demo store.

**How much store data is needed (test PR-AUC, mean of three draws below 100 %).**

| Share of the store's training sessions | Sessions | Store data only | REES46 base, fine-tuned |
|---|---|---|---|
| 2 % | 271 | 0.732 | **0.741** |
| 5 % | 678 | 0.763 | **0.771** |
| 10 % | 1,356 | 0.776 | **0.779** |
| 25 % | 3,391 | 0.785 | 0.785 |
| 50 % | 6,783 | 0.789 | 0.787 |
| 100 % | 13,566 | 0.791 | 0.789 |

- Pretraining on real shoppers helps a new store while it has fewer than about 1,500 sessions of its own (+0.008 PR-AUC
  at 271 sessions); after that the store's own data are enough. The gain is small here because REES46 is a very
  different shop; a base model from a similar store would help more.
- Plot: `finetune_demo_scarcity.png`. Raw numbers: `finetune_demo.json`, `real_vs_simulated.json` and
  `../../models/base/rees46_report.json`.

## 11. How to reproduce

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

**Policy experiments (section 9):** start the API with `HOLDOUT_PERCENT=20`, `SESSION_END_GRACE_MINUTES=0`,
`LEARNING_DELAY_SECONDS=90` and both rate limits raised, put the admin login in `ml/.env`, then:

```bash
python -m evaluation.policy_experiment --selection random --seed 101 --log-file data/policy_random.csv
python -m evaluation.policy_experiment --selection bandit --seed 202 --log-file data/policy_bandit.csv
python -m evaluation.policy_experiment --selection rules  --seed 303 --log-file data/policy_rules.csv
python -m evaluation.policy_experiment --selection bandit --seed 404 --sessions 6000 --actions COUPON,SAVE_CART,REMINDER --log-file data/policy_focus.csv
python -m evaluation.policy_report --random-log data/policy_random.csv --bandit-log data/policy_bandit.csv \
  --rules-log data/policy_rules.csv --focus-log data/policy_focus.csv
```

Each run leaves the demo site in its own mode: switch it back to fixed rules, all actions on and the ₹5,000 coupon
budget in Admin → Settings afterwards.

**Real data and the store's model (section 10):**

```bash
python -m realdata.rees46
python -m training.pretrain
python -m sites.finetune --site demo --register --activate
python -m realdata.compare
```

Wait about 3 minutes after a simulator run before the report, so the abandoned sessions get closed.
