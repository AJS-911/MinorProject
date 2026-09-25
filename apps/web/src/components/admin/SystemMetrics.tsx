"use client";

import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { adminFetch } from "@/lib/adminAuth";
import type { MetricsSummary, Percentiles } from "@/lib/adminTypes";
import { formatPercent } from "@/lib/format";
import { useApi } from "@/lib/useApi";

function latencyText(percentiles: Percentiles) {
  return `${percentiles.p50} / ${percentiles.p95} / ${percentiles.p99} ms`;
}

export default function SystemMetrics() {
  const { data: metrics, loading, error, reload } = useApi<MetricsSummary>("/api/v1/admin/metrics", {
    fetcher: adminFetch,
    refreshMs: 5000,
  });

  if (loading) return <Loading />;
  if (error) return <ErrorMessage message={error} onRetry={reload} />;
  if (!metrics) return null;

  const rows = [
    { label: "Events API latency (p50 / p95 / p99)", value: latencyText(metrics.events_api_ms) },
    { label: "Inference latency (p50 / p95 / p99)", value: latencyText(metrics.inference_ms) },
    { label: "Database write latency (p50 / p95 / p99)", value: latencyText(metrics.db_write_ms) },
    { label: "Valkey cache hit rate", value: formatPercent(metrics.cache_hit_rate) },
    { label: "HTTP error rate (5xx)", value: formatPercent(metrics.error_rate) },
    { label: "Fallback prediction rate", value: formatPercent(metrics.fallback_rate) },
    { label: "Intervention rate (per prediction)", value: formatPercent(metrics.intervention_rate) },
    { label: "NATS pending messages", value: String(metrics.nats_pending) },
    {
      label: "Events received / duplicates / rejected",
      value: `${metrics.events_received} / ${metrics.events_duplicate} / ${metrics.events_rejected}`,
    },
    { label: "API uptime", value: `${Math.floor(metrics.uptime_seconds / 60)} min` },
  ];

  return (
    <dl className="divide-y divide-gray-100 text-sm">
      {rows.map((row) => (
        <div key={row.label} className="flex justify-between gap-4 py-2">
          <dt className="text-gray-500">{row.label}</dt>
          <dd className="font-medium">{row.value}</dd>
        </div>
      ))}
    </dl>
  );
}
