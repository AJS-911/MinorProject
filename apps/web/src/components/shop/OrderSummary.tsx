import type { ReactNode } from "react";
import { formatPrice } from "@/lib/format";
import { calculateShipping } from "@/lib/pricing";
import type { StoreSettings } from "@/lib/types";

type OrderSummaryProps = {
  subtotal: number;
  settings: StoreSettings;
  children?: ReactNode;
};

export default function OrderSummary({ subtotal, settings, children }: OrderSummaryProps) {
  const shipping = calculateShipping(subtotal, settings);
  const amountForFreeShipping = settings.free_shipping_threshold - subtotal;

  return (
    <div className="rounded-xl border border-gray-200 bg-white p-5">
      <h2 className="text-lg font-semibold">Order summary</h2>
      <dl className="mt-4 space-y-2 text-sm">
        <div className="flex justify-between">
          <dt>Subtotal</dt>
          <dd>{formatPrice(subtotal)}</dd>
        </div>
        <div className="flex justify-between">
          <dt>Shipping</dt>
          <dd>{shipping === 0 ? "Free" : formatPrice(shipping)}</dd>
        </div>
        <div className="flex justify-between border-t border-gray-200 pt-2 text-base font-semibold">
          <dt>Total</dt>
          <dd>{formatPrice(subtotal + shipping)}</dd>
        </div>
      </dl>
      {amountForFreeShipping > 0 && (
        <p className="mt-3 text-sm text-gray-500">
          Add {formatPrice(amountForFreeShipping)} more to get free shipping.
        </p>
      )}
      {children}
    </div>
  );
}
