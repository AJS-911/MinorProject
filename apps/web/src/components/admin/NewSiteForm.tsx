"use client";

import { useState, type FormEvent } from "react";
import { Section, TextField } from "./fields";
import { adminSend } from "@/lib/adminAuth";
import { selectSite } from "@/lib/adminSite";
import type { Site } from "@/lib/adminTypes";

export default function NewSiteForm({ onCreated }: { onCreated: () => void }) {
  const [name, setName] = useState("");
  const [origin, setOrigin] = useState("");
  const [error, setError] = useState("");

  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    try {
      const site = await adminSend<Site>("POST", "/api/v1/admin/sites", {
        name: name.trim(),
        allowed_origins: origin.trim() ? [origin.trim()] : [],
      });
      setName("");
      setOrigin("");
      setError("");
      onCreated();
      selectSite(site.site_id);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not add the site");
    }
  }

  return (
    <Section title="Add a site" hint="Another store that uses MIRA. It starts with safe defaults: coupons, EMI, chat and saved carts are off.">
      <form onSubmit={create} className="grid items-end gap-4 md:grid-cols-[1fr_1fr_auto]">
        <TextField label="Store name" value={name} onChange={setName} maxLength={60} />
        <TextField label="Store origin" value={origin} onChange={setOrigin} placeholder="https://shop.example.com" />
        <button type="submit" disabled={!name.trim()} className="rounded-md bg-indigo-600 px-4 py-1.5 text-sm text-white hover:bg-indigo-700 disabled:bg-gray-300">
          Add site
        </button>
      </form>
      {error && <p className="text-sm text-red-600">{error}</p>}
    </Section>
  );
}
