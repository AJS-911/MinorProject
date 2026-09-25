"use client";

import { Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import type { InterventionStats } from "@/lib/adminTypes";

export default function InterventionChart({ stats }: { stats: InterventionStats[] }) {
  if (stats.length === 0) {
    return <p className="py-10 text-center text-sm text-gray-500">No interventions in this time range.</p>;
  }

  return (
    <div className="h-64">
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={stats}>
          <CartesianGrid strokeDasharray="3 3" vertical={false} />
          <XAxis dataKey="type" tick={{ fontSize: 11 }} />
          <YAxis allowDecimals={false} tick={{ fontSize: 11 }} />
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
