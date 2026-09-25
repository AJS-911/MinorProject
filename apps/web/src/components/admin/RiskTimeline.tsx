"use client";

import { CartesianGrid, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { PolicySettings, PredictionRecord } from "@/lib/adminTypes";
import { formatDateTime } from "@/lib/format";

type RiskTimelineProps = {
  predictions: PredictionRecord[];
  policy: PolicySettings;
};

export default function RiskTimeline({ predictions, policy }: RiskTimelineProps) {
  if (predictions.length === 0) {
    return <p className="py-10 text-center text-sm text-gray-500">No predictions for this session yet.</p>;
  }

  const points = predictions.map((prediction) => ({
    time: formatDateTime(prediction.trigger_time),
    risk: Number(prediction.risk_score.toFixed(3)),
    trigger: prediction.trigger_event,
  }));

  return (
    <div className="h-64">
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={points}>
          <CartesianGrid strokeDasharray="3 3" vertical={false} />
          <XAxis dataKey="time" tick={{ fontSize: 10 }} minTickGap={30} />
          <YAxis domain={[0, 1]} tick={{ fontSize: 11 }} />
          <Tooltip formatter={(value) => [value, "Risk"]} labelFormatter={(label) => `Time ${label}`} />
          <ReferenceLine y={policy.risk_low_threshold} stroke="#fbbf24" strokeDasharray="4 4" label={{ value: "low", fontSize: 10 }} />
          <ReferenceLine y={policy.risk_medium_threshold} stroke="#f97316" strokeDasharray="4 4" label={{ value: "medium", fontSize: 10 }} />
          <ReferenceLine y={policy.risk_high_threshold} stroke="#ef4444" strokeDasharray="4 4" label={{ value: "high", fontSize: 10 }} />
          <Line type="monotone" dataKey="risk" stroke="#6366f1" strokeWidth={2} dot={{ r: 3 }} />
        </LineChart>
      </ResponsiveContainer>
    </div>
  );
}
