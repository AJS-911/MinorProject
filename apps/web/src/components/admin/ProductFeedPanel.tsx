"use client";

import { useState } from "react";
import { Section } from "./fields";
import { adminSend } from "@/lib/adminAuth";
import { formatCount } from "@/lib/format";

export default function ProductFeedPanel({ siteId }: { siteId: string }) {
  const [feed, setFeed] = useState("");
  const [result, setResult] = useState("");

  async function upload() {
    try {
      const products = JSON.parse(feed);
      const saved = await adminSend<{ saved: number }>("PUT", `/api/v1/admin/sites/${siteId}/products`, products);
      setResult(`Saved ${formatCount(saved.saved, "product")}.`);
    } catch (err) {
      setResult(err instanceof SyntaxError ? "The feed is not valid JSON." : err instanceof Error ? err.message : "Upload failed");
    }
  }

  return (
    <Section
      title="Product feed"
      hint="Product-based actions (low stock, cheaper alternative, popular product, free-shipping add-ons) need your catalog. Paste a JSON list with product_id, name, category, price, description, rating and stock."
    >
      <textarea
        value={feed}
        onChange={(event) => setFeed(event.target.value)}
        rows={5}
        placeholder='[{"product_id": "b1", "name": "Physics Volume 1", "category": "books", "price": 450, "description": "", "rating": 4.5, "stock": 3}]'
        className="w-full rounded-md border border-gray-300 px-3 py-2 font-mono text-xs"
      />
      <div className="flex items-center gap-4">
        <button
          onClick={upload}
          disabled={!feed.trim()}
          className="rounded-md border border-gray-300 px-3 py-1.5 text-sm hover:bg-gray-50 disabled:text-gray-400"
        >
          Upload products
        </button>
        {result && <p className="text-sm text-gray-600">{result}</p>}
      </div>
    </Section>
  );
}
