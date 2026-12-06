# Evaluation results (3 Dec 2026, extended 6 Dec 2026)

Sections 1–9 use simulated shoppers (the traffic simulator with five personas). They show that the pipeline and the
measurements work; they are not results from real customers. Section 10 adds real shopper data from the public
REES46 dataset.

The raw numbers are in the JSON files next to this file:
- `metrics.json`: training and model comparison
- `study.json`: calibration, thresholds and personas
- `simulated_sessions.json`, `holdout_experiment.json` and `fallback_experiment.json`: simulator runs
- `policy_experiment.json`: the seven policy runs of section 9's second and third rounds (two random tests, Thompson
  sampling warm and cold, fixed rules, rules-first learning warm and cold), uplift and off-policy estimates
- `policy_experiment_round4.json`: the fourth round's three runs next to the fixed rules and the third round's runs
- `policy_replay.json`: rules-first learning replayed after random tests of several sizes, six ways to count the
  evidence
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
    51.7 µs, ONNX prediction 5.7 µs. These are a different machine from the Windows numbers above. After "show
    nothing", the behaviour situations and the pooled estimates (later the same day): 293 ns, 377 ns, 52.0 µs and
    5.7 µs; k6 p95 5.01 ms with 0 % failed (8,255 requests). With the rules-first learning mode (evening): 294 ns,
    378 ns, a learning decision 590 ns (it no longer samples) and 5.7 µs; k6 p95 5.62 ms with 0 % failed (8,255
    requests), API about 136 MiB.

## 9. Which action works: policy experiments (6 and 7 Dec 2026)

All numbers come from simulated shoppers. Each persona reacts differently to each action (`ml/simulator/personas.py`);
those reactions are made up, so this section shows that logging, learning and measurement work, not real effects.

**Fourth round: more of the evidence, counted against expectations (night of 6 to 7 Dec 2026).** The third round's
learning mode was safe but never switched in 10,000 sessions, and the replay said it needs a random test of about
50,000 decisions to beat the rules. Two ways to learn faster were tried, first in the replay and then online:

- **A less noisy signal.** Inside a situation, purchases vary mostly because some shoppers would have bought anyway.
  Subtracting each shopper's planned outcome (which only the simulator knows) would remove about 80 % of the variance
  (0.158 → 0.029 in the random run). At the moment of the decision the model barely knows it: inside a situation its
  risk score correlates with the planned outcome by at most 0.28 either way, except −0.57 for direct shoppers with a
  cart. Counting each purchase against the purchase rate of its risk band and trigger removes about 5 % of the
  variance (rates fitted on the rules run, measured on both random runs).
- **Sharing evidence across situations.** The true difference between two actions often changes sign between
  situations, because each situation holds a different mix of shoppers: a coupon beats showing nothing by 22.8 points
  for hesitating shoppers with a cart but loses by 4.0 points for direct ones (who buy anyway and are sometimes
  annoyed); a cheaper alternative beats a coupon by 9.7 points for comparing shoppers with a cart and loses by 21.3 for
  hesitating ones. Sharing across situations as far as they agree (a random-effects estimate per pair of actions, as in
  a meta-analysis) therefore helps little. Pooling inside a situation helps: compare a with r on every decision of the
  situation where both could be shown, not only on decisions where the rules put r first.
- **What the API does now.** Every decision of the situation where both actions could be shown counts; each purchase
  counts against the expected rate of its risk band (tenths of the score) and trigger, pulled towards the site's rate
  as if it had 20 more decisions; each side's spread comes from its own results. For plain purchases this is exactly
  the third round's Beta estimate (the pinned chance in both test suites is unchanged). Among the actions that pass
  the bar, the one with the largest estimated gain wins (before: the highest purchase rate). The adjustment also
  corrects for the different shoppers behind the rules' different first choices: without it, pooling inside the
  situation loses 0.04 per 100 decisions after the logged random run.

