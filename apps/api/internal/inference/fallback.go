package inference

import "math"

const FallbackVersion = "rules-v1"

func fallbackScore(values map[string]float64) float64 {
	score := 0.20

	if values["idle_count"] >= 1 {
		score += 0.20
	}
	if values["time_since_last_activity_sec"] >= 60 {
		score += 0.15
	}
	if values["checkout_exits"] >= 1 {
		score += 0.20
	}
	if values["cart_removals"] >= 1 {
		score += 0.10
	}
	if values["checkout_duration_sec"] >= 120 {
		score += 0.10
	}
	if values["session_stage"] == 0 && values["session_duration_sec"] >= 120 {
		score += 0.10
	}

	return math.Min(math.Max(score, 0.05), 0.95)
}
