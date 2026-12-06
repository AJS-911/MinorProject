"use client";

import { Section } from "./fields";
import CopyButton from "@/components/mira/CopyButton";
import type { Site } from "@/lib/adminTypes";
import { miraConfig } from "@/lib/mira/config";

function CodeBlock({ code }: { code: string }) {
  return (
    <div className="relative">
      <pre className="overflow-x-auto rounded-lg bg-gray-900 p-4 text-xs text-gray-100">{code}</pre>
      <div className="absolute right-3 top-3 rounded bg-white px-2 py-0.5">
        <CopyButton text={code} label="Copy" />
      </div>
    </div>
  );
}

export default function IntegrationPanel({ site }: { site: Site }) {
  const scriptTag = `<script src="${window.location.origin}/mira.js" data-site-key="${site.site_key}" data-api="${miraConfig.apiUrl}" async></script>`;
  const hostCode = `window.addEventListener("mira:intervention", (event) => {
  const intervention = event.detail;
  if (intervention.channel === "host" && intervention.type === "HELP_CHAT") {
    openYourChatWidget(intervention.message);
    mira.reportOutcome(intervention, "INTERVENTION_SHOWN");
  }
});

mira.track("ADD_TO_CART", {
  product_id: "b1",
  metadata: { quantity: 1, cart_items: 1, cart_value: 450 },
});`;

  return (
    <Section
      title="Add MIRA to your store"
      hint="Put the script on every page. It starts a session, sends page views, idle time and exit intent, and shows popup actions. Send product and cart events from your own code."
    >
      <CodeBlock code={scriptTag} />
      <p className="text-sm text-gray-600">
        Every decision is also sent to your page as a <span className="font-mono">mira:intervention</span> event. Actions you
        marked as shown by your page arrive only there, so your own chat, coupon or cart UI can handle them:
      </p>
      <CodeBlock code={hostCode} />
    </Section>
  );
}