`evaluation.policy_replay` now compares six ways to count the evidence (value per 100 decisions, 6 seeds; the rules
reach 3.02 and the best action per situation about 4.5):

| Random test before learning | Rules' choice only, purchases (third round) | Whole situation, purchases | Rules' choice only, against expectations | **Whole situation, against expectations (API)** | Also shared across situations | Whole situation, knowing who would have bought anyway |
|---|---|---|---|---|---|---|
| none | 2.96 | 2.96 | 2.96 | **2.96** | 2.96 | 2.96 |
| the logged random run (10,864 decisions) | 2.96 | 2.92 | 2.96 | **2.95** | 2.96 | 3.02 |
| 21,756 decisions | 3.00 | 3.05 | 3.01 | **3.09** | 3.08 | 3.30 |
| 54,390 decisions | 3.24 | 3.32 | 3.28 | **3.39** | 3.26 | 3.78 |
| 108,780 decisions | 3.42 | 3.52 | 3.42 | **3.56** | 3.50 | 4.00 |
| 217,560 decisions | 3.72 | 3.85 | 3.70 | **3.81** | 3.74 | 4.23 |

- The new rule needs about a third less random-test data for the same value: it reaches the third round's 3.24 after
  about 38,000 random decisions instead of 54,390, and 3.42 after about 64,000 instead of 108,780 (interpolated). It
  does not help before there is a random test: after the logged random run alone it stays at the rules' level minus
  the tries (2.95).
- Even a perfect signal would lift learning after the logged random run only to 3.02: at this scale the number of
  decisions per situation limits learning as much as the noise does.
- Sharing across situations is worse than pooling inside them once there is data (3.26 vs 3.39 after 54,390
  decisions).
- The seeds differ by ± 0.04 to 0.16, about as much as the gain of the new rule (0.09 to 0.15 from 21,756 to 108,780
  decisions), so the gain was checked again with 12 seeds: 3.15 vs 3.05, 3.36 vs 3.23 and 3.61 vs 3.44 after 21,756,
  54,390 and 108,780 random decisions, and 2.96 for both after the logged random run.
- It makes a few more mistakes: once there is a random test its wrong switches cost 0.003 to 0.016 per 100 decisions
  (the third round's rule 0 to 0.002), while all its switches together add 0.12 to 0.86 (the third round's 0.04 to
  0.76). After the logged random run alone its switches cost 0.01.

**Online test.** Five random tests ran first on other shoppers (seeds 3001 to 3005, 10,000 sessions each, one learning
window, 54,207 decisions). Then, on the usual 10,000 shoppers (seed 2027) and with the API settings of the earlier
rounds: the new rule learning from those random tests ("warm"), the third round's rule (code of `e692415`) learning
from the same random tests and also from the new rule's warm run (its learning window was set back to the first random
test), and the new rule from zero ("cold"). The fixed rules and the third round's runs are the earlier runs on the same
shoppers.

| Policy (10,000 sessions, the same shoppers) | Purchases added per 100 treated sessions (95 % CI) | Added / lost | Value per 100 decisions: first → last third | Rules' choice shown | Preferred another action | Treated vs holdout sessions |
|---|---|---|---|---|---|---|
| Fixed rules (second round) | +3.35 (2.97 to 3.73) | 3.42 / 0.07 | 3.02: 2.88 → 3.11 | 100 % | — | +5.2 points, p = 0.002 |
| **New rule, after 54,207 random decisions** | **+3.70** (3.31 to 4.09) | 3.74 / 0.04 | **3.32**: 3.13 → 3.39 | 90 % | 5.6 % | +4.2 points, p = 0.01 |
| Third round's rule, after the same random decisions and the new rule's run | +3.79 (3.39 to 4.19) | 3.85 / 0.06 | 3.37: 3.13 → 3.42 | 89 % | 6.5 % | +4.6 points, p = 0.004 |
| New rule, from zero | +3.22 (2.84 to 3.59) | 3.28 / 0.07 | 2.96: 2.77 → 3.01 | 96 % | 0 % | +4.1 points, p = 0.01 |
| Third round's rule, after 10,864 random decisions (third round) | +3.23 (2.86 to 3.60) | 3.28 / 0.06 | 2.96: 2.81 → 3.02 | 96 % | 0 % | +6.2 points, p < 0.001 |
| Third round's rule, from zero (third round) | +3.38 (3.00 to 3.75) | 3.43 / 0.06 | 2.98: 2.84 → 3.06 | 96 % | 0 % | +4.0 points, p = 0.01 |

