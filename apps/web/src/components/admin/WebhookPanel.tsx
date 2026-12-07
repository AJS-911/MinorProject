"use client";

import { useState } from "react";
import { Section } from "./fields";
import CopyButton from "@/components/mira/CopyButton";
import { adminFetch, adminSend } from "@/lib/adminAuth";
import type { Site, WebhookDelivery } from "@/lib/adminTypes";
import { formatDateTime } from "@/lib/format";
import { useApi } from "@/lib/useApi";

const statusColors = {
  pending: "bg-amber-100 text-amber-800",
  delivered: "bg-green-100 text-green-700",
  failed: "bg-red-100 text-red-700",
};

export default function WebhookPanel({ site, onChanged }: { site: Site; onChanged: () => void }) {
  const deliveries = useApi<WebhookDelivery[]>(`/api/v1/admin/sites/${site.site_id}/webhooks`, {
    fetcher: adminFetch,
    refreshMs: 5000,
  });
  const [secret, setSecret] = useState("");
  const [notice, setNotice] = useState("");

  async function rotate() {
    try {
      const result = await adminSend<{ webhook_secret: string }>("POST", `/api/v1/admin/sites/${site.site_id}/webhook-secret`);
      setSecret(result.webhook_secret);
      setNotice("");
      onChanged();
    } catch (err) {
      setNotice(err instanceof Error ? err.message : "Could not create a secret");
    }
  }

  async function sendTest() {
    try {
      await adminSend("POST", `/api/v1/admin/sites/${site.site_id}/webhook-test`);
      setNotice("Test event queued. It appears below within a few seconds.");
      deliveries.reload();
    } catch (err) {
      setNotice(err instanceof Error ? err.message : "Could not send a test event");
    }
  }

  return (
    <Section title="Webhook secret and deliveries" hint="Check the X-Mira-Signature header: t=timestamp,v1=HMAC-SHA256(secret, timestamp + '.' + body).">
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <span>{site.has_webhook_secret ? "A secret is set." : "No secret yet."}</span>
        <button onClick={rotate} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
          {site.has_webhook_secret ? "Replace secret" : "Create secret"}
        </button>
        <button onClick={sendTest} className="rounded-md border border-gray-300 px-3 py-1.5 hover:bg-gray-50">
          Send test event
        </button>
      </div>
      {secret && (
        <div className="flex items-center gap-3 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm">
          <span className="min-w-0 flex-1 truncate font-mono text-xs">{secret}</span>
          <CopyButton text={secret} label="Copy" />
          <span className="text-xs text-amber-800">Shown only once.</span>
        </div>
      )}
      {notice && <p className="text-sm text-gray-600">{notice}</p>}
      {deliveries.error ? (
        <p className="text-sm text-red-600">Could not load the deliveries: {deliveries.error}</p>
      ) : deliveries.data && deliveries.data.length > 0 ? (
        <table className="w-full text-left text-sm">
          <thead className="text-gray-500">
            <tr>
              <th className="py-2 pr-4 font-medium">Time</th>
              <th className="py-2 pr-4 font-medium">Event</th>
              <th className="py-2 pr-4 font-medium">Status</th>
              <th className="py-2 pr-4 font-medium">Attempts</th>
              <th className="py-2 pr-4 font-medium">Response</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-gray-100">
            {deliveries.data.map((delivery) => (
              <tr key={delivery.delivery_id}>
                <td className="py-2 pr-4">{formatDateTime(delivery.created_at)}</td>
                <td className="py-2 pr-4 font-mono text-xs">{delivery.event}</td>
                <td className="py-2 pr-4">
                  <span className={`rounded-full px-2 py-0.5 text-xs ${statusColors[delivery.status]}`}>{delivery.status}</span>
                </td>
                <td className="py-2 pr-4">{delivery.attempts}</td>
                <td className="py-2 pr-4 text-gray-500">{delivery.last_error || (delivery.response_status ? `HTTP ${delivery.response_status}` : "-")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : (
        <p className="text-sm text-gray-500">{deliveries.loading ? "Loading deliveries..." : "No webhooks sent yet."}</p>
      )}
    </Section>
  );
}
