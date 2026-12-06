import argparse
import math
from collections import defaultdict, deque
from pathlib import Path

import numpy as np

from evaluation.evaluate import write_json
from evaluation.policy_report import NO_ACTION, PARTS, delivered, load_run, with_values
from src.config import REPORTS_DIR

REPORT_FILE = REPORTS_DIR / "policy_replay.json"
EXPLORATION_RATE = 0.05
CONFIDENCE = 0.95
PRIOR_DECISIONS = 10
RISK_BANDS = 10
EXPECTED_DECISIONS = 20
OUTCOME_LAG = 700
REFRESH_EVERY = 270
VARIANTS = {
    "rules_purchases": ("rules", "purchase", "decisions where the rules picked the same action, purchases (third round)"),
    "situation_purchases": ("situation", "purchase", "every decision in the situation, purchases"),
    "rules_expected": ("rules", "expected", "decisions where the rules picked the same action, purchases against expectations"),
    "situation_expected": ("situation", "expected", "every decision in the situation, purchases against expectations (the API)"),
    "shared_expected": ("shared", "expected", "also shared across situations as far as they agree, purchases against expectations"),
    "situation_planned": ("situation", "planned", "every decision in the situation, knowing who would have bought anyway (impossible in a store)"),
}


def options(eligible):
    return [action for action in eligible if action != NO_ACTION] + [NO_ACTION]


def risk_band(risk_score):
    return min(int(risk_score * RISK_BANDS), RISK_BANDS - 1)


def expected_purchase(history):
    overall = float(history["converted"].mean())
    cells = history.groupby([history["risk_score"].map(risk_band), history["trigger_event"]])["converted"].agg(["sum", "count"])
    rates = ((cells["sum"] + EXPECTED_DECISIONS * overall) / (cells["count"] + EXPECTED_DECISIONS)).to_dict()
    return lambda row: rates.get((risk_band(row.risk_score), row.trigger_event), overall)


SIGNALS = {
    "purchase": lambda history: lambda row: 0.0,
    "expected": expected_purchase,
    "planned": lambda history: lambda row: 1.0 if row.planned_outcome == "converted" else 0.0,
}


def evidence(groups):
    total = np.zeros(4)
    for weight, weight_squares, *sums in groups:
        size = weight * weight / weight_squares
        total += [size, *(size / weight * np.asarray(sums))]
    return total


def belief(side, start, second):
    size, purchases, expected, squares = side
    total = size + PRIOR_DECISIONS
    mean = (purchases - expected + PRIOR_DECISIONS * start) / total
    return mean, ((squares + PRIOR_DECISIONS * second) / total - mean * mean) / (total + 1)


def estimate(rules_side, side):
    if rules_side[0] == 0 or side[0] == 0:
        return 0.0, 0.0
    size = rules_side[0] + side[0]
    start = (rules_side[1] - rules_side[2] + side[1] - side[2]) / size
    second = (rules_side[3] + side[3]) / size
    rules_mean, rules_variance = belief(rules_side, start, second)
    mean, variance = belief(side, start, second)
    return mean - rules_mean, rules_variance + variance


def chance(gain, variance):
    return 0.5 if variance <= 0 else 0.5 * math.erfc(-gain / math.sqrt(2 * variance))


def shared(own, others):
    if len(others) < 2:
        return own
    found = np.array(others + ([own] if own[1] > 0 else []))
    precision = 1 / found[:, 1]
    scale = precision.sum() - (precision ** 2).sum() / precision.sum()
    if scale <= 0:
        return own
    fixed = (precision * found[:, 0]).sum() / precision.sum()
    disagreement = (precision * (found[:, 0] - fixed) ** 2).sum() - (len(found) - 1)
    spread = max(0.0, disagreement / scale)
    others = np.array(others)
    weights = 1 / (others[:, 1] + spread)
    prior, prior_variance = (weights * others[:, 0]).sum() / weights.sum(), spread + 1 / weights.sum()
    if own[1] <= 0:
        return prior, prior_variance
    precision = 1 / own[1] + 1 / prior_variance
    return (own[0] / own[1] + prior / prior_variance) / precision, 1 / precision


