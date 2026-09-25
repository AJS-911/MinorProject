package metrics

import "testing"

func TestPercentilesOfEmptyTracker(t *testing.T) {
	if got := NewLatencyTracker(10).Percentiles(); got != (Percentiles{}) {
		t.Fatalf("expected zeros, got %+v", got)
	}
}

func TestPercentiles(t *testing.T) {
	tracker := NewLatencyTracker(100)
	for value := 100; value >= 1; value-- {
		tracker.Add(float64(value))
	}

	got := tracker.Percentiles()
	if got.P50 != 50 || got.P95 != 95 || got.P99 != 99 {
		t.Fatalf("unexpected percentiles %+v", got)
	}
}

func TestTrackerKeepsOnlyRecentSamples(t *testing.T) {
	tracker := NewLatencyTracker(3)
	for _, value := range []float64{500, 400, 1, 2, 3} {
		tracker.Add(value)
	}

	if got := tracker.Percentiles(); got.P99 != 3 {
		t.Fatalf("old samples should be overwritten, got %+v", got)
	}
}

func TestRatioHandlesZeroTotal(t *testing.T) {
	if ratio(5, 0) != 0 || ratio(1, 4) != 0.25 {
		t.Fatal("ratio should be 0 for an empty total and a fraction otherwise")
	}
}
