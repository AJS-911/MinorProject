package inference

import (
	"math"
	"testing"
)

func TestFallbackScore(t *testing.T) {
	tests := []struct {
		name   string
		values map[string]float64
		want   float64
	}{
		{"calm browsing session", map[string]float64{"session_stage": 1, "session_duration_sec": 60}, 0.20},
		{"idle shopper", map[string]float64{"idle_count": 1, "time_since_last_activity_sec": 90, "session_stage": 2}, 0.55},
		{"left checkout after removing items", map[string]float64{"checkout_exits": 1, "cart_removals": 2, "checkout_duration_sec": 200, "session_stage": 3}, 0.60},
		{"long session with no product views", map[string]float64{"session_stage": 0, "session_duration_sec": 300}, 0.30},
		{"everything bad at once", map[string]float64{
			"idle_count": 3, "time_since_last_activity_sec": 300, "checkout_exits": 2,
			"cart_removals": 1, "checkout_duration_sec": 500, "session_stage": 3,
		}, 0.95},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fallbackScore(tt.values); math.Abs(got-tt.want) > 1e-9 {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFallbackScoreStaysInRange(t *testing.T) {
	score := fallbackScore(map[string]float64{})
	if score < 0.05 || score > 0.95 {
		t.Fatalf("score %v is outside [0.05, 0.95]", score)
	}
}