class Comparisons:
    def __init__(self, pooling="situation"):
        self.pooling = pooling
        self.cells = defaultdict(lambda: defaultdict(lambda: np.zeros(5)))
        self.segments = set()
        self.cache = {}

    def add(self, segment, eligible, chosen, propensity, purchased, expected, selection):
        weight = 1 / propensity
        rules = eligible[0] if self.pooling == "rules" else ""
        sums = (weight, weight * weight, weight * purchased, weight * expected, weight * (purchased - expected) ** 2)
        for other in eligible:
            if other != chosen:
                self.cells[(segment, rules, chosen, other)][(selection, propensity > 0.5)] += sums
        self.segments.add(segment)
        self.cache.clear()

    def side(self, segment, rules, chosen, other):
        key = (segment, rules if self.pooling == "rules" else "", chosen, other)
        return evidence(self.cells[key].values()) if key in self.cells else np.zeros(4)

    def compare(self, segment, rules, alternative):
        return estimate(self.side(segment, rules, rules, alternative), self.side(segment, rules, alternative, rules))

    def estimate(self, segment, rules, alternative):
        key = (segment, rules, alternative)
        if key not in self.cache:
            own = self.compare(segment, rules, alternative)
            if self.pooling == "shared":
                others = [self.compare(other, rules, alternative) for other in sorted(self.segments - {segment})]
                own = shared(own, [found for found in others if found[1] > 0])
            self.cache[key] = own
        return self.cache[key]

    def chance(self, segment, rules, alternative):
        return chance(*self.estimate(segment, rules, alternative))

    def preferred(self, segment, eligible):
        rules, alternatives = eligible[0], eligible[1:]
        needed = 1 - (1 - CONFIDENCE) / len(alternatives)
        passing = [action for action in alternatives if self.chance(segment, rules, action) >= needed]
        return max(passing, key=lambda action: self.estimate(segment, rules, action)[0]) if passing else rules


def purchase(row, action, rng):
    planned = 1.0 if row.planned_outcome == "converted" else 0.0
    return float(rng.random() < planned + row.values[action])


def random_test(comparisons, contexts, passes, rng, expected):
    for _ in range(passes):
        for row in contexts.itertuples():
            choices = options(row.eligible)
            chosen = choices[rng.integers(len(choices))]
            comparisons.add(row.segment, choices, chosen, 1 / len(choices), purchase(row, chosen, rng), expected(row), "random")
    return comparisons


def logged(comparisons, rows, expected):
    for row in rows.itertuples():
        comparisons.add(row.segment, options(row.eligible), row.type, row.propensity, row.converted, expected(row), "random")
    return comparisons


def learn(contexts, comparisons, rng, expected):
    pending, values, preferred_other, switches = deque(), [], 0, []
    for index, row in enumerate(contexts.itertuples()):
        if index % REFRESH_EVERY == 0:
            while pending and pending[0][0] <= index - OUTCOME_LAG:
                comparisons.add(*pending.popleft()[1])
        choices = options(row.eligible)
        preferred = comparisons.preferred(row.segment, choices)
        chosen = choices[rng.integers(len(choices))] if rng.random() < EXPLORATION_RATE else preferred
        propensity = EXPLORATION_RATE / len(choices) + (1 - EXPLORATION_RATE) * (chosen == preferred)
        preferred_other += preferred != choices[0]
        if chosen == preferred != choices[0]:
            switches.append(row.values[chosen] - row.values[choices[0]])
        pending.append((index, (row.segment, choices, chosen, propensity, purchase(row, chosen, rng), expected(row), "bandit")))
        values.append(row.values[chosen])
    return summary(values, preferred_other, switches)


def summary(values, preferred_other, switches):
    values, switches = np.asarray(values), np.asarray(switches)
    size = len(values) // PARTS
    return {
        "value_per_100": round(100 * float(values.mean()), 2),
        "by_third": [round(100 * float(values[part * size:(part + 1) * size].mean()), 2) for part in range(PARTS)],
        "preferred_another_share": round(preferred_other / len(values), 3),
        "switches_gain_per_100": round(100 * float(switches.sum()) / len(values), 3),
        "wrong_switches_loss_per_100": round(100 * float(switches[switches < 0].sum()) / len(values), 3),
    }


