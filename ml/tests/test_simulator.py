import random
import unittest

from simulator.personas import IDLE_THRESHOLD_SECONDS, load_real_gaps, plan_session

PRODUCTS = [
    {"product_id": str(number), "category": ["books", "shoes", "kitchen"][number % 3], "price": 300 + 50 * number,
     "stock": 0 if number == 4 else 20}
    for number in range(1, 13)
]


def summary(persona, will_buy, journey):
    return persona, will_buy, [(event["event_type"], event["timestamp"], event["product_id"]) for event in journey.events]


def duration(journey):
    return (journey.events[-1]["timestamp"] - journey.events[0]["timestamp"]).total_seconds()


class SimulatorTest(unittest.TestCase):
    def test_the_same_seed_gives_the_same_shoppers_whatever_they_meet(self):
        first, second = random.Random(5), random.Random(5)
        for number in range(1, 40):
            planned = plan_session(PRODUCTS, first)
            again = plan_session(PRODUCTS, second)
            self.assertEqual(summary(*planned), summary(*again))
            journey = again[2]
            journey.rng = random.Random(f"5-{number}")
            if journey.events[-1]["event_type"] == "SESSION_END":
                journey.buy_instead_of_leaving()

    def test_real_timing_adds_pauses_and_longer_sessions(self):
        real_gaps = load_real_gaps()
        simple = [plan_session(PRODUCTS, random.Random(seed))[2] for seed in range(300)]
        real = [plan_session(PRODUCTS, random.Random(seed), real_gaps)[2] for seed in range(300)]

        def idle_periods(journeys):
            return sum(event["event_type"] == "IDLE" for journey in journeys for event in journey.events) / len(journeys)

        self.assertGreater(idle_periods(real), 2 * idle_periods(simple))
        self.assertGreater(sorted(map(duration, real))[150], 1.5 * sorted(map(duration, simple))[150])

    def test_real_gaps_respect_the_minimum(self):
        journey = plan_session(PRODUCTS, random.Random(1), load_real_gaps())[2]
        for minimum in (0, 3, IDLE_THRESHOLD_SECONDS + 1, 60, 5000):
            for _ in range(200):
                self.assertGreaterEqual(journey.real_gap(minimum), minimum)


if __name__ == "__main__":
    unittest.main()
