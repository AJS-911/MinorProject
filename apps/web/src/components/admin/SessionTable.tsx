import Link from "next/link";
import type { SessionListItem } from "@/lib/adminTypes";
import { formatDateTime, formatPrice } from "@/lib/format";

const statusColors = {
  active: "bg-blue-100 text-blue-700",
  converted: "bg-green-100 text-green-700",
  abandoned: "bg-red-100 text-red-700",
};

export default function SessionTable({ sessions }: { sessions: SessionListItem[] }) {
  if (sessions.length === 0) {
    return <p className="py-6 text-center text-sm text-gray-500">No sessions found.</p>;
  }

  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm">
        <thead className="text-gray-500">
          <tr>
            <th className="py-2 pr-4 font-medium">Session</th>
            <th className="py-2 pr-4 font-medium">Status</th>
            <th className="py-2 pr-4 font-medium">Started</th>
            <th className="py-2 pr-4 font-medium">Events</th>
            <th className="py-2 pr-4 font-medium">Cart</th>
            <th className="py-2 pr-4 font-medium">Latest risk</th>
            <th className="py-2 pr-4 font-medium">Interventions</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {sessions.map((session) => (
            <tr key={session.session_id}>
              <td className="py-2 pr-4">
                <Link href={`/admin/sessions/${session.session_id}`} className="font-mono text-indigo-600 hover:underline">
                  {session.session_id}
                </Link>
                {session.is_holdout && <span className="ml-2 text-xs text-gray-400">holdout</span>}
              </td>
              <td className="py-2 pr-4">
                <span className={`rounded-full px-2 py-0.5 text-xs ${statusColors[session.status]}`}>{session.status}</span>
              </td>
              <td className="py-2 pr-4">{formatDateTime(session.started_at)}</td>
              <td className="py-2 pr-4">{session.total_events}</td>
              <td className="py-2 pr-4">{formatPrice(session.cart_value)}</td>
              <td className="py-2 pr-4">{session.latest_risk === null ? "-" : session.latest_risk.toFixed(2)}</td>
              <td className="py-2 pr-4">{session.interventions}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
