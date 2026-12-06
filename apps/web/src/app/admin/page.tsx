"use client";

import { useState } from "react";
import InterventionChart from "@/components/admin/InterventionChart";
import Panel from "@/components/admin/Panel";
import RangeSelect from "@/components/admin/RangeSelect";
import RiskHistogram from "@/components/admin/RiskHistogram";
import SessionTable from "@/components/admin/SessionTable";
import StatCard from "@/components/admin/StatCard";
import SystemMetrics from "@/components/admin/SystemMetrics";
import TreatmentComparison from "@/components/admin/TreatmentComparison";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { adminFetch } from "@/lib/adminAuth";
import { useAdminSite } from "@/lib/adminSite";
import type { Overview, SessionPage, TimeRange } from "@/lib/adminTypes";
import { formatPercent } from "@/lib/format";
import { useApi } from "@/lib/useApi";

function shareOf(part: number, total: number) {
  return formatPercent(total === 0 ? 0 : part / total);
}

export default function AdminOverviewPage() {
  const siteId = useAdminSite();
  const [range, setRange] = useState<TimeRange>("24h");
  const { data: overview, loading, error, reload } = useApi<Overview>(`/api/v1/admin/overview?range=${range}&site=${siteId}`, {
    fetcher: adminFetch,
    refreshMs: 10000,
  });
  const recentSessions = useApi<SessionPage>(`/api/v1/admin/sessions?limit=8&site=${siteId}`, {
    fetcher: adminFetch,
    refreshMs: 10000,
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">Overview</h1>
          {overview && (
            <p className="text-sm text-gray-500">
              Serving model: {overview.active_model ? overview.active_model.version : "rule-based fallback"}
            </p>
          )}
        </div>
        <RangeSelect value={range} onChange={setRange} />
      </div>

      {loading && <Loading />}
      {error && <ErrorMessage message={error} onRetry={reload} />}

      {overview && (
        <>
          <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
            <StatCard label="Active sessions" value={overview.active_sessions} hint="seen in the session timeout window" />
            <StatCard label="Events per second" value={overview.events_per_second.toFixed(2)} hint="last 60 seconds" />
            <StatCard label="Sessions started" value={overview.sessions_started} />
            <StatCard
              label="Conversion rate"
              value={formatPercent(overview.conversion_rate)}
              hint={`${overview.converted} converted, ${overview.abandoned} abandoned`}
            />
            <StatCard label="Abandonment rate" value={formatPercent(overview.abandonment_rate)} />
            <StatCard
              label="Interventions shown"
              value={overview.intervention_totals.shown}
              hint={`${overview.intervention_totals.holdout} more held out`}
            />
            <StatCard
              label="Click rate"
              value={shareOf(overview.intervention_totals.clicked, overview.intervention_totals.shown)}
            />
            <StatCard
              label="Dismiss rate"
              value={shareOf(overview.intervention_totals.dismissed, overview.intervention_totals.shown)}
            />
          </div>

          <div className="grid gap-6 lg:grid-cols-2">
            <Panel title="Risk score distribution">
              <RiskHistogram buckets={overview.risk_distribution} />
            </Panel>
            <Panel title="Interventions by type">
              <InterventionChart stats={overview.interventions_by_type} />
            </Panel>
          </div>

          <div className="grid gap-6 lg:grid-cols-2">
            <Panel title="Did interventions help? (treated vs holdout)">
              <TreatmentComparison groups={overview.treatment_groups} />
            </Panel>
            <Panel title="System metrics (live)">
              <SystemMetrics />
            </Panel>
          </div>
        </>
      )}

      <Panel title="Recent sessions">
        {recentSessions.loading && <Loading />}
        {recentSessions.error && <ErrorMessage message={recentSessions.error} onRetry={recentSessions.reload} />}
        {recentSessions.data && <SessionTable sessions={recentSessions.data.items} />}
      </Panel>
    </div>
  );
}
