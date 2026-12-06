"use client";

import { useState, type FormEvent } from "react";
import CopyButton from "./CopyButton";
import { useCart } from "@/lib/cart";
import { cartLines, sessionPost } from "@/lib/storeApi";
import type { SavedCart } from "@/lib/types";

export default function SaveCartForm({ onSaved }: { onSaved: () => void }) {
  const { items } = useCart();
  const [email, setEmail] = useState("");
  const [consent, setConsent] = useState(false);
  const [saved, setSaved] = useState<SavedCart | null>(null);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);
    setError("");
    try {
      const cart = await sessionPost<SavedCart>("/api/v1/saved-carts", {
        items: cartLines(items),
        email: consent ? email.trim() : "",
        consent,
      });
      setSaved(cart);
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not save the cart");
    } finally {
      setSaving(false);
    }
  }

  if (saved) {
    const link = `${window.location.origin}/cart/restore/${saved.token}`;
    return (
      <div className="mt-4 space-y-2 text-sm">
        <p className="font-medium text-green-700">Your cart is saved for 7 days.</p>
        <div className="flex items-center gap-2 rounded-lg border border-gray-200 px-3 py-2">
          <span className="min-w-0 flex-1 truncate font-mono text-xs">{link}</span>
          <CopyButton text={link} label="Copy link" />
        </div>
        {consent && <p className="text-gray-600">We will email this link to {email.trim()}.</p>}
      </div>
    );
  }

  return (
    <form onSubmit={save} className="mt-4 space-y-3 text-sm">
      <label className="flex items-start gap-2">
        <input type="checkbox" checked={consent} onChange={(event) => setConsent(event.target.checked)} className="mt-1" />
        <span>
          Email me this link, and one reminder if I do not come back. MIRA Store uses this address only for this cart and
          deletes it after 7 days.
        </span>
      </label>
      {consent && (
        <input
          type="email"
          required
          maxLength={254}
          value={email}
          onChange={(event) => setEmail(event.target.value)}
          placeholder="you@example.com"
          aria-label="Email address"
          className="w-full rounded-md border border-gray-300 px-3 py-2"
        />
      )}
      {error && <p className="text-red-600">{error}</p>}
      <button
        type="submit"
        disabled={saving || items.length === 0}
        className="w-full rounded-lg bg-indigo-600 py-2 font-medium text-white hover:bg-indigo-700 disabled:bg-gray-300"
      >
        {saving ? "Saving..." : "Save cart"}
      </button>
    </form>
  );
}
