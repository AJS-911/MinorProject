"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import EmptyCart from "@/components/shop/EmptyCart";
import OrderSummary from "@/components/shop/OrderSummary";
import { useCart } from "@/lib/cart";
import { formatPrice, paymentMethodLabels } from "@/lib/format";
import { saveLastOrder } from "@/lib/lastOrder";
import { getMira } from "@/lib/mira/tracker";
import { calculateShipping } from "@/lib/pricing";
import type { PaymentMethod, StoreSettings } from "@/lib/types";
import { useApi } from "@/lib/useApi";

const paymentMethods: PaymentMethod[] = ["cod", "upi", "card"];

function makeOrderReference(): string {
  const characters = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  let code = "";
  for (let i = 0; i < 6; i++) {
    code += characters[Math.floor(Math.random() * characters.length)];
  }
  return `ORD-${code}`;
}

export default function CheckoutPage() {
  const router = useRouter();
  const { items, itemCount, cartValue, clearCart } = useCart();
  const { data: settings, loading, error, reload } = useApi<StoreSettings>("/api/v1/store/settings");
  const [paymentMethod, setPaymentMethod] = useState<PaymentMethod | null>(null);
  const [placingOrder, setPlacingOrder] = useState(false);

  if (placingOrder) return <Loading />;
  if (items.length === 0) return <EmptyCart />;
  if (loading) return <Loading />;
  if (error) return <ErrorMessage message={error} onRetry={reload} />;
  if (!settings) return null;

  async function placeOrder(storeSettings: StoreSettings, method: PaymentMethod) {
    setPlacingOrder(true);
    const shipping = calculateShipping(cartValue, storeSettings);

    const mira = getMira();
    await mira.trackAndWait("PURCHASE", {
      metadata: { cart_items: itemCount, cart_value: cartValue, payment_method: method },
    });
    mira.endSession();

    saveLastOrder({
      reference: makeOrderReference(),
      items,
      subtotal: cartValue,
      shipping,
      total: cartValue + shipping,
      payment_method: method,
      placed_at: new Date().toISOString(),
    });

    clearCart();
    router.push("/order-success");
  }

  return (
    <div>
      <h1 className="mb-6 text-2xl font-bold">Checkout</h1>
      <div className="grid gap-8 lg:grid-cols-3">
        <div className="space-y-6 lg:col-span-2">
          <section className="rounded-xl border border-gray-200 bg-white p-5">
            <h2 className="text-lg font-semibold">Review your items</h2>
            <ul className="mt-3 divide-y divide-gray-100 text-sm">
              {items.map((item) => (
                <li key={item.product_id} className="flex justify-between py-2">
                  <span>
                    {item.name} × {item.quantity}
                  </span>
                  <span>{formatPrice(item.price * item.quantity)}</span>
                </li>
              ))}
            </ul>
          </section>

          <section className="rounded-xl border border-gray-200 bg-white p-5">
            <h2 className="text-lg font-semibold">Payment method</h2>
            <p className="mt-1 text-sm text-gray-500">This is a demo store, so no real payment is taken.</p>
            <div className="mt-4 space-y-2">
              {paymentMethods.map((method) => (
                <label key={method} className="flex cursor-pointer items-center gap-3 rounded-lg border border-gray-200 p-3">
                  <input
                    type="radio"
                    name="payment"
                    value={method}
                    checked={paymentMethod === method}
                    onChange={() => setPaymentMethod(method)}
                  />
                  {paymentMethodLabels[method]}
                </label>
              ))}
            </div>
          </section>
        </div>

        <OrderSummary subtotal={cartValue} settings={settings}>
          <button
            onClick={() => paymentMethod && placeOrder(settings, paymentMethod)}
            disabled={!paymentMethod}
            className="mt-5 w-full rounded-lg bg-indigo-600 py-2.5 font-medium text-white hover:bg-indigo-700 disabled:cursor-not-allowed disabled:bg-gray-300"
          >
            Place order
          </button>
          {!paymentMethod && <p className="mt-2 text-center text-xs text-gray-500">Choose a payment method first.</p>}
        </OrderSummary>
      </div>
    </div>
  );
}
