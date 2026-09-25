package metrics

import (
	"math"
	"slices"
	"sync"
	"time"
)

type Percentiles struct {
	P50 float64 `json:"p50"`
	P95 float64 `json:"p95"`
	P99 float64 `json:"p99"`
}

type LatencyTracker struct {
	mu      sync.Mutex
	samples []float64
	next    int
	full    bool
}

func NewLatencyTracker(size int) *LatencyTracker {
	return &LatencyTracker{samples: make([]float64, size)}
}

func (t *LatencyTracker) Add(milliseconds float64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.samples[t.next] = milliseconds
	t.next = (t.next + 1) % len(t.samples)
	if t.next == 0 {
		t.full = true
	}
}

func (t *LatencyTracker) Percentiles() Percentiles {
	t.mu.Lock()
	count := t.next
	if t.full {
		count = len(t.samples)
	}
	sorted := slices.Clone(t.samples[:count])
	t.mu.Unlock()

	if len(sorted) == 0 {
		return Percentiles{}
	}
	slices.Sort(sorted)
	return Percentiles{
		P50: percentile(sorted, 50),
		P95: percentile(sorted, 95),
		P99: percentile(sorted, 99),
	}
}

func percentile(sorted []float64, p float64) float64 {
	index := int(math.Ceil(p/100*float64(len(sorted)))) - 1
	return roundTo(sorted[max(index, 0)], 3)
}

func Since(start time.Time) float64 {
	return float64(time.Since(start).Microseconds()) / 1000
}

func roundTo(value float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(value*factor) / factor
}