| Same shoppers, first minus second (per 100 sessions) | Difference (95 % bootstrap CI) | p |
|---|---|---|
| New rule after the random tests − fixed rules | **+0.27** (0.10 to 0.44) | 0.002 |
| Third round's rule after the same random tests − fixed rules | +0.39 (0.21 to 0.59) | < 0.001 |
| New rule − third round's rule, both after the random tests | −0.10 (−0.26 to 0.06) | 0.23 |
| Fixed rules − new rule from zero | +0.10 (0.04 to 0.18) | 0.01 |
| Third round's rule from zero − new rule from zero | +0.07 (−0.01 to 0.17) | 0.11 |
| New rule after the random tests − new rule from zero | +0.39 (0.21 to 0.58) | < 0.001 |

- **Learning beats the fixed rules once a large random test has run:** +0.27 purchases per 100 sessions for the new
  rule (p = 0.002) and +0.39 for the third round's rule (p < 0.001), on the same shoppers. It is the first time in four
  rounds, and it matches the replay, which predicted 3.39 per 100 decisions after 54,390 random decisions (online 3.32).
- **What it changed.** The new rule switched in 5.6 % of decisions. Its biggest switch, active from the first minute,
  showed the delivery date instead of shipping information to hesitating shoppers at checkout (398 decisions, true gain
  +6.9 points). It also showed trust instead of compare help at checkout (+6.3), a cheaper alternative instead of trust
  to comparing shoppers with a cart (+5.1), free-shipping progress and the cart reminder to hesitating shoppers with a
  cart (+13.4 and +2.5), and made three small switches. Two switches were wrong: the popular product instead of trust
  for direct shoppers with a cart (22 decisions, −6.5 points; across that situation trust is better by only 1.9, so
  pooling diluted the gap and noise did the rest) and a reminder instead of shipping information at checkout
  (3 decisions, −0.8). Together the switches added 0.34 per 100 decisions, the wrong ones cost 0.01 and the tries 0.05.
- **Online the two rules cannot be told apart** (−0.10, p = 0.23), and the comparison favours the third round's rule:
  it ran second, so it also learned from the new rule's run, and it showed trust at checkout from its first minute
  (213 decisions) because the new rule had already shown trust there 73 times. It switched in four situations, all
  right (+0.43 per 100 decisions). The replay, which gives both rules the same data, is the fair comparison.
