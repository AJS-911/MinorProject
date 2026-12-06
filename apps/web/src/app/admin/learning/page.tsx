"use client";

import Link from "next/link";
import { useState } from "react";
import Panel from "@/components/admin/Panel";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { NO_ACTION, actionLabel } from "@/lib/actions";
import { adminFetch, adminSend } from "@/lib/adminAuth";
import { useAdminSite } from "@/lib/adminSite";
import type { ActionOutcome, LearningReport, SegmentBaseline, Situation } from "@/lib/adminTypes";
import { formatDateTime, formatPercent } from "@/lib/format";
import { useApi } from "@/lib/useApi";

const selectionNames = {
  rules: "fixed rules",
  random: "a random test",
  bandit: "learning that starts from your rules",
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

function groupBySegment<T extends { segment: string }>(items: T[]) {
  const groups = new Map<string, T[]>();
  for (const item of items) {
    groups.set(item.segment, [...(groups.get(item.segment) ?? []), item]);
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
  const situations = groupBySegment(report.situations);
  const baselines = new Map(report.baselines.map((baseline) => [baseline.segment, baseline]));
  const segmentNames = [...new Set([...segments.keys(), ...situations.keys()])].sort();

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
          The learning mode starts from your rules. In each situation it compares every other action with the one your
          rules pick, using every decision in that situation where both could have been shown, and weights each decision
          by 1/p so the comparison stays fair (a random test, the main choices and the tries are weighted separately, then
          pooled). Each purchase counts against what was <strong>expected</strong>: the purchase rate of shoppers with the
          same risk score band and the same trigger, so shoppers who would have bought anyway add less noise. Until there
          is evidence, both actions count as selling equally well, worth 10 decisions each.
        </p>
        <p>
          It switches only when an action is at least 95% likely to sell more, and the bar rises with the number of
          actions it compares (99% for five). In 5% of decisions it tries another action at random so it keeps learning.
          The comparisons use finished sessions since learning started and are updated every 30 seconds. The logged
          probability p also lets the evaluation scripts replay other policies on this data.
        </p>
      </div>

      {segmentNames.length === 0 && (
        <Panel title="No data yet">
          <p className="text-sm text-gray-500">No finished sessions with shown interventions on this site yet.</p>
        </Panel>
      )}

      {segmentNames.map((segment) => {
        const actions = segments.get(segment);
        return (
          <Panel key={segment} title={segmentName(segment)}>
            {actions && <SegmentTable actions={actions} baseline={baselines.get(segment)} />}
            {situations.get(segment)?.map((situation) => <SituationChoice key={situation.rules} situation={situation} />)}
          </Panel>
        );
      })}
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
                <td className="py-2 pr-4">{action.avg_propensity.toFixed(2)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function SituationChoice({ situation }: { situation: Situation }) {
  const switched = situation.preferred !== situation.rules;
  const compared = [...situation.alternatives].sort((a, b) => b.chance - a.chance);

  return (
    <div className="mt-6 overflow-x-auto border-t border-gray-100 pt-4">
      <p className="text-sm">
        When your rules pick <strong>{actionLabel(situation.rules)}</strong>, the learning mode shows{" "}
        {switched ? (
          <>
            <strong>{actionLabel(situation.preferred)}</strong> instead: it clearly sold more to the same kind of shoppers.
          </>
        ) : (
          "the same action: no other action has clearly sold more yet."
        )}
      </p>
      <table className="mt-2 w-full text-left text-sm">
        <thead className="text-gray-500">
          <tr>
            <th className="py-2 pr-4 font-medium">Compared with</th>
            <th className="py-2 pr-4 font-medium">Decisions</th>
            <th className="py-2 pr-4 font-medium">Bought after (expected)</th>
            <th className="py-2 pr-4 font-medium">Rules&apos; choice, same situation (expected)</th>
            <th className="py-2 pr-4 font-medium">Estimated gain</th>
            <th className="py-2 pr-4 font-medium">Chance it sells more</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {compared.map((option) => (
            <tr key={option.type} className={option.type === situation.preferred ? "bg-green-50" : ""}>
              <td className="py-2 pr-4 font-medium">{actionLabel(option.type)}</td>
              <td className="py-2 pr-4">{option.decisions}</td>
              <td className="py-2 pr-4">
                {option.decisions === 0 ? "-" : `${formatPercent(option.rate)} (${formatPercent(option.expected_rate)})`}
              </td>
              <td className="py-2 pr-4">
                {option.rules_decisions === 0
                  ? "-"
                  : `${formatPercent(option.rules_rate)} (${formatPercent(option.rules_expected_rate)}) of ${option.rules_decisions}`}
              </td>
              <td className={`py-2 pr-4 ${option.gain >= 0 ? "text-green-700" : "text-red-600"}`}>
                {`${option.gain >= 0 ? "+" : ""}${(option.gain * 100).toFixed(1)} pts`}
              </td>
              <td className="py-2 pr-4">{formatPercent(option.chance)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
