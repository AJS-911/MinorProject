import { formatCount, formatPercent } from "@/lib/format";
import type { GroupConversion } from "@/lib/adminTypes";

const groupLabels = {
  treated: "Saw interventions",
  holdout: "Holdout (decision recorded, not shown)",
};

export default function TreatmentComparison({ groups }: { groups: GroupConversion[] }) {
  if (groups.length === 0) {
    return <p className="py-6 text-sm text-gray-500">No finished sessions with intervention decisions yet.</p>;
  }

  return (
    <div>
      <div className="grid gap-4 sm:grid-cols-2">
        {groups.map((group) => (
          <div key={group.group} className="rounded-lg bg-gray-50 p-4">
            <p className="text-sm text-gray-500">{groupLabels[group.group]}</p>
            <p className="mt-1 text-2xl font-semibold">{formatPercent(group.conversion_rate)}</p>
            <p className="text-xs text-gray-400">
              {group.converted} of {formatCount(group.sessions, "session")} converted
            </p>
          </div>
        ))}
      </div>
      <p className="mt-3 text-xs text-gray-500">
        Only sessions where the policy wanted to intervene are compared. With few holdout sessions the
        difference is noisy, so treat it as an indication, not a proof.
      </p>
    </div>
  );
}