- **From zero the new rule behaves like the third round's:** it never switched in 10,000 sessions, its tries cost 0.055
  per 100 decisions (0.043 for the third round's), and it trails the fixed rules by 0.10 per 100 sessions (p = 0.01).
- **The random tests are expensive.** They added +2.17 to +2.47 per 100 sessions (the fixed rules +3.35); per decision
  they were worth 1.93 against the rules' 3.02, so the 54,207 decisions cost about 590 purchases. At 0.3 per 100
  decisions the learning mode repays that after about 200,000 decisions: worth it for a large store, not a small one.
- **Conclusion.** Counting every decision of the situation, against expectations, makes better use of a random test
  (about a third less data in the replay) without hurting before one. A less noisy signal from the model is limited:
  the risk score explains about 5 % of the noise, while knowing who would buy anyway would explain 80 %. Sharing across
  situations does not help in this store, because the best action really differs between situations.

**Third round: learning that starts from the rules.** The second round (below) showed that the fixed rules beat
Thompson sampling. The learning mode now starts from the rules instead:

- In each situation (stage and behaviour), for the action the rules pick (r), it compares every other eligible action
  a with r, using only decisions where both were eligible and that were made by a random test or the learning mode.
  Each decision counts 1/propensity within its group (the selection mode, and whether the action was the mode's main
  choice or a try), and the groups are pooled by the number of decisions they are worth, (Σw)²/Σw², so a few rare tries
  do not drown out a whole random test or hundreds of main choices. Both sides start at their combined purchase rate,
  worth 10 decisions each.
- It shows a instead of r only when P(a sells more than r) ≥ 1 − 0.05 / (number of alternatives): 95 % with one
  alternative, 99 % with five. In 5 % of decisions it tries an eligible action at random, so every logged propensity
  is exact (0.95 + 0.05/k for its choice, 0.05/k for the others).
- **Setup:** as in the second round (seed 2027, 10,000 sessions per run, base Random Forest model, `HOLDOUT_PERCENT=10`,
  `LEARNING_DELAY_SECONDS=75`, simple pauses). Runs in this order: a new random test ("random, repeated"), rules-first
  learning started from that test's data ("warm"), and rules-first learning from zero ("cold").

| Policy (10,000 sessions, the same shoppers) | Purchases added per 100 treated sessions (95 % CI) | Added / lost | Value per 100 decisions: first → last third | Rules' choice shown | Showed nothing | Treated vs holdout sessions |
|---|---|---|---|---|---|---|
| Fixed rules (second round) | **+3.35** (2.97 to 3.73) | 3.42 / 0.07 | **3.02**: 2.88 → 3.11 | 100 % | never | +5.2 points, p = 0.002 |
| Rules-first learning, warm | +3.23 (2.86 to 3.60) | 3.28 / 0.06 | 2.96: 2.81 → 3.02 | 96 % | 1 % | +6.2 points, p < 0.001 |
| Rules-first learning, cold | **+3.38** (3.00 to 3.75) | 3.43 / 0.06 | 2.98: 2.84 → 3.06 | 96 % | 1 % | +4.0 points, p = 0.01 |
| Thompson sampling, warm (second round) | +2.68 (2.33 to 3.02) | 2.74 / 0.07 | 2.33: 2.10 → 2.56 | 14 % | 6 % | +2.3 points, p = 0.16 |
| Thompson sampling, cold (second round) | +2.43 (2.11 to 2.76) | 2.49 / 0.06 | 2.12: 1.94 → 2.28 | 11 % | 18 % | +3.1 points, p = 0.04 |
| Random test, repeated | +2.27 (1.95 to 2.58) | 2.32 / 0.06 | 1.93: 1.83 → 1.95 | 20 % | 19 % | +4.0 points, p = 0.01 |
| Random test (second round) | +2.06 (1.76 to 2.36) | 2.09 / 0.03 | 1.89: 1.83 → 1.91 | 18 % | 20 % | +2.7 points, p = 0.10 |

| Same shoppers, first minus second (per 100 sessions) | Difference (95 % bootstrap CI) | p |
|---|---|---|
| Fixed rules − rules-first learning, warm | +0.09 (0.02 to 0.16) | 0.02 |
| Fixed rules − rules-first learning, cold | +0.05 (−0.00 to 0.11) | 0.10 |
| Rules-first learning, warm − Thompson sampling, warm | +0.55 (0.22 to 0.89) | < 0.001 |
| Rules-first learning, cold − Thompson sampling, cold | +0.86 (0.54 to 1.19) | < 0.001 |
| Rules-first learning, warm − cold | −0.02 (−0.12 to 0.06) | 0.62 |
| Random test, repeated − random test | +0.13 (−0.17 to 0.42) | 0.36 |

- **It is safe.** Both runs showed the rules' choice in 96 % of decisions and never switched; every departure was one of
  its tries (about 4 % of decisions). The tries cost 0.05 to 0.09 purchases per 100 sessions against the rules (the
  response table puts them at 0.05 per 100 decisions). The rules-first runs and the rules are within 0.1 of each other,
  with the rules ahead.
- **It is clearly better than Thompson sampling:** +0.55 (warm) and +0.86 (cold) purchases per 100 sessions on the same
  shoppers. Starting from the random test made no difference this time (−0.02, p = 0.62): the test's 10,000 sessions
  made no comparison clear enough to switch.
- **The paired design reproduces:** a second random test on the same shoppers differs from the first by +0.13 per 100
  sessions (p = 0.36).
- **Three problems were found while testing the new mode, fixed, and checked in the replay below before the final
  runs.** (1) Centring the prior on the rules' own rate made a rules' side with 2 decisions look certain, so a handful
  of decisions of another action could cause a switch; both sides now start at their combined rate. (2) A variance that
  came out just below zero by rounding would have made the chance NaN and broken the admin page's JSON; it now counts as
  an even chance. (3) Weighting the learning mode's rare tries (p ≈ 0.006) together with its main choices (p ≈ 0.96) let
  10 lucky tries hold a switch for 222 decisions in a first cold run (browsing and comparing: recommendations instead of
  compare help; in purchases those sessions came out level, 22.4 % vs 22.3 %). Tries and main choices are now weighted
  separately and pooled by size, and that cold run was repeated. A first attempt at the runs also used the demo store's
  own model instead of the base model of the second round; it was stopped and started again.

**How much evidence would it need?** `evaluation.policy_replay` replays the rules run's 10,878 decisions in time order
with the API's switching rule (the Python and Go code give the same chance to nine digits), draws each purchase from
the shopper's planned outcome plus the true effect of the chosen action, and lets outcomes count after a delay like the
API's. Before the replay the learner gets no data, the logged random run, or a simulated random test over the same
decisions. Six seeds each:

| Random test before learning | Value per 100 decisions afterwards (rules 3.02) | Decisions where it preferred another action | What the test cost against the rules |
|---|---|---|---|
| none | 2.96 | 0 % | — |
| the logged random run (10,864 decisions) | 2.96 | 0.4 % | about 120 purchases |
| 21,756 decisions | 3.00 | 0.9 % | about 240 |
| 54,390 decisions | 3.24 (± 0.09) | 6.3 % | about 610 |
| 108,780 decisions | 3.42 (± 0.16) | 8.9 % | about 1,220 |
| 217,560 decisions | 3.72 (± 0.07) | 13.8 % | about 2,440 |

- Without a random test the learner stays at the rules' level minus the 5 % it spends trying other actions
  (2.96 vs 3.02). A random choice is worth 1.90 per 100 decisions, so a random test costs about 1.1 purchases per 100
  decisions while it runs.
- It needs a random test of about 50,000 decisions before it clearly beats the rules, and the gain (0.2 to 0.7 per 100
  decisions) pays the test back only after roughly 300,000 later decisions. With purchases as the only signal, learning
  is worth it for a large store; for a small one the hand-written rules are close to what its data can show.
- The best action per situation would be worth about 4.5 per 100 decisions, so most of the room is still unused even
  after 200,000 random decisions. A less noisy signal than the purchase itself, or sharing what is learned across
  situations, would be needed to get there faster.

**Second round: four policies on the same 10,000 shoppers.** Here "bandit" means Thompson sampling, the learning mode at
the time. After the first round (summarised at the end of this section), five changes were made: a random test and the
bandit can choose to **show nothing**; the situation is now the stage and the shopper's **behaviour** (comparing,
hesitating, direct) instead of the stage and risk band; the bandit starts every situation from the action's **rate
across all situations**; one bandit run **started from the random run's data**; and the runs are **longer and paired**
(10,000 sessions, and the same seed gives every run the same shoppers: persona, plan and reactions).

