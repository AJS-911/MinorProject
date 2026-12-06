import type { ReactNode } from "react";
import { formatPrice } from "@/lib/format";
import { calculateShipping } from "@/lib/pricing";
import type { StoreSettings } from "@/lib/types";

type OrderSummaryProps = {
  subtotal: number;
  discount?: number;
  settings: StoreSettings;
  children?: ReactNode;
};

export default function OrderSummary({ subtotal, discount = 0, settings, children }: OrderSummaryProps) {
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
        {discount > 0 && (
          <div className="flex justify-between text-green-700">
            <dt>Coupon discount</dt>
            <dd>-{formatPrice(discount)}</dd>
          </div>
        )}
        <div className="flex justify-between border-t border-gray-200 pt-2 text-base font-semibold">
          <dt>Total</dt>
          <dd>{formatPrice(subtotal + shipping - discount)}</dd>
        </div>
      </dl>
      {amountForFreeShipping > 0 && (
        <div className="mt-3">
          <div className="h-2 rounded-full bg-gray-100">
            <div
              className="h-2 rounded-full bg-indigo-500"
              style={{ width: `${Math.min(100, (subtotal / settings.free_shipping_threshold) * 100)}%` }}
            />
          </div>
          <p className="mt-2 text-sm text-gray-500">Add {formatPrice(amountForFreeShipping)} more to get free shipping.</p>
        </div>
      )}
      {settings.prices_include_tax && <p className="mt-2 text-xs text-gray-400">All prices include GST.</p>}
      {children}
    </div>
  );
}
