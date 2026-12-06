import random
import unittest

import numpy as np
import pandas as pd

from evaluation.policy_report import (
    NO_ACTION, action_estimates, action_value, estimate, greedy_policy, oracle, paired, reward_model, rule_following,
    rules_policy, simulation_effect, situation_ranking, with_values,
)


def logged_rows(count, seed=7):
    rng = random.Random(seed)
    rates = {"COUPON": 0.6, "REMINDER": 0.2}
    rows = []
    for _ in range(count):
        action = rng.choice(list(rates))
        rows.append({
            "segment": "cart/hesitating",
            "eligible": ["REMINDER", "COUPON"],
            "type": action,
            "propensity": 0.5,
            "converted": float(rng.random() < rates[action]),
        })
    return pd.DataFrame(rows)


def decision(persona, planned, action, eligible, priority="high", segment="cart/hesitating"):
    return {"persona": persona, "planned_outcome": planned, "priority": priority, "type": action, "eligible": eligible,
            "segment": segment, "holdout": False, "shown": action != NO_ACTION}


def sessions(effects, holdout=None):
    return pd.DataFrame({
        "number": range(1, len(effects) + 1),
        "effect": effects,
        "is_holdout": holdout or [False] * len(effects),
        "persona": ["cart_abandoner"] * len(effects),
        "planned_outcome": ["abandoned"] * len(effects),
    })


class OffPolicyTest(unittest.TestCase):
    def test_estimators_recover_the_value_of_a_fixed_policy(self):
        rows = logged_rows(20000)
        always_coupon = estimate(rows, lambda row: "COUPON", reward_model(rows))
        for name in ("ips", "snips", "dm", "dr"):
            self.assertAlmostEqual(always_coupon[name], 0.6, delta=0.02, msg=name)
        reminder_first = estimate(rows, rules_policy, reward_model(rows))
        self.assertAlmostEqual(reminder_first["snips"], 0.2, delta=0.02)

    def test_greedy_policy_picks_the_best_eligible_action(self):
        rows = logged_rows(2000)
        choose = greedy_policy(action_estimates(rows))
        self.assertEqual(choose({"segment": "cart/hesitating", "eligible": ["REMINDER", "COUPON"]}), "COUPON")
        self.assertEqual(choose({"segment": "cart/hesitating", "eligible": ["REMINDER"]}), "REMINDER")
        self.assertEqual(choose({"segment": "browse/direct", "eligible": ["SOCIAL_PROOF", "RECOMMENDATION"]}), "SOCIAL_PROOF")


class SimulationTruthTest(unittest.TestCase):
    def test_action_value_follows_the_simulated_shoppers(self):
        self.assertAlmostEqual(action_value("cart_abandoner", "abandoned", "high", "COUPON"), 0.60 * 0.40)
        self.assertAlmostEqual(action_value("focused_buyer", "converted", "high", "REMINDER"), -(1 - 0.20) * 0.05)
        self.assertEqual(action_value("focused_buyer", "converted", "medium", "REMINDER"), 0.0)
        self.assertEqual(action_value("focused_buyer", "converted", "high", NO_ACTION), 0.0)

    def test_oracle_compares_the_choice_with_the_best_per_situation_and_the_ideal(self):
        rows = with_values(pd.DataFrame([
            decision("cart_abandoner", "abandoned", "REMINDER", ["REMINDER", "COUPON", NO_ACTION]),
            decision("focused_buyer", "converted", "COUPON", ["REMINDER", "COUPON", NO_ACTION]),
        ]))
        result = oracle(rows, situation_ranking(rows))
        chosen = (0.35 * 0.12 - (1 - 0.20) * 0.05) / 2
        self.assertAlmostEqual(result["chosen_per_100"], round(100 * chosen, 2))
        self.assertAlmostEqual(result["best_per_situation_per_100"], round(100 * (0.24 - 0.8 * 0.05) / 2, 2))
        self.assertAlmostEqual(result["ideal_per_100"], 12.0)
        self.assertEqual(result["harmful_to_show_share"], 0.5)

    def test_rule_following_separates_exploring_from_preferring_another_action(self):
        eligible = ["REMINDER", "COUPON", NO_ACTION]
        rows = pd.DataFrame({
            "eligible": [eligible] * 4,
            "type": ["REMINDER", "COUPON", "COUPON", NO_ACTION],
            "propensity": [0.967, 0.017, 0.967, 0.017],
        })
        self.assertEqual(rule_following(rows), {"follows_rules_share": 0.25, "preferred_other_share": 0.25})

    def test_simulation_effect_counts_saved_and_lost_treated_sessions(self):
        effect = simulation_effect(sessions([1, 0, 0, -1, 1], holdout=[False, False, False, False, True]))
        self.assertEqual((effect["added_per_100"], effect["lost_per_100"], effect["net_per_100"]), (25.0, 25.0, 0.0))

    def test_paired_comparison_uses_the_same_shoppers(self):
        first, second = sessions([1, 1, 0, 0] * 50), sessions([0, 1, 0, -1] * 50)
        result = paired(first, second, np.random.default_rng(1))
        self.assertEqual(result["same_shoppers"], 1.0)
        self.assertEqual(result["net_difference_per_100"], 50.0)
        self.assertLess(result["ci95"][0], 50.0)
        self.assertGreater(result["ci95"][0], 30.0)


if __name__ == "__main__":
    unittest.main()
