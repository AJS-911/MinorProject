package metrics

import (
	"net/http"
	"sync/atomic"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type counterInfo struct {
	name  string
	help  string
	value *atomic.Int64
}

type latencyInfo struct {
	name    string
	help    string
	tracker *LatencyTracker
}

func Handler() http.Handler {
	registry := prometheus.NewRegistry()

	counters := []counterInfo{
		{"mira_http_requests_total", "HTTP requests handled by the API", &HTTPRequests},
		{"mira_http_errors_total", "HTTP responses with a 5xx status", &HTTPErrors},
		{"mira_events_received_total", "New events accepted by the ingestion endpoint", &EventsReceived},
		{"mira_events_duplicate_total", "Events ignored because their id was already processed", &EventsDuplicate},
		{"mira_events_rejected_total", "Events rejected by validation", &EventsRejected},
		{"mira_cache_hits_total", "Session states found in Valkey", &CacheHits},
		{"mira_cache_misses_total", "Session states rebuilt from PostgreSQL", &CacheMisses},
		{"mira_predictions_total", "Risk predictions made", &Predictions},
		{"mira_fallback_predictions_total", "Risk predictions made by the rule-based fallback", &FallbackPredictions},
		{"mira_interventions_total", "Intervention decisions including holdout", &Interventions},
		{"mira_nats_publish_errors_total", "Messages that could not be published to NATS", &NATSPublishErrors},
		{"mira_db_write_errors_total", "Database writes that failed after all retries", &DBWriteErrors},
	}
	for _, counter := range counters {
		registry.MustRegister(prometheus.NewCounterFunc(
			prometheus.CounterOpts{Name: counter.name, Help: counter.help},
			func() float64 { return float64(counter.value.Load()) },
		))
	}

	latencies := []latencyInfo{
		{"mira_events_api_latency_ms", "Latency of POST /api/v1/events in milliseconds", EventsAPILatency},
		{"mira_inference_latency_ms", "Latency of risk predictions in milliseconds", InferenceLatency},
		{"mira_db_write_latency_ms", "Latency of persistence worker writes in milliseconds", DBWriteLatency},
	}
	for _, latency := range latencies {
		registerPercentiles(registry, latency)
	}

	registry.MustRegister(prometheus.NewGaugeFunc(
		prometheus.GaugeOpts{Name: "mira_nats_pending_messages", Help: "Messages waiting in the persistence worker subscriptions"},
		func() float64 { return float64(pendingMessages()) },
	))

	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}

func registerPercentiles(registry *prometheus.Registry, latency latencyInfo) {
	quantiles := map[string]func(Percentiles) float64{
		"0.5":  func(p Percentiles) float64 { return p.P50 },
		"0.95": func(p Percentiles) float64 { return p.P95 },
		"0.99": func(p Percentiles) float64 { return p.P99 },
	}
	for quantile, pick := range quantiles {
		registry.MustRegister(prometheus.NewGaugeFunc(
			prometheus.GaugeOpts{
				Name:        latency.name,
				Help:        latency.help,
				ConstLabels: prometheus.Labels{"quantile": quantile},
			},
			func() float64 { return pick(latency.tracker.Percentiles()) },
		))
	}
}
