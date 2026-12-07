"use client";

import { useState } from "react";
import { NumberField, Section, TextField } from "./fields";
import { NO_ACTION, actionDetails } from "@/lib/actions";
import { adminSend } from "@/lib/adminAuth";
import type { CatalogEntry, Selection, Site, SiteSettings } from "@/lib/adminTypes";

const selections: { value: Selection; label: string; description: string }[] = [
  { value: "rules", label: "Fixed rules", description: "Always the strongest eligible action. Predictable, but it never learns." },
  { value: "random", label: "Random test", description: "A random eligible action. Use it to collect fair data on every action." },
  {
    value: "bandit",
    label: "Learning from your rules",
    description: "Starts with the action your rules pick and switches only when another one has clearly sold more to the same kind of shoppers. Tries another action in 5% of decisions.",
  },
];

const webhookEvents = [
  { value: "intervention.decided", label: "Every shown intervention" },
  { value: "cart.saved", label: "A shopper saved a cart" },
  { value: "session.abandoned", label: "A session with a cart was abandoned" },
];

type SiteSettingsFormProps = {
  site: Site;
  catalog: CatalogEntry[];
  onSaved: () => void;
};

type SectionProps = {
  settings: SiteSettings;
  update: (changes: Partial<SiteSettings>) => void;
};

function toggle(list: string[], value: string, on: boolean) {
  return on ? [...list.filter((item) => item !== value), value] : list.filter((item) => item !== value);
}

