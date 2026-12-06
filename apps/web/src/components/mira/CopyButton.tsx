"use client";

import { useState } from "react";

export default function CopyButton({ text, label }: { text: string; label: string }) {
  const [copied, setCopied] = useState(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  }

  return (
    <button onClick={copy} className="shrink-0 text-xs font-medium text-indigo-600 hover:underline">
      {copied ? "Copied" : label}
    </button>
  );
}