- **Setup:** the API ran with `HOLDOUT_PERCENT=10`, `SESSION_END_GRACE_MINUTES=0`, `LEARNING_DELAY_SECONDS=75`, the
  base Random Forest model and the normal risk bands, as in the first round. Runs in this order, seed 2027:
  random test, bandit started from the random run's data ("warm"), fixed rules, bandit from zero ("cold"). The
  simulator kept its old fixed pauses (section 10), so the rounds are comparable.
- **Exact effect:** the simulator knows each shopper's planned outcome, so the purchases a policy added (planned to
  leave, then bought) and lost (planned to buy, then left) are counted exactly, per 100 treated sessions.
- **Value per decision:** the response table gives the true expected effect of every action offered at every decision
  (purchase chance added for a planned leaver, purchase chance lost for an annoyed planned buyer). The chosen action is
  compared with the **best action per situation** (actions ranked by their average true effect where they were
  offered, which is what a learner that only sees the situation converges to) and with the **ideal** choice for each
  shopper, which would need to know the persona.

| Policy (10,000 sessions) | Purchases added per 100 treated sessions (95 % CI) | Added / lost | Value per 100 decisions: first → last third | Showed nothing | Treated vs holdout sessions |
|---|---|---|---|---|---|
| Random test | +2.06 (1.76 to 2.36) | 2.09 / 0.03 | 1.89: 1.83 → 1.91 | 20 % | +2.7 points, p = 0.10 |
| Bandit, warm | +2.68 (2.33 to 3.02) | 2.74 / 0.07 | 2.33: 2.10 → 2.56 | 6 % | +2.3 points, p = 0.16 |
| Fixed rules | **+3.35** (2.97 to 3.73) | 3.42 / 0.07 | **3.02**: 2.88 → 3.11 | never | +5.2 points, p = 0.002 |
| Bandit, cold | +2.43 (2.11 to 2.76) | 2.49 / 0.06 | 2.12: 1.94 → 2.28 | 18 % | +3.1 points, p = 0.04 |

