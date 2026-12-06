"use client";

import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { useRouter } from "next/navigation";
import CopyButton from "./CopyButton";
import SaveCartForm from "./SaveCartForm";
import { useCart } from "@/lib/cart";
import { openChat } from "@/lib/chat";
import { rememberCoupon } from "@/lib/coupon";
import { formatPrice } from "@/lib/format";
import { getMira } from "@/lib/mira/tracker";
import type { Intervention, InterventionOutcome, ProductCard } from "@/lib/mira/types";

type InterventionPopupProps = {
  intervention: Intervention;
  onClose: () => void;
};

const cardStyles = {
  low: "fixed bottom-4 right-4 z-30 w-80 max-w-[calc(100vw-2rem)]",
  medium: "fixed bottom-4 right-4 z-30 w-96 max-w-[calc(100vw-2rem)] ring-4 ring-indigo-100",
  high: "w-full max-w-md",
};

export default function InterventionPopup({ intervention, onClose }: InterventionPopupProps) {
  const router = useRouter();
  const { addItem } = useCart();
  const ctaButton = useRef<HTMLButtonElement>(null);
  const shownTracked = useRef(false);
  const acted = useRef(false);
  const [savingCart, setSavingCart] = useState(false);

  useEffect(() => {
    if (!shownTracked.current) {
      shownTracked.current = true;
      getMira().reportOutcome(intervention, "INTERVENTION_SHOWN");
      if (intervention.coupon) {
        rememberCoupon(intervention.coupon);
      }
    }
    ctaButton.current?.focus();
  }, [intervention]);

  function report(outcome: InterventionOutcome) {
    acted.current = true;
    getMira().reportOutcome(intervention, outcome);
  }

  function handleAction() {
    if (intervention.cta_action === "save_cart") {
      setSavingCart(true);
      return;
    }
    report("INTERVENTION_CLICKED");
    onClose();
    if (intervention.cta_action === "open_chat") {
      openChat();
      return;
    }
    router.push(intervention.cta_url);
  }

  function handleAdd(product: ProductCard) {
    addItem(product, 1);
    report("INTERVENTION_CLICKED");
    onClose();
  }

  function handleDismiss() {
    if (!acted.current) {
      report("INTERVENTION_DISMISSED");
    }
    onClose();
  }

  function handleKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key === "Escape") {
      handleDismiss();
    }
  }

  const canAddProducts = intervention.type === "FREE_SHIPPING_PROGRESS";

  const card = (
    <div
      role={intervention.priority === "high" ? "dialog" : "status"}
      aria-modal={intervention.priority === "high" ? true : undefined}
      aria-live={intervention.priority === "high" ? undefined : "polite"}
      aria-labelledby="intervention-title"
      onKeyDown={handleKeyDown}
      className={`${cardStyles[intervention.priority]} rounded-xl border border-gray-200 bg-white p-5 shadow-xl`}
    >
      <div className="flex items-start justify-between gap-3">
        <h2 id="intervention-title" className="font-semibold text-gray-900">
          {intervention.title}
        </h2>
        <button onClick={handleDismiss} aria-label="Close" className="text-xl leading-none text-gray-400 hover:text-gray-700">
          ×
        </button>
      </div>
      <p className="mt-2 text-sm text-gray-600">{intervention.message}</p>

      {intervention.coupon && (
        <div className="mt-3 flex items-center justify-between gap-3 rounded-lg border border-dashed border-indigo-300 bg-indigo-50 px-3 py-2">
          <span className="font-mono text-base font-semibold tracking-wide text-indigo-700">{intervention.coupon.code}</span>
          <CopyButton text={intervention.coupon.code} label="Copy code" />
        </div>
      )}

      {intervention.products.length > 0 && (
        <ul className="mt-3 divide-y divide-gray-100 rounded-lg border border-gray-200">
          {intervention.products.map((product) => (
            <li key={product.product_id} className="flex items-center justify-between gap-3 px-3 py-2 text-sm">
              <span className="min-w-0">
                <span className="block truncate font-medium">{product.name}</span>
                <span className="text-gray-500">{formatPrice(product.price)}</span>
              </span>
              {canAddProducts && (
                <button
                  onClick={() => handleAdd(product)}
                  className="shrink-0 rounded-md border border-indigo-600 px-2.5 py-1 text-xs font-medium text-indigo-600 hover:bg-indigo-50"
                >
                  Add
                </button>
              )}
            </li>
          ))}
        </ul>
      )}

      {savingCart ? (
        <SaveCartForm onSaved={() => report("INTERVENTION_CLICKED")} />
      ) : (
        <button
          ref={ctaButton}
          onClick={handleAction}
          className="mt-4 w-full rounded-lg bg-indigo-600 py-2 text-sm font-medium text-white hover:bg-indigo-700"
        >
          {intervention.cta_label}
        </button>
      )}
    </div>
  );

  if (intervention.priority !== "high") {
    return card;
  }

  return <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4">{card}</div>;
}
