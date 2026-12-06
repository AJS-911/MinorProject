"use client";

import { formatWait } from "@/lib/format";
import type { DeliveryEstimate } from "@/lib/types";
import { useApi } from "@/lib/useApi";

export default function DeliveryNote() {
  const { data: estimate } = useApi<DeliveryEstimate>("/api/v1/store/delivery-estimate");

  if (!estimate) {
    return null;
  }
  return (
    <p className="mt-3 text-sm text-gray-600">
      Order within <span className="font-medium">{formatWait(estimate.order_within_minutes)}</span> for delivery between{" "}
      <span className="font-medium">{estimate.label}</span>.
    </p>
  );
}