The best action per situation is worth 4.45 per 100 decisions and the ideal choice 4.90 (in the first round, with
the stage and risk band as the situation: 4.1 and 4.9).

| Same shoppers, first minus second (per 100 sessions) | Difference (95 % bootstrap CI) | p |
|---|---|---|
| Warm bandit − random test | +0.53 (0.25 to 0.84) | < 0.001 |
| Cold bandit − random test | +0.32 (0.00 to 0.64) | 0.045 |
| Warm bandit − cold bandit | +0.21 (−0.10 to 0.52) | 0.19 |
| Fixed rules − warm bandit | +0.70 (0.34 to 1.03) | < 0.001 |
| Fixed rules − cold bandit | +0.91 (0.58 to 1.23) | < 0.001 |

- **The experiments are now conclusive.** Every run met the same 10,000 shoppers (100 % of the paired sessions have
  the same persona and plan), so a difference of half a purchase per 100 sessions is clearly measured. The classic
  treated-vs-holdout test on the same runs cannot separate the policies (its intervals overlap).
- **Both bandits learn**: their value per decision rises across the run (warm 2.10 → 2.56, cold 1.94 → 2.28), and both
  beat the random test. Starting from the random run's data is better than starting from zero, but within 10,000
  sessions the gap is not significant.
- **"Show nothing" is rarely right here:** only 2 % of decisions are ones where every action would hurt (the annoyed
  focused buyers). The warm bandit learned to show nothing in 6 % of decisions; the cold bandit still does in 18 %.
- **The fixed rules still win**, by 0.7 purchases per 100 sessions over the warm bandit. They put help chat first at
  checkout, which is the strongest action for the checkout hesitators (9.4 vs 5.2 purchases added per 100 of them).
  For the cart abandoners the two are level within noise (4.5 vs 4.2); neither learned that coupons work best for them.