export default function SiteSettingsForm({ site, catalog, onSaved }: SiteSettingsFormProps) {
  const isDemo = site.site_id === "demo";
  const [name, setName] = useState(site.name);
  const [origins, setOrigins] = useState(site.allowed_origins.join("\n"));
  const [webhookUrl, setWebhookUrl] = useState(site.webhook_url);
  const [settings, setSettings] = useState<SiteSettings>(site.settings);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");
  const [errors, setErrors] = useState<string[]>([]);

  function update(changes: Partial<SiteSettings>) {
    setSettings((current) => ({ ...current, ...changes }));
  }

  async function save() {
    setSaving(true);
    setMessage("");
    setErrors([]);
    try {
      await adminSend("PUT", `/api/v1/admin/sites/${site.site_id}`, {
        name: name.trim(),
        allowed_origins: origins.split("\n").map((origin) => origin.trim()).filter(Boolean),
        settings,
        webhook_url: webhookUrl.trim(),
      });
      setMessage("Saved. The API uses the new settings right away.");
      onSaved();
    } catch (err) {
      setErrors((err instanceof Error ? err.message : "Could not save").split("; "));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="space-y-6">
      <Section title="Site" hint="Each store has its own key, settings and data.">
        <div className="grid gap-4 md:grid-cols-2">
          <TextField label="Name" value={name} onChange={setName} maxLength={60} />
          <TextField label="Site key (public, used by the SDK)" value={site.site_key} onChange={() => {}} readOnly />
        </div>
        <label className="block text-sm">
          <span className="text-gray-600">Allowed origins, one per line</span>
          <textarea
            value={origins}
            onChange={(event) => setOrigins(event.target.value)}
            readOnly={isDemo}
            rows={3}
            className="mt-1 w-full rounded-md border border-gray-300 px-3 py-1.5 font-mono text-xs read-only:bg-gray-50"
          />
          {isDemo && <span className="text-xs text-gray-500">The demo store uses CORS_ALLOWED_ORIGINS from the API settings.</span>}
        </label>
      </Section>

      <SelectionSection settings={settings} update={update} />
      <ActionsSection settings={settings} update={update} catalog={catalog} />
      <OffersSection settings={settings} update={update} isDemo={isDemo} />
      <LinksSection settings={settings} update={update} />
      <WebhooksSection settings={settings} update={update} webhookUrl={webhookUrl} onWebhookUrlChange={setWebhookUrl} />

      <div className="flex items-center gap-4">
        <button
          onClick={save}
          disabled={saving}
          className="rounded-lg bg-indigo-600 px-5 py-2 font-medium text-white hover:bg-indigo-700 disabled:bg-gray-300"
        >
          {saving ? "Saving..." : "Save settings"}
        </button>
        {message && <p className="text-sm text-green-700">{message}</p>}
      </div>
      {errors.length > 0 && (
        <ul className="list-inside list-disc rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-700">
          {errors.map((error) => (
            <li key={error}>{error}</li>
          ))}
        </ul>
      )}
    </div>
  );
}

function SelectionSection({ settings, update }: SectionProps) {
  return (
    <Section
      title="How MIRA chooses"
      hint="Demo mode uses lower risk bands (0.30 / 0.45 / 0.60), needs 3 events, waits 20 s between interventions and has no holdout. Use it only for live demos."
    >
      <label className="flex items-center gap-3 text-sm">
        <input type="checkbox" checked={settings.demo_mode} onChange={(event) => update({ demo_mode: event.target.checked })} />
        <span className="font-medium">Demo mode</span>
      </label>
      <div className="grid gap-3 md:grid-cols-3">
        {selections.map((option) => (
          <label
            key={option.value}
            className={`cursor-pointer rounded-lg border p-3 text-sm ${settings.selection === option.value ? "border-indigo-500 bg-indigo-50" : "border-gray-200"}`}
          >
            <input
              type="radio"
              name="selection"
              className="mr-2"
              checked={settings.selection === option.value}
              onChange={() => update({ selection: option.value })}
            />
            <span className="font-medium">{option.label}</span>
            <span className="mt-1 block text-gray-500">{option.description}</span>
          </label>
        ))}
      </div>
    </Section>
  );
}

function ActionsSection({ settings, update, catalog }: SectionProps & { catalog: CatalogEntry[] }) {
  return (
    <Section title="Actions" hint="Switch actions on or off. If your page shows an action itself, MIRA sends it to your page through the SDK instead of the popup.">
      <table className="w-full text-left text-sm">
        <thead className="text-gray-500">
          <tr>
            <th className="py-2 pr-4 font-medium">On</th>
            <th className="py-2 pr-4 font-medium">Action</th>
            <th className="py-2 pr-4 font-medium">From risk</th>
            <th className="py-2 pr-4 font-medium">Shown by your page</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {catalog.map((entry) => (
            <tr key={entry.type} className="align-top">
              <td className="py-2 pr-4">
                <input
                  type="checkbox"
                  aria-label={`Enable ${entry.type}`}
                  checked={settings.actions[entry.type] ?? false}
                  onChange={(event) => update({ actions: { ...settings.actions, [entry.type]: event.target.checked } })}
                />
              </td>
              <td className="py-2 pr-4">
                <span className="font-medium">{actionDetails[entry.type]?.label ?? entry.type}</span>
                <span className="block text-gray-500">{actionDetails[entry.type]?.description}</span>
              </td>
              <td className="py-2 pr-4">{entry.minimum_priority}</td>
              <td className="py-2 pr-4">
                {entry.type !== NO_ACTION && (
                  <input
                    type="checkbox"
                    aria-label={`${entry.type} is shown by the page`}
                    checked={settings.host_actions.includes(entry.type)}
                    onChange={(event) => update({ host_actions: toggle(settings.host_actions, entry.type, event.target.checked) })}
                  />
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </Section>
  );
}

function OffersSection({ settings, update, isDemo }: SectionProps & { isDemo: boolean }) {
  return (
    <Section title="Offers" hint="Coupons are single use, one per shopper per week, and stop when the daily budget is used up.">
      <div className="grid gap-4 md:grid-cols-5">
        <NumberField label="Discount %" value={settings.coupon.percent} min={1} max={50} onChange={(percent) => update({ coupon: { ...settings.coupon, percent } })} />
        <NumberField label="Minimum cart (₹)" value={settings.coupon.min_cart} onChange={(min_cart) => update({ coupon: { ...settings.coupon, min_cart } })} />
        <NumberField label="Maximum discount (₹)" value={settings.coupon.max_discount} min={1} onChange={(max_discount) => update({ coupon: { ...settings.coupon, max_discount } })} />
        <NumberField label="Daily budget (₹)" value={settings.coupon.daily_budget} onChange={(daily_budget) => update({ coupon: { ...settings.coupon, daily_budget } })} />
        <NumberField label="Valid for (minutes)" value={settings.coupon.valid_minutes} min={5} max={1440} onChange={(valid_minutes) => update({ coupon: { ...settings.coupon, valid_minutes } })} />
      </div>
      <div className="grid gap-4 md:grid-cols-[12rem_1fr]">
        <NumberField label="EMI from cart (₹)" value={settings.pay_later.min_cart} onChange={(min_cart) => update({ pay_later: { ...settings.pay_later, min_cart } })} />
        <TextField label="EMI message" value={settings.pay_later.message} maxLength={120} onChange={(text) => update({ pay_later: { ...settings.pay_later, message: text } })} />
      </div>
      <TextField
        label={isDemo ? "Trust message (empty uses the store's own payment and returns policy)" : "Trust message (payment, returns, guarantees)"}
        value={settings.trust_message}
        maxLength={160}
        onChange={(trust_message) => update({ trust_message })}
      />
    </Section>
  );
}

function LinksSection({ settings, update }: SectionProps) {
  return (
    <Section title="Links" hint="Where the buttons in MIRA's popup lead. {id} and {ids} are replaced with product ids.">
      <div className="grid gap-4 md:grid-cols-2">
        <TextField label="Cart" value={settings.links.cart} onChange={(cart) => update({ links: { ...settings.links, cart } })} />
        <TextField label="Checkout" value={settings.links.checkout} onChange={(checkout) => update({ links: { ...settings.links, checkout } })} />
        <TextField label="Product page" value={settings.links.product} placeholder="/product/{id}" onChange={(product) => update({ links: { ...settings.links, product } })} />
        <TextField label="Compare page" value={settings.links.compare} placeholder="/compare?ids={ids}" onChange={(compare) => update({ links: { ...settings.links, compare } })} />
      </div>
    </Section>
  );
}

type WebhooksSectionProps = SectionProps & {
  webhookUrl: string;
  onWebhookUrlChange: (url: string) => void;
};

function WebhooksSection({ settings, update, webhookUrl, onWebhookUrlChange }: WebhooksSectionProps) {
  return (
    <Section title="Webhooks" hint="MIRA posts signed JSON to your backend, for example to send a recovery email or alert a live agent.">
      <TextField label="Webhook URL" value={webhookUrl} placeholder="https://shop.example.com/hooks/mira" onChange={onWebhookUrlChange} />
      <div className="flex flex-wrap gap-4 text-sm">
        {webhookEvents.map((event) => (
          <label key={event.value} className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={settings.webhook_events.includes(event.value)}
              onChange={(change) => update({ webhook_events: toggle(settings.webhook_events, event.value, change.target.checked) })}
            />
            {event.label} <span className="font-mono text-xs text-gray-400">{event.value}</span>
          </label>
        ))}
      </div>
    </Section>
  );
}
