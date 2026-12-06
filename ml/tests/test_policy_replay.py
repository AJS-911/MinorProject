import unittest

import numpy as np
import pandas as pd

from evaluation.policy_replay import Comparisons, chance, estimate, expected_purchase, learn, random_test

NONE = "NONE"
SEGMENT = "cart/hesitating"


def nothing_expected(row):
    return 0.0


def add_many(comparisons, eligible, chosen, converted, failed, propensity=1.0, selection="bandit", segment=SEGMENT, expected=0.0):
    for outcome in [1.0] * converted + [0.0] * failed:
        comparisons.add(segment, eligible, chosen, propensity, outcome, expected, selection)


def contexts(count, saved_by_b):
    rows = []
    for number in range(count):
        leaving = number % 2 == 0
        rows.append({
            "segment": SEGMENT,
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
        self.assertAlmostEqual(comparisons.chance(SEGMENT, "A", "B"), 0.9803583213171109, places=9)
        self.assertEqual(comparisons.preferred(SEGMENT, ["A", "B"]), "B")
        self.assertEqual(comparisons.preferred(SEGMENT, ["A", "B", "C", "D", "E", NONE]), "A")

    def test_purchases_against_expectations_match_the_api(self):
        explained = chance(*estimate(np.array([200, 60, 60, 20.0]), np.array([200, 75, 60, 22.0])))
        unexplained = chance(*estimate(np.array([200, 60, 0, 60.0]), np.array([200, 75, 0, 75.0])))
        self.assertAlmostEqual(explained, 0.9890938621346113, places=9)
        self.assertLess(unexplained, 0.95)

    def test_shoppers_who_buy_as_expected_show_no_difference(self):
        comparisons = Comparisons()
        add_many(comparisons, ["A", "B"], "A", 60, 240, expected=0.2)
        add_many(comparisons, ["A", "B"], "B", 90, 210, expected=0.3)
        self.assertAlmostEqual(comparisons.chance(SEGMENT, "A", "B"), 0.5, places=9)

    def test_a_random_test_is_not_drowned_out_by_rare_tries(self):
        comparisons = Comparisons()
        add_many(comparisons, ["A", "B"], "B", 120, 180, propensity=1 / 8, selection="random")
        add_many(comparisons, ["A", "B"], "B", 1, 9, propensity=1 / 160)
        size, purchases, _, _ = comparisons.side(SEGMENT, "A", "B", "A")
        self.assertAlmostEqual(size, 310)
        self.assertAlmostEqual(purchases / size, 121 / 310)

    def test_tries_do_not_drown_out_the_main_choice(self):
        comparisons = Comparisons()
        add_many(comparisons, ["A", "B"], "B", 6, 4, propensity=1 / 160)
        add_many(comparisons, ["A", "B"], "B", 49, 173, propensity=0.96)
        size, purchases, _, _ = comparisons.side(SEGMENT, "A", "B", "A")
        self.assertAlmostEqual(size, 232)
        self.assertAlmostEqual(purchases / size, 55 / 232)

    def test_alternatives_start_as_good_as_the_rules_choice(self):
        comparisons = Comparisons()
        add_many(comparisons, ["A", "B"], "A", 20, 980)
        self.assertEqual(comparisons.chance(SEGMENT, "A", "B"), 0.5)
        add_many(comparisons, ["A", "B"], "B", 1, 0)
        self.assertLess(comparisons.chance(SEGMENT, "A", "B"), 0.95)

    def test_the_whole_situation_counts_where_both_actions_could_be_shown(self):
        for pooling, counted in (("situation", 200), ("rules", 0)):
            comparisons = Comparisons(pooling)
            add_many(comparisons, ["C", "A", "B"], "B", 80, 120, propensity=1 / 3, selection="random")
            size = comparisons.side(SEGMENT, "A", "B", "A")[0]
            self.assertAlmostEqual(size, counted, msg=pooling)

    def test_situations_share_only_as_far_as_they_agree(self):
        def shared_chance(gains):
            comparisons = Comparisons("shared")
            for number, gain in enumerate(gains):
                segment = f"stage/{number}"
                add_many(comparisons, ["A", "B"], "A", 60, 140, segment=segment)
                add_many(comparisons, ["A", "B"], "B", 60 + gain, 140 - gain, segment=segment)
            add_many(comparisons, ["A", "B"], "A", 6, 14)
            add_many(comparisons, ["A", "B"], "B", 8, 12)
            return comparisons.chance(SEGMENT, "A", "B")

        alone = Comparisons()
        add_many(alone, ["A", "B"], "A", 6, 14)
        add_many(alone, ["A", "B"], "B", 8, 12)
        self.assertLess(alone.chance(SEGMENT, "A", "B"), 0.95)
        self.assertGreater(shared_chance([40, 40, 40]), 0.99)
        self.assertLess(shared_chance([40, -40, 40, -40]), shared_chance([40, 40, 40]) - 0.2)

    def test_expected_purchases_come_from_risk_band_and_trigger(self):
        history = pd.DataFrame({
            "risk_score": [0.95] * 30 + [0.15] * 30,
            "trigger_event": ["EXIT_INTENT"] * 30 + ["IDLE"] * 30,
            "converted": [0.0] * 30 + [1.0] * 30,
        })
        expected = expected_purchase(history)
        leaving = expected(pd.Series({"risk_score": 0.99, "trigger_event": "EXIT_INTENT"}))
        staying = expected(pd.Series({"risk_score": 0.1, "trigger_event": "IDLE"}))
        unseen = expected(pd.Series({"risk_score": 0.5, "trigger_event": "PAGE_VIEW"}))
        self.assertAlmostEqual(leaving, 10 / 50)
        self.assertAlmostEqual(staying, 40 / 50)
        self.assertAlmostEqual(unseen, 0.5)


class LearningTest(unittest.TestCase):
    def test_equal_actions_keep_the_rules_choice(self):
        result = learn(contexts(2000, saved_by_b=0.05), Comparisons(), np.random.default_rng(3), nothing_expected)
        self.assertLess(result["preferred_another_share"], 0.05)
        self.assertAlmostEqual(result["value_per_100"], 2.5, delta=0.3)

    def test_a_random_test_reveals_a_clearly_better_action(self):
        data = contexts(2000, saved_by_b=0.40)
        rng = np.random.default_rng(4)
        result = learn(data, random_test(Comparisons(), data, 1, rng, nothing_expected), rng, nothing_expected)
        self.assertGreater(result["preferred_another_share"], 0.95)
        self.assertGreater(result["value_per_100"], 18.0)
        self.assertGreater(result["switches_gain_per_100"], 15.0)
        self.assertEqual(result["wrong_switches_loss_per_100"], 0.0)


if __name__ == "__main__":
    unittest.main()