def averaged(results):
    return {
        "value_per_100": round(float(np.mean([result["value_per_100"] for result in results])), 2),
        "value_spread": round(float(np.std([result["value_per_100"] for result in results])), 2),
        "by_third": np.mean([result["by_third"] for result in results], axis=0).round(2).tolist(),
        "preferred_another_share": round(float(np.mean([result["preferred_another_share"] for result in results])), 3),
        "switches_gain_per_100": round(float(np.mean([result["switches_gain_per_100"] for result in results])), 3),
        "wrong_switches_loss_per_100": round(float(np.mean([result["wrong_switches_loss_per_100"] for result in results])), 3),
        "seeds": len(results),
    }


def replay(contexts, random_rows, passes, seeds, names):
    starts = {"no random test": lambda comparisons, rng, expected: comparisons,
              f"the logged random run ({len(random_rows)} decisions)":
                  lambda comparisons, rng, expected: logged(comparisons, random_rows, expected)}
    for count in passes:
        starts[f"a random test of {count * len(contexts)} decisions"] = (
            lambda comparisons, rng, expected, count=count: random_test(comparisons, contexts, count, rng, expected))

    results = {}
    for name in names:
        pooling, signal, description = VARIANTS[name]
        expected = SIGNALS[signal](contexts)
        results[name] = {"description": description, "starts": {}}
        print(f"\n{name}: {description}", flush=True)
        for start_name, start in starts.items():
            runs = []
            for seed in range(seeds):
                rng = np.random.default_rng(seed)
                runs.append(learn(contexts, start(Comparisons(pooling), rng, expected), rng, expected))
            result = results[name]["starts"][start_name] = averaged(runs)
            print(f"  after {start_name}: {result['value_per_100']:.2f} per 100 decisions (± {result['value_spread']:.2f},"
                  f" by third {result['by_third']}), another action preferred in {result['preferred_another_share']:.1%},"
                  f" switches {result['switches_gain_per_100']:+.3f} of which wrong {result['wrong_switches_loss_per_100']:+.3f}", flush=True)
    return results


def main():
    parser = argparse.ArgumentParser(description="Replay rules-first learning on a run's decisions with simulated purchases")
    parser.add_argument("--contexts", type=Path, required=True, help="log file of the rules run whose decisions are replayed")
    parser.add_argument("--random-run", type=Path, required=True, help="log file of a random run, used as a logged random test")
    parser.add_argument("--passes", default="2,5,10", help="sizes of simulated random tests, in passes over the decisions")
    parser.add_argument("--seeds", type=int, default=6)
    parser.add_argument("--variants", default=",".join(VARIANTS), help=f"comma-separated, from {', '.join(VARIANTS)}")
    parser.add_argument("--output", type=Path, default=REPORT_FILE)
    args = parser.parse_args()

    names = [name for name in args.variants.split(",") if name]
    if unknown := set(names) - VARIANTS.keys():
        raise SystemExit(f"unknown variants: {', '.join(sorted(unknown))}")
    contexts = with_values(load_run(args.contexts)[1]).sort_values("created_at").reset_index(drop=True)
    random_rows = delivered(load_run(args.random_run)[1])
    report = {
        "decisions": len(contexts),
        "rules_per_100": round(100 * float(contexts["value"].mean()), 2),
        "random_choice_per_100": round(100 * float(np.mean([np.mean(list(value.values())) for value in contexts["values"]])), 2),
        "exploration_rate": EXPLORATION_RATE,
        "confidence": CONFIDENCE,
        "prior_decisions": PRIOR_DECISIONS,
        "risk_bands": RISK_BANDS,
        "expected_decisions": EXPECTED_DECISIONS,
    }
    print(f"Replaying {report['decisions']} decisions: the rules reach {report['rules_per_100']:.2f} per 100 decisions,"
          f" a random choice {report['random_choice_per_100']:.2f}.")
    report["learning"] = replay(contexts, random_rows, [int(count) for count in args.passes.split(",") if count], args.seeds, names)
    write_json(report, args.output)
    print(f"Saved {args.output}")


if __name__ == "__main__":
    main()
