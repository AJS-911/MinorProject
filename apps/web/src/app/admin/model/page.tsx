"use client";

import ConfusionMatrix from "@/components/admin/ConfusionMatrix";
import ModelMetricsTable from "@/components/admin/ModelMetricsTable";
import Panel from "@/components/admin/Panel";
import SiteModelsPanel from "@/components/admin/SiteModelsPanel";
import StatCard from "@/components/admin/StatCard";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { adminFetch } from "@/lib/adminAuth";
import { useAdminSite } from "@/lib/adminSite";
import type { ModelInfo } from "@/lib/adminTypes";
import { formatDateTime, formatPercent, formatPrice } from "@/lib/format";
import { useApi } from "@/lib/useApi";

export default function AdminModelPage() {
  const siteId = useAdminSite();
  const { data: info, loading, error, reload } = useApi<ModelInfo>(`/api/v1/admin/model?site=${siteId}`, { fetcher: adminFetch });

  if (loading) return <Loading />;
  if (error) return <ErrorMessage message={error} onRetry={reload} />;
  if (!info) return null;

  const active = info.versions.find((version) => version.is_active && version.site_id === "");
  const { policy } = info;
  const policyRows = [
    { label: "Risk bands (low / medium / high)", value: `${policy.risk_low_threshold} / ${policy.risk_medium_threshold} / ${policy.risk_high_threshold}` },
    { label: "Cooldown between interventions", value: `${policy.cooldown_seconds} seconds` },
    { label: "Maximum interventions per session", value: String(policy.max_interventions_per_session) },
    { label: "Minimum activity events before intervening", value: String(policy.min_events_for_intervention) },
    { label: "Holdout group", value: `${policy.holdout_percent}% of sessions` },
    { label: "Free shipping threshold", value: formatPrice(policy.free_shipping_threshold) },
  ];

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold">Model</h1>

      <SiteModelsPanel siteId={siteId} info={info} onChanged={reload} />

      <h2 className="pt-4 text-xl font-semibold">Base model (used by every site without its own model)</h2>

      {!active && (
        <p className="rounded-lg border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800">
          No ONNX model is being served. The API is using the rule-based fallback ({info.mode}).
        </p>
      )}

      {active && (
        <>
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <StatCard label="Active version" value={active.algorithm} hint={active.version} />
            <StatCard label="Trained at" value={formatDateTime(active.trained_at)} />
            <StatCard label="Training rows" value={active.training_rows} />
            <StatCard label="Serving mode" value={info.mode.startsWith("onnx") ? "ONNX Runtime" : "Fallback rules"} />
          </div>

          <Panel title="Model comparison">
            <ModelMetricsTable candidates={active.metrics.candidates} activeAlgorithm={active.algorithm} />
          </Panel>

          <div className="grid gap-6 lg:grid-cols-2">
            <Panel title="Confusion matrix (test split, threshold 0.5)">
              <ConfusionMatrix matrix={active.metrics.test.confusion_matrix} />
            </Panel>
            <Panel title="Feature importance">
              <ul className="space-y-1.5 text-sm">
                {active.metrics.feature_importance.slice(0, 12).map((item) => (
                  <li key={item.feature} className="flex items-center gap-3">
                    <span className="w-56 shrink-0 text-gray-600">{item.feature}</span>
                    <span
                      className="h-2 rounded bg-indigo-500"
                      style={{ width: `${(item.importance / active.metrics.feature_importance[0].importance) * 100}%` }}
                    />
                    <span className="text-xs text-gray-500">{formatPercent(item.importance)}</span>
                  </li>
                ))}
              </ul>
            </Panel>
          </div>

          <Panel title={`Model input features (${active.feature_names.length})`}>
            <div className="flex flex-wrap gap-2">
              {active.feature_names.map((name) => (
                <span key={name} className="rounded-md bg-gray-100 px-2 py-1 font-mono text-xs">
                  {name}
                </span>
              ))}
            </div>
          </Panel>
        </>
      )}

      <div className="grid gap-6 lg:grid-cols-2">
        <Panel title="Intervention policy settings">
          <dl className="divide-y divide-gray-100 text-sm">
            {policyRows.map((row) => (
              <div key={row.label} className="flex justify-between gap-4 py-2">
                <dt className="text-gray-500">{row.label}</dt>
                <dd className="font-medium">{row.value}</dd>
              </div>
            ))}
          </dl>
        </Panel>
        <Panel title="Version history">
          <ul className="divide-y divide-gray-100 text-sm">
            {info.versions.filter((version) => version.site_id === "").map((version) => (
              <li key={version.version} className="flex justify-between py-2">
                <span className="font-mono">{version.version}</span>
                <span className="text-gray-500">
                  {version.is_active ? "active" : `registered ${formatDateTime(version.registered_at)}`}
                </span>
              </li>
            ))}
          </ul>
        </Panel>
      </div>
    </div>
  );
}
