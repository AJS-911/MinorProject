"use client";

import { Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { actionLabel } from "@/lib/actions";
import type { InterventionStats } from "@/lib/adminTypes";

export default function InterventionChart({ stats }: { stats: InterventionStats[] }) {
  if (stats.length === 0) {
    return <p className="py-10 text-center text-sm text-gray-500">No interventions in this time range.</p>;
  }

  const rows = stats.map((entry) => ({ ...entry, label: actionLabel(entry.type) }));
  return (
    <div style={{ height: Math.max(240, rows.length * 34 + 60) }}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={rows} layout="vertical" margin={{ left: 12 }}>
          <CartesianGrid strokeDasharray="3 3" horizontal={false} />
          <XAxis type="number" allowDecimals={false} tick={{ fontSize: 11 }} />
          <YAxis type="category" dataKey="label" width={150} tick={{ fontSize: 11 }} />
          <Tooltip />
          <Legend />
          <Bar dataKey="shown" name="Shown" fill="#6366f1" />
          <Bar dataKey="clicked" name="Clicked" fill="#10b981" />
          <Bar dataKey="dismissed" name="Dismissed" fill="#f59e0b" />
          <Bar dataKey="holdout" name="Holdout" fill="#9ca3af" />
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}