- **Why the bandit is slow:** an action's effect is a few points on purchase rates of 20 to 40 %, and different
  shoppers are offered different actions. A recommendation needs only one viewed product, so it is also offered to
  focused buyers early in their visit, who buy anyway; its purchase rate looks high for the wrong reason. In the last
  third the warm bandit chose "popular product" in 71 % of the browsing-and-comparing decisions and recommendations in
  71 % of the browsing-and-direct ones, while the best actions there are the cheaper alternative and compare help.
  An offline check scored greedy choices learned from the whole random run against the rules run's decisions: choosing
  by purchase rate after the action reaches 1.98 per 100 decisions, choosing by the difference from "show nothing" in
  decisions where the action was offered reaches 2.39 (that removes the offer bias), and the rules reach 3.02. So
  purchases alone are a noisy teacher; the rules carry knowledge that 10,000 sessions do not reveal.
- **Single cells mislead:** in the random run, "show nothing" seems to lift purchases by 13 points over the holdout in
  one situation (95 % CI −1 to 28), although it does nothing; the session's other decision counts too.

**Replaying the rules on the random run's logs (10,864 decisions, propensity 1/k):** IPS 21.1 %, self-normalised IPS
21.5 %, doubly robust 21.3 %; the rules run then measured 23.3 % per decision. The replay was about 2 points low this
time (in the first round it was about 1 point high): a session can have two decisions, and in the random run the other
one was random, so a replay of one decision at a time carries part of the logging policy's value.

**First round (3,000 sessions per run, seeds 101, 202 and 303, situation = stage and risk band, `HOLDOUT_PERCENT=20`).**
Purchases after a shown decision: random 21.2 %, bandit 23.3 %, rules 23.0 %; treated vs holdout sessions +0.6 points
(p = 0.80), +6.2 (p = 0.005) and +4.5 (p = 0.04); value per 100 decisions against the same response table: 2.4, 2.5
and 3.0. With different shoppers in every run and 3,000 sessions, those differences could not be told apart. A focused
bandit run with only coupon, save cart and cart reminder dropped save cart (the weakest) within about 230 decisions.
The first round's raw numbers are in `policy_experiment.json` as committed in `aec90a6`.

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

**Pauses taken from real shoppers (`realdata.profile`, `--timing rees46`).** The REES46 sessions have 244,897 pauses
between a product view or cart addition and the next one: median 31 s, 51 % longer than 30 s, 99th percentile 576 s
(longer pauses are cut at 1,200 s). The simulator now draws the pause before each product view and cart addition from
these quantiles (`ml/simulator/real_gaps.json`), and a pause over 30 s adds an IDLE event after 30 s, as the browser
SDK does. The other steps (search, checkout, purchase, leaving) keep their short fixed ranges. Two lab sites with every
action switched off got the same 8,000 shoppers (seed 31), once with the old fixed pauses and once with the real ones:

| | REES46 (real) | Old fixed pauses | Real pauses |
|---|---|---|---|
| Median session length | 197 s | 199 s | 441 s |
| 90th percentile length | 1,055 s | 426 s | 1,063 s |
| Idle periods per session | 3.4 | 0.96 | 4.0 |
| Abandonment | 69.2 % | 66.5 % | 66.5 % |
| REES46 base model as it is: ROC-AUC | — | 0.521 | 0.534 |
| REES46 base model: PR-AUC vs share of abandoned rows | — | 0.650 vs 0.650 | 0.698 vs 0.674 |
| Trained on the lab's sessions: ROC-AUC / PR-AUC | — | 0.735 / 0.827 | 0.697 / 0.817 |

| Lab training sessions (test PR-AUC) | Old pauses: lab data only | Old pauses: fine-tuned | Real pauses: lab data only | Real pauses: fine-tuned |
|---|---|---|---|---|
| 112 (2 %) | 0.746 | **0.758** | 0.718 | **0.729** |
| 280 (5 %) | 0.788 | **0.800** | 0.750 | **0.754** |
| 560 (10 %) | 0.796 | **0.808** | 0.786 | **0.792** |
| 1,400 (25 %) | 0.818 | 0.821 | 0.801 | 0.805 |
| 2,800 (50 %) | 0.824 | 0.825 | 0.812 | 0.812 |
| 5,600 (100 %) | 0.827 | 0.828 | 0.817 | 0.815 |

