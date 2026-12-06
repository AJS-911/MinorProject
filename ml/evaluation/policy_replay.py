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
OUTCOME_LAG = 700
REFRESH_EVERY = 270


def options(eligible):
    return [action for action in eligible if action != NO_ACTION] + [NO_ACTION]


def belief(size, purchases, start):
    alpha, beta = PRIOR_DECISIONS * start + purchases, PRIOR_DECISIONS * (1 - start) + size - purchases
    total = alpha + beta
    return alpha / total, alpha * beta / (total * total * (total + 1))


class Comparisons:
    def __init__(self):
        self.sides = defaultdict(lambda: defaultdict(lambda: np.zeros(3)))

    def add(self, segment, eligible, chosen, propensity, converted, selection):
        rules, weight = eligible[0], 1 / propensity
        for alternative in eligible[1:]:
            if chosen in (rules, alternative):
                side = "rules" if chosen == rules else "alternative"
                self.sides[(segment, rules, alternative, side)][(selection, propensity > 0.5)] += (weight, weight * converted, weight * weight)

    def evidence(self, segment, rules, alternative, side):
        size = purchases = 0.0
        for weight, converted, squares in self.sides.get((segment, rules, alternative, side), {}).values():
            effective = weight * weight / squares
            size, purchases = size + effective, purchases + effective * converted / weight
        return size, purchases

    def chance(self, segment, rules, alternative):
        rules_size, rules_purchases = self.evidence(segment, rules, alternative, "rules")
        size, purchases = self.evidence(segment, rules, alternative, "alternative")
        if rules_size == 0 or size == 0:
            return 0.5
        start = (rules_purchases + purchases) / (rules_size + size)
        rules_mean, rules_variance = belief(rules_size, rules_purchases, start)
        mean, variance = belief(size, purchases, start)
        spread = rules_variance + variance
        return 0.5 if spread <= 0 else 0.5 * math.erfc((rules_mean - mean) / math.sqrt(2 * spread))

    def rate(self, segment, rules, alternative):
        size, purchases = self.evidence(segment, rules, alternative, "alternative")
        return purchases / size

    def preferred(self, segment, eligible):
        rules, alternatives = eligible[0], eligible[1:]
        needed = 1 - (1 - CONFIDENCE) / len(alternatives)
        passing = [action for action in alternatives if self.chance(segment, rules, action) >= needed]
        return max(passing, key=lambda action: self.rate(segment, rules, action)) if passing else rules


def purchase(row, action, rng):
    planned = 1.0 if row.planned_outcome == "converted" else 0.0
    return float(rng.random() < planned + row.values[action])


def random_test(contexts, passes, rng):
    comparisons = Comparisons()
    for _ in range(passes):
        for row in contexts.itertuples():
            choices = options(row.eligible)
            chosen = choices[rng.integers(len(choices))]
            comparisons.add(row.segment, choices, chosen, 1 / len(choices), purchase(row, chosen, rng), "random")
    return comparisons


def logged(rows):
    comparisons = Comparisons()
    for row in rows.itertuples():
        comparisons.add(row.segment, options(row.eligible), row.type, row.propensity, row.converted, "random")
    return comparisons


def learn(contexts, comparisons, rng):
    pending, values, preferred_other = deque(), [], 0
    for index, row in enumerate(contexts.itertuples()):
        if index % REFRESH_EVERY == 0:
            while pending and pending[0][0] <= index - OUTCOME_LAG:
                comparisons.add(*pending.popleft()[1])
        choices = options(row.eligible)
        preferred = comparisons.preferred(row.segment, choices)
        chosen = choices[rng.integers(len(choices))] if rng.random() < EXPLORATION_RATE else preferred
        propensity = EXPLORATION_RATE / len(choices) + (1 - EXPLORATION_RATE) * (chosen == preferred)
        preferred_other += preferred != choices[0]
        pending.append((index, (row.segment, choices, chosen, propensity, purchase(row, chosen, rng), "bandit")))
        values.append(row.values[chosen])
    return summary(values, preferred_other)


def summary(values, preferred_other):
    values = np.asarray(values)
    size = len(values) // PARTS
    return {
        "value_per_100": round(100 * float(values.mean()), 2),
        "by_third": [round(100 * float(values[part * size:(part + 1) * size].mean()), 2) for part in range(PARTS)],
        "preferred_another_share": round(preferred_other / len(values), 3),
    }


def averaged(results):
    return {
        "value_per_100": round(float(np.mean([result["value_per_100"] for result in results])), 2),
        "value_spread": round(float(np.std([result["value_per_100"] for result in results])), 2),
        "by_third": np.mean([result["by_third"] for result in results], axis=0).round(2).tolist(),
        "preferred_another_share": round(float(np.mean([result["preferred_another_share"] for result in results])), 3),
        "seeds": len(results),
    }


def replay(contexts, random_rows, passes, seeds):
    starts = {"no random test": lambda rng: Comparisons(),
              f"the logged random run ({len(random_rows)} decisions)": lambda rng: logged(random_rows)}
    for count in passes:
        starts[f"a random test of {count * len(contexts)} decisions"] = lambda rng, count=count: random_test(contexts, count, rng)

    results = {}
    for name, start in starts.items():
        runs = []
        for seed in range(seeds):
            rng = np.random.default_rng(seed)
            runs.append(learn(contexts, start(rng), rng))
        results[name] = averaged(runs)
        print(f"  after {name}: {results[name]['value_per_100']:.2f} per 100 decisions (by third {results[name]['by_third']}),"
              f" another action preferred in {results[name]['preferred_another_share']:.1%}", flush=True)
    return results


def main():
    parser = argparse.ArgumentParser(description="Replay rules-first learning on a run's decisions with simulated purchases")
    parser.add_argument("--contexts", type=Path, required=True, help="log file of the rules run whose decisions are replayed")
    parser.add_argument("--random-run", type=Path, required=True, help="log file of a random run, used as a logged random test")
    parser.add_argument("--passes", default="5,20", help="sizes of simulated random tests, in passes over the decisions")
    parser.add_argument("--seeds", type=int, default=3)
    parser.add_argument("--output", type=Path, default=REPORT_FILE)
    args = parser.parse_args()

    contexts = with_values(load_run(args.contexts)[1]).sort_values("created_at").reset_index(drop=True)
    random_rows = delivered(load_run(args.random_run)[1])
    report = {
        "decisions": len(contexts),
        "rules_per_100": round(100 * float(contexts["value"].mean()), 2),
        "random_choice_per_100": round(100 * float(np.mean([np.mean(list(value.values())) for value in contexts["values"]])), 2),
        "exploration_rate": EXPLORATION_RATE,
        "confidence": CONFIDENCE,
        "prior_decisions": PRIOR_DECISIONS,
    }
    print(f"Replaying {report['decisions']} decisions: the rules reach {report['rules_per_100']:.2f} per 100 decisions,"
          f" a random choice {report['random_choice_per_100']:.2f}. Rules-first learning:")
    report["learning"] = replay(contexts, random_rows, [int(count) for count in args.passes.split(",") if count], args.seeds)
    write_json(report, args.output)
    print(f"Saved {args.output}")


if __name__ == "__main__":
    main()
