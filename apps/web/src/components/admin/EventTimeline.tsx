import type { EventRecord } from "@/lib/adminTypes";
import { formatDateTime } from "@/lib/format";

function metadataText(metadata: EventRecord["metadata"]) {
  const entries = Object.entries(metadata);
  if (entries.length === 0) {
    return "";
  }
  return entries.map(([key, value]) => `${key}: ${value}`).join(", ");
}

export default function EventTimeline({ events }: { events: EventRecord[] }) {
  if (events.length === 0) {
    return <p className="py-6 text-center text-sm text-gray-500">No events stored for this session yet.</p>;
  }

  return (
    <div className="max-h-96 overflow-y-auto">
      <table className="w-full text-left text-sm">
        <thead className="sticky top-0 bg-white text-gray-500">
          <tr>
            <th className="py-2 pr-4 font-medium">Time</th>
            <th className="py-2 pr-4 font-medium">Event</th>
            <th className="py-2 pr-4 font-medium">Page</th>
            <th className="py-2 pr-4 font-medium">Details</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {events.map((event) => (
            <tr key={event.event_id}>
              <td className="whitespace-nowrap py-1.5 pr-4 text-gray-500">{formatDateTime(event.event_time)}</td>
              <td className="py-1.5 pr-4 font-medium">{event.event_type}</td>
              <td className="py-1.5 pr-4">{event.page}</td>
              <td className="py-1.5 pr-4 text-gray-600">
                {event.product_id && <span className="mr-2">product {event.product_id}</span>}
                {metadataText(event.metadata)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
