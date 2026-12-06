import random
import unittest

import pandas as pd

from evaluation.policy_report import action_estimates, best_action_share, estimate, greedy_policy, reward_model, rules_policy


def logged_rows(count, seed=7):
    rng = random.Random(seed)
    rates = {"COUPON": 0.6, "REMINDER": 0.2}
    rows = []
    for _ in range(count):
        action = rng.choice(list(rates))
        rows.append({
            "segment": "cart/high",
            "eligible": ["REMINDER", "COUPON"],
            "type": action,
            "propensity": 0.5,
            "converted": float(rng.random() < rates[action]),
        })
    return pd.DataFrame(rows)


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
        self.assertEqual(choose({"segment": "cart/high", "eligible": ["REMINDER", "COUPON"]}), "COUPON")
        self.assertEqual(choose({"segment": "cart/high", "eligible": ["REMINDER"]}), "REMINDER")
        self.assertEqual(choose({"segment": "browse/low", "eligible": ["SOCIAL_PROOF", "RECOMMENDATION"]}), "SOCIAL_PROOF")

    def test_best_action_share_counts_only_decisions_where_the_best_was_offered(self):
        part = pd.DataFrame([
            {"segment": "cart/high", "eligible": ["COUPON", "REMINDER"], "type": "COUPON"},
            {"segment": "cart/high", "eligible": ["COUPON", "REMINDER"], "type": "REMINDER"},
            {"segment": "cart/high", "eligible": ["REMINDER"], "type": "REMINDER"},
            {"segment": "browse/low", "eligible": ["RECOMMENDATION"], "type": "RECOMMENDATION"},
        ])
        self.assertEqual(best_action_share(part, {"cart/high": "COUPON"}), 0.5)
        self.assertIsNone(best_action_share(part, {"checkout/high": "HELP_CHAT"}))


if __name__ == "__main__":
    unittest.main()
