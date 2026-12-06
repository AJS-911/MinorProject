"use client";

import Link from "next/link";
import { useState } from "react";
import Panel from "@/components/admin/Panel";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { NO_ACTION, actionLabel } from "@/lib/actions";
import { adminFetch, adminSend } from "@/lib/adminAuth";
import { useAdminSite } from "@/lib/adminSite";
import type { ActionOutcome, LearningReport, SegmentBaseline } from "@/lib/adminTypes";
import { formatDateTime, formatPercent } from "@/lib/format";
import { useApi } from "@/lib/useApi";

const selectionNames = {
  rules: "fixed rules",
  random: "a random test",
  bandit: "learning (Thompson sampling)",
};

const stageNames: Record<string, string> = {
  browse: "Browsing, no cart",
  cart: "Items in cart",
  checkout: "At checkout",
};

const behaviourNames: Record<string, string> = {
  comparing: "comparing products",
  hesitating: "hesitating",
  direct: "going straight ahead",
};

function segmentName(segment: string) {
  const [stage, detail] = segment.split("/");
  return `${stageNames[stage] ?? stage}, ${behaviourNames[detail] ?? `${detail} risk`}`;
}

function share(part: number, total: number) {
  return total === 0 ? 0 : part / total;
}

function groupBySegment(actions: ActionOutcome[]) {
  const groups = new Map<string, ActionOutcome[]>();
  for (const action of actions) {
    groups.set(action.segment, [...(groups.get(action.segment) ?? []), action]);
  }
  return groups;
}

export default function AdminLearningPage() {
  const siteId = useAdminSite();
  const { data: report, loading, error, reload } = useApi<LearningReport>(`/api/v1/admin/sites/${siteId}/learning`, {
    fetcher: adminFetch,
    refreshMs: 15000,
  });
  const [restartError, setRestartError] = useState("");

  async function restart() {
    try {
      await adminSend("POST", `/api/v1/admin/sites/${siteId}/learning/restart`);
      setRestartError("");
      reload();
    } catch (err) {
      setRestartError(err instanceof Error ? err.message : "Could not restart learning");
    }
  }

  if (loading) return <Loading />;
  if (error) return <ErrorMessage message={error} onRetry={reload} />;
  if (!report) return null;

  const segments = groupBySegment(report.actions);
  const baselines = new Map(report.baselines.map((baseline) => [baseline.segment, baseline]));

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold">Which interventions work</h1>
        <p className="text-sm text-gray-500">
          This site chooses actions with {selectionNames[report.selection]}.{" "}
          <Link href="/admin/settings" className="text-indigo-600 hover:underline">
            Change it in Settings
          </Link>
          . Finished sessions since {formatDateTime(report.since)}.
        </p>
        <button onClick={restart} className="mt-3 rounded-md border border-gray-300 bg-white px-3 py-1.5 text-sm hover:bg-gray-50">
          Start learning again from now
        </button>
        {restartError && <p className="mt-2 text-sm text-red-600">{restartError}</p>}
      </div>

      <div className="space-y-2 rounded-lg border border-gray-200 bg-white p-4 text-sm text-gray-600">
        <p>
          A situation is where the shopper is and how they act: <strong>comparing</strong> means 6 or more product views
          or 2 searches, <strong>hesitating</strong> means a pause, a removed item or a checkout they left, and{" "}
          <strong>going straight ahead</strong> means neither.
        </p>
        <p>
          <strong>Bought after</strong> is the share of shown interventions whose session ended with a purchase. For{" "}
          <strong>Show nothing</strong> it is the share after a decision to show nothing. <strong>Holdout</strong> is the
          same share for decisions that were logged but not shown, in the same situation. The difference estimates what
          the action added.
        </p>
        <p>
          The learning mode chooses with the <strong>expected rate</strong>: this situation&apos;s results, starting from
          the action&apos;s rate across all situations, which counts as up to 10 decisions. The logged probability p lets
          the evaluation scripts replay other policies on this data.
        </p>
      </div>

      {segments.size === 0 && (
        <Panel title="No data yet">
          <p className="text-sm text-gray-500">No finished sessions with shown interventions on this site yet.</p>
        </Panel>
      )}

      {[...segments.entries()].map(([segment, actions]) => (
        <Panel key={segment} title={segmentName(segment)}>
          <SegmentTable actions={actions} baseline={baselines.get(segment)} />
        </Panel>
      ))}
    </div>
  );
}

function SegmentTable({ actions, baseline }: { actions: ActionOutcome[]; baseline?: SegmentBaseline }) {
  const holdoutRate = baseline && baseline.decisions > 0 ? share(baseline.converted, baseline.decisions) : null;

  return (
    <div className="overflow-x-auto">
      <p className="mb-3 text-sm text-gray-500">
        Holdout:{" "}
        {holdoutRate === null
          ? "no holdout decisions yet"
          : `${formatPercent(holdoutRate)} bought (${baseline?.converted} of ${baseline?.decisions})`}
      </p>
      <table className="w-full text-left text-sm">
        <thead className="text-gray-500">
          <tr>
            <th className="py-2 pr-4 font-medium">Action</th>
            <th className="py-2 pr-4 font-medium">Shown</th>
            <th className="py-2 pr-4 font-medium">Clicked</th>
            <th className="py-2 pr-4 font-medium">Bought after</th>
            <th className="py-2 pr-4 font-medium">vs holdout</th>
            <th className="py-2 pr-4 font-medium">Expected rate</th>
            <th className="py-2 pr-4 font-medium">Average p</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {actions.map((action) => {
            const rate = share(action.converted, action.shown);
            const lift = holdoutRate === null || action.shown === 0 ? null : rate - holdoutRate;
            return (
              <tr key={action.type}>
                <td className="py-2 pr-4 font-medium">{actionLabel(action.type)}</td>
                <td className="py-2 pr-4">{action.shown}</td>
                <td className="py-2 pr-4">{action.type === NO_ACTION ? "-" : formatPercent(share(action.clicked, action.shown))}</td>
                <td className="py-2 pr-4">{formatPercent(rate)}</td>
                <td className={`py-2 pr-4 ${lift === null ? "text-gray-400" : lift >= 0 ? "text-green-700" : "text-red-600"}`}>
                  {lift === null ? "-" : `${lift >= 0 ? "+" : ""}${(lift * 100).toFixed(1)} pts`}
                </td>
                <td className="py-2 pr-4">{formatPercent(action.expected_rate)}</td>
                <td className="py-2 pr-4">{action.avg_propensity.toFixed(2)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
