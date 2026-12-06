import unittest

import numpy as np
import pandas as pd

from evaluation.policy_replay import Comparisons, learn, random_test

NONE = "NONE"


def add_many(comparisons, eligible, chosen, converted, failed, propensity=1.0, selection="bandit"):
    for outcome in [1.0] * converted + [0.0] * failed:
        comparisons.add("cart/hesitating", eligible, chosen, propensity, outcome, selection)


def contexts(count, saved_by_b):
    rows = []
    for number in range(count):
        leaving = number % 2 == 0
        rows.append({
            "segment": "cart/hesitating",
            "eligible": ["A", "B"],
            "planned_outcome": "abandoned" if leaving else "converted",
            "values": {"A": 0.05 if leaving else 0.0, "B": saved_by_b if leaving else 0.0, NONE: 0.0},
        })
    return pd.DataFrame(rows)


class ComparisonsTest(unittest.TestCase):
    def test_the_rule_for_switching_matches_the_api(self):
        comparisons = Comparisons()
        add_many(comparisons, ["A", "B"], "A", 60, 140)
        add_many(comparisons, ["A", "B"], "B", 80, 120)
        self.assertAlmostEqual(comparisons.chance("cart/hesitating", "A", "B"), 0.9803583213171109, places=9)
        self.assertEqual(comparisons.preferred("cart/hesitating", ["A", "B"]), "B")
        self.assertEqual(comparisons.preferred("cart/hesitating", ["A", "B", "C", "D", "E", NONE]), "A")

    def test_a_random_test_is_not_drowned_out_by_rare_tries(self):
        comparisons = Comparisons()
        add_many(comparisons, ["A", "B"], "B", 120, 180, propensity=1 / 8, selection="random")
        add_many(comparisons, ["A", "B"], "B", 1, 9, propensity=1 / 160)
        size, purchases = comparisons.evidence("cart/hesitating", "A", "B", "alternative")
        self.assertAlmostEqual(size, 310)
        self.assertAlmostEqual(purchases / size, 121 / 310)

    def test_tries_do_not_drown_out_the_main_choice(self):
        comparisons = Comparisons()
        add_many(comparisons, ["A", "B"], "B", 6, 4, propensity=1 / 160)
        add_many(comparisons, ["A", "B"], "B", 49, 173, propensity=0.96)
        size, purchases = comparisons.evidence("cart/hesitating", "A", "B", "alternative")
        self.assertAlmostEqual(size, 232)
        self.assertAlmostEqual(purchases / size, 55 / 232)

    def test_alternatives_start_as_good_as_the_rules_choice(self):
        comparisons = Comparisons()
        add_many(comparisons, ["A", "B"], "A", 20, 980)
        self.assertEqual(comparisons.chance("cart/hesitating", "A", "B"), 0.5)
        add_many(comparisons, ["A", "B"], "B", 1, 0)
        self.assertLess(comparisons.chance("cart/hesitating", "A", "B"), 0.95)


class LearningTest(unittest.TestCase):
    def test_equal_actions_keep_the_rules_choice(self):
        result = learn(contexts(2000, saved_by_b=0.05), Comparisons(), np.random.default_rng(3))
        self.assertLess(result["preferred_another_share"], 0.05)
        self.assertAlmostEqual(result["value_per_100"], 2.5, delta=0.3)

    def test_a_random_test_reveals_a_clearly_better_action(self):
        data = contexts(2000, saved_by_b=0.40)
        rng = np.random.default_rng(4)
        result = learn(data, random_test(data, 1, rng), rng)
        self.assertGreater(result["preferred_another_share"], 0.95)
        self.assertGreater(result["value_per_100"], 18.0)


if __name__ == "__main__":
    unittest.main()
