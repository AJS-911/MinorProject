package metrics

import (
	"sync/atomic"
	"time"
)

const trackerSize = 2000

var (
	EventsAPILatency = NewLatencyTracker(trackerSize)
	InferenceLatency = NewLatencyTracker(trackerSize)
	DBWriteLatency   = NewLatencyTracker(trackerSize)

	HTTPRequests        atomic.Int64
	HTTPErrors          atomic.Int64
	EventsReceived      atomic.Int64
	EventsDuplicate     atomic.Int64
	EventsRejected      atomic.Int64
	CacheHits           atomic.Int64
	CacheMisses         atomic.Int64
	Predictions         atomic.Int64
	FallbackPredictions atomic.Int64
	Interventions       atomic.Int64
	NATSPublishErrors   atomic.Int64
	DBWriteErrors       atomic.Int64

	startedAt       = time.Now()
	pendingMessages = func() int { return 0 }
)

type Summary struct {
	UptimeSeconds       float64     `json:"uptime_seconds"`
	EventsAPIMs         Percentiles `json:"events_api_ms"`
	InferenceMs         Percentiles `json:"inference_ms"`
	DBWriteMs           Percentiles `json:"db_write_ms"`
	HTTPRequests        int64       `json:"http_requests"`
	HTTPErrors          int64       `json:"http_errors"`
	EventsReceived      int64       `json:"events_received"`
	EventsDuplicate     int64       `json:"events_duplicate"`
	EventsRejected      int64       `json:"events_rejected"`
	CacheHits           int64       `json:"cache_hits"`
	CacheMisses         int64       `json:"cache_misses"`
	Predictions         int64       `json:"predictions"`
	FallbackPredictions int64       `json:"fallback_predictions"`
	Interventions       int64       `json:"interventions"`
	NATSPublishErrors   int64       `json:"nats_publish_errors"`
	DBWriteErrors       int64       `json:"db_write_errors"`
	CacheHitRate        float64     `json:"cache_hit_rate"`
	ErrorRate           float64     `json:"error_rate"`
	FallbackRate        float64     `json:"fallback_rate"`
	InterventionRate    float64     `json:"intervention_rate"`
	NATSPending         int         `json:"nats_pending"`
}

func SetPendingFunc(count func() int) {
	pendingMessages = count
}

func Snapshot() Summary {
	summary := Summary{
		UptimeSeconds:       roundTo(time.Since(startedAt).Seconds(), 0),
		EventsAPIMs:         EventsAPILatency.Percentiles(),
		InferenceMs:         InferenceLatency.Percentiles(),
		DBWriteMs:           DBWriteLatency.Percentiles(),
		HTTPRequests:        HTTPRequests.Load(),
		HTTPErrors:          HTTPErrors.Load(),
		EventsReceived:      EventsReceived.Load(),
		EventsDuplicate:     EventsDuplicate.Load(),
		EventsRejected:      EventsRejected.Load(),
		CacheHits:           CacheHits.Load(),
		CacheMisses:         CacheMisses.Load(),
		Predictions:         Predictions.Load(),
		FallbackPredictions: FallbackPredictions.Load(),
		Interventions:       Interventions.Load(),
		NATSPublishErrors:   NATSPublishErrors.Load(),
		DBWriteErrors:       DBWriteErrors.Load(),
		NATSPending:         pendingMessages(),
	}

	summary.CacheHitRate = ratio(summary.CacheHits, summary.CacheHits+summary.CacheMisses)
	summary.ErrorRate = ratio(summary.HTTPErrors, summary.HTTPRequests)
	summary.FallbackRate = ratio(summary.FallbackPredictions, summary.Predictions)
	summary.InterventionRate = ratio(summary.Interventions, summary.Predictions)
	return summary
}

func ratio(part, total int64) float64 {
	if total == 0 {
		return 0
	}
	return roundTo(float64(part)/float64(total), 4)
}
