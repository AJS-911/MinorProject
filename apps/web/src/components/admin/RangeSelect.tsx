import type { TimeRange } from "@/lib/adminTypes";

const ranges: { value: TimeRange; label: string }[] = [
  { value: "1h", label: "Last hour" },
  { value: "24h", label: "Last 24 hours" },
  { value: "7d", label: "Last 7 days" },
  { value: "30d", label: "Last 30 days" },
];

type RangeSelectProps = {
  value: TimeRange;
  onChange: (value: TimeRange) => void;
};

export default function RangeSelect({ value, onChange }: RangeSelectProps) {
  return (
    <select
      value={value}
      onChange={(event) => onChange(event.target.value as TimeRange)}
      aria-label="Time range"
      className="rounded-md border border-gray-300 bg-white px-3 py-1.5 text-sm"
    >
      {ranges.map((range) => (
        <option key={range.value} value={range.value}>
          {range.label}
        </option>
      ))}
    </select>
  );
}