- The real pauses match REES46's long sessions and its pauses (90th percentile and idle periods). The median session
  becomes too long, because the simulated shoppers also search, check out and hesitate on purpose, which REES46 does
  not record.
- The real-data model gains a little: with the old pauses it had no skill at all on the lab (its PR-AUC equals the
  share of abandoned rows); with the real pauses it is slightly better than chance. Fine-tuning still helps by about
  0.01 PR-AUC with a few hundred sessions. So pause timing was only a small part of why the real-data model does not
  transfer: the two shops differ in what shoppers do, not only in how long they wait.
- The real pauses make the store's own model's job harder (ROC-AUC 0.735 → 0.697), because a pause no longer marks
  only the hesitating personas. That is closer to a real shop.
- `simulate_traffic` now uses the real pauses by default; `--timing simple` gives the old fixed ranges. The policy
  experiments in section 9 keep the old timing, so they stay comparable with the earlier runs.
- Raw numbers: `real_vs_simulated_timing.json`, `finetune_lab-simple-timing.json` and `finetune_lab-real-timing.json`
  (plots `finetune_lab-*_scarcity.png`).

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

**Policy experiments (section 9):** start the API with `HOLDOUT_PERCENT=10`, `SESSION_END_GRACE_MINUTES=0`,
`LEARNING_DELAY_SECONDS=75` and both rate limits raised, put the admin login in `ml/.env`, and point the demo site at
the base model (Admin → Model) to match these runs. Then, in this order:

```bash
python -m evaluation.policy_experiment --selection random --seed 2027 --sessions 10000 --delay 0.05 --log-file data/policy_v2_random.csv
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --keep-learning --log-file data/policy_v2_bandit_warm.csv
python -m evaluation.policy_experiment --selection rules  --seed 2027 --sessions 10000 --delay 0.05 --log-file data/policy_v2_rules.csv
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --log-file data/policy_v2_bandit_cold.csv
python -m evaluation.policy_experiment --selection random --seed 2027 --sessions 10000 --delay 0.05 --log-file data/policy_v3_random.csv
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --keep-learning --log-file data/policy_v3_rules_first_warm.csv
python -m evaluation.policy_experiment --selection bandit --seed 2027 --sessions 10000 --delay 0.1 --log-file data/policy_v3_rules_first_cold.csv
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

The `policy_v2` bandit runs used Thompson sampling, the learning mode until commit `07797f3`; the third round's
rules-first runs and `policy_v4_third_round_warm` need the code of commit `e692415`. With the current code
`--selection bandit` is the fourth round's learning mode. Before `policy_v4_third_round_warm`, the demo site's
`learning_since` was set back to the start of the first fourth-round random test.

Each run leaves the demo site in its own mode, with its webhook events switched off so that thousands of simulated
abandoned carts do not reach the store's receiver: switch it back to fixed rules, all actions on, the ₹5,000 coupon
budget, its webhook events and its own model afterwards.

**Real data and the store's model (section 10):**

```bash
python -m realdata.rees46
python -m training.pretrain
python -m sites.finetune --site demo --register --activate
python -m realdata.compare
```

For the pause comparison, create two sites in Admin → Sites, switch every action off on both, and run:

```bash
python -m realdata.profile
python -m simulator.simulate_traffic --sessions 8000 --seed 31 --timing simple --site-key <first key> --log-file data/lab_simple.csv
python -m simulator.simulate_traffic --sessions 8000 --seed 31 --timing rees46 --site-key <second key> --log-file data/lab_rees46.csv
python -m realdata.compare --site lab-simple-timing --site lab-real-timing --output evaluation/reports/real_vs_simulated_timing.json
python -m sites.finetune --site lab-simple-timing
python -m sites.finetune --site lab-real-timing
```

Wait about 3 minutes after a simulator run before the report, so the abandoned sessions get closed.
