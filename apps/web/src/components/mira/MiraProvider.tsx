"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { usePathname } from "next/navigation";
import InterventionPopup from "./InterventionPopup";
import { currentCartTotals } from "@/lib/cart";
import { getMira } from "@/lib/mira/tracker";
import type { Intervention } from "@/lib/mira/types";

export default function MiraProvider({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const previousPath = useRef<string | null>(null);
  const [intervention, setIntervention] = useState<Intervention | null>(null);

  useEffect(() => {
    const mira = getMira();
    mira.start();
    return mira.onIntervention((received) => {
      if (received.channel === "popup") {
        setIntervention(received);
      }
    });
  }, []);

  useEffect(() => {
    if (previousPath.current === pathname) {
      return;
    }

    const mira = getMira();
    const leftPath = previousPath.current;
    previousPath.current = pathname;

    mira.track("PAGE_VIEW", { page: pathname });

    if (leftPath === "/checkout" && pathname !== "/order-success") {
      mira.track("CHECKOUT_EXIT", { page: leftPath });
    }

    const { itemCount, cartValue } = currentCartTotals();
    if (pathname === "/checkout" && itemCount > 0) {
      mira.track("CHECKOUT_START", { metadata: { cart_items: itemCount, cart_value: cartValue } });
    }
  }, [pathname]);

  return (
    <>
      {children}
      {intervention && (
        <InterventionPopup
          key={intervention.intervention_id}
          intervention={intervention}
          onClose={() => setIntervention(null)}
        />
      )}
    </>
  );
}
