"use client";

import { useEffect, useRef, type KeyboardEvent } from "react";
import { useRouter } from "next/navigation";
import { getMira } from "@/lib/mira/tracker";
import type { Intervention, MiraEventType } from "@/lib/mira/types";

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
  const ctaButton = useRef<HTMLButtonElement>(null);
  const shownTracked = useRef(false);

  useEffect(() => {
    if (!shownTracked.current) {
      shownTracked.current = true;
      getMira().track("INTERVENTION_SHOWN", {
        metadata: { intervention_id: intervention.intervention_id, intervention_type: intervention.type },
      });
    }
    ctaButton.current?.focus();
  }, [intervention]);

  function trackOutcome(eventType: MiraEventType) {
    getMira().track(eventType, {
      metadata: { intervention_id: intervention.intervention_id, intervention_type: intervention.type },
    });
  }

  function handleAction() {
    trackOutcome("INTERVENTION_CLICKED");
    onClose();
    router.push(intervention.cta_url);
  }

  function handleDismiss() {
    trackOutcome("INTERVENTION_DISMISSED");
    onClose();
  }

  function handleKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    if (event.key === "Escape") {
      handleDismiss();
    }
  }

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
      <button
        ref={ctaButton}
        onClick={handleAction}
        className="mt-4 w-full rounded-lg bg-indigo-600 py-2 text-sm font-medium text-white hover:bg-indigo-700"
      >
        {intervention.cta_label}
      </button>
    </div>
  );

  if (intervention.priority !== "high") {
    return card;
  }

  return <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/40 p-4">{card}</div>;
}
