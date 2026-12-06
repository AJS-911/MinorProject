"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import EventTimeline from "@/components/admin/EventTimeline";
import Panel from "@/components/admin/Panel";
import RiskTimeline from "@/components/admin/RiskTimeline";
import StatCard from "@/components/admin/StatCard";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { adminFetch } from "@/lib/adminAuth";
import type { InterventionRecord, LiveSession, SessionDetail } from "@/lib/adminTypes";
import { NO_ACTION, actionLabel } from "@/lib/actions";
import { formatDateTime, formatPrice } from "@/lib/format";
import { useApi } from "@/lib/useApi";

const channelNames: Record<string, string> = {
  host: "shown by the store page",
  popup: "MIRA popup",
  none: "nothing shown, to learn",
};

function outcomeText(intervention: InterventionRecord) {
  if (intervention.holdout) return "held out (not shown)";
  if (intervention.type === NO_ACTION) return "nothing shown";
  if (intervention.clicked) return "clicked";
  if (intervention.dismissed) return "dismissed";
  if (intervention.shown) return "shown";
  return "sent";
}

export default function AdminSessionDetailPage() {
  const { id } = useParams<{ id: string }>();
  const sessionPath = `/api/v1/admin/sessions/${encodeURIComponent(id)}`;
  const { data: detail, loading, error, reload } = useApi<SessionDetail>(sessionPath, {
    fetcher: adminFetch,
    refreshMs: 10000,
  });

  if (loading) return <Loading />;
  if (error) return <ErrorMessage message={error} onRetry={reload} />;
  if (!detail) return null;

  const { session } = detail;

  return (
    <div className="space-y-6">
      <div>
        <Link href="/admin/sessions" className="text-sm text-indigo-600 hover:underline">
          ← All sessions
        </Link>
        <h1 className="mt-2 font-mono text-xl font-bold">{session.session_id}</h1>
        <p className="text-sm text-gray-500">
          Site {session.site_id} · anonymous user {session.anonymous_user_id}
          {session.is_holdout && " · holdout group"}
        </p>
      </div>

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <StatCard label="Status" value={session.status} />
        <StatCard label="Started" value={formatDateTime(session.started_at)} />
        <StatCard label="Events" value={session.total_events} />
        <StatCard label="Cart value" value={formatPrice(session.cart_value)} />
      </div>

      <Panel title="Risk over time">
        <RiskTimeline predictions={detail.predictions} policy={detail.policy} />
      </Panel>

      <div className="grid gap-6 lg:grid-cols-3">
        <div className="lg:col-span-2">
          <Panel title="Event timeline">
            <EventTimeline events={detail.events} />
          </Panel>
        </div>
        <Panel title="Live state">
          <LivePanel sessionId={session.session_id} />
        </Panel>
      </div>

      <Panel title="Interventions">
        {detail.interventions.length === 0 ? (
          <p className="text-sm text-gray-500">No interventions were decided for this session.</p>
        ) : (
          <table className="w-full text-left text-sm">
            <thead className="text-gray-500">
              <tr>
                <th className="py-2 pr-4 font-medium">Time</th>
                <th className="py-2 pr-4 font-medium">Action</th>
                <th className="py-2 pr-4 font-medium">Priority</th>
                <th className="py-2 pr-4 font-medium">Reason</th>
                <th className="py-2 pr-4 font-medium">Risk</th>
                <th className="py-2 pr-4 font-medium">Chosen by</th>
                <th className="py-2 pr-4 font-medium">Outcome</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {detail.interventions.map((intervention) => (
                <tr key={intervention.intervention_id} className="align-top">
                  <td className="py-2 pr-4">{formatDateTime(intervention.created_at)}</td>
                  <td className="py-2 pr-4">
                    {actionLabel(intervention.type)}
                    <span className="block text-xs text-gray-400">
                      {channelNames[intervention.channel] ?? intervention.channel}
                      {intervention.coupon_code && ` · ${intervention.coupon_code}${intervention.coupon_redeemed ? " (used)" : ""}`}
                    </span>
                  </td>
                  <td className="py-2 pr-4">{intervention.priority}</td>
                  <td className="py-2 pr-4">
                    {intervention.reason}
                    {intervention.trigger_event && <span className="block text-xs text-gray-400">after {intervention.trigger_event}</span>}
                  </td>
                  <td className="py-2 pr-4">{intervention.risk_score.toFixed(2)}</td>
                  <td className="py-2 pr-4">
                    {intervention.selection || "rules"}
                    <span className="block text-xs text-gray-400" title={intervention.eligible.join(", ")}>
                      p = {intervention.propensity.toFixed(2)} of {intervention.eligible.length} options
                    </span>
                  </td>
                  <td className="py-2 pr-4">{outcomeText(intervention)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Panel>
    </div>
  );
}

function LivePanel({ sessionId }: { sessionId: string }) {
  const { data: live, error } = useApi<LiveSession>(`/api/v1/admin/sessions/${sessionId}/live`, {
    fetcher: adminFetch,
    refreshMs: 5000,
  });

  if (error) {
    return <p className="text-sm text-gray-500">This session is no longer active ({error}).</p>;
  }
  if (!live) {
    return <Loading />;
  }

  return (
    <div className="text-sm">
      <p>
        Current risk: <span className="font-semibold">{live.state.risk_score.toFixed(2)}</span>
      </p>
      <p className="text-gray-500">Model {live.state.model_version || "not scored yet"}</p>
      <p className="text-gray-500">Interventions so far: {live.state.intervention_count}</p>
      <dl className="mt-3 max-h-72 divide-y divide-gray-100 overflow-y-auto">
        {Object.entries(live.features).map(([name, value]) => (
          <div key={name} className="flex justify-between py-1">
            <dt className="text-gray-500">{name}</dt>
            <dd>{Number.isInteger(value) ? value : value.toFixed(2)}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}
