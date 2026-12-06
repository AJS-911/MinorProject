"use client";

import Link from "next/link";
import { useSyncExternalStore } from "react";
import { formatPrice, paymentMethodLabels } from "@/lib/format";
import { parseLastOrder, readLastOrderText } from "@/lib/lastOrder";

function subscribeToNothing() {
  return () => {};
}

export default function OrderSuccessPage() {
  const savedText = useSyncExternalStore(subscribeToNothing, readLastOrderText, () => null);
  const order = parseLastOrder(savedText);

  if (!order) {
    return (
      <div className="rounded-xl border border-gray-200 bg-white p-10 text-center">
        <p className="text-lg font-medium">There is no recent order to show.</p>
        <Link href="/" className="mt-4 inline-block text-indigo-600 hover:underline">
          Back to the shop
        </Link>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-xl rounded-xl border border-gray-200 bg-white p-8">
      <h1 className="text-2xl font-bold text-green-700">Thank you for your order!</h1>
      <p className="mt-2 text-gray-600">
        Order reference <span className="font-mono font-semibold">{order.order_id}</span>
      </p>

      <ul className="mt-6 divide-y divide-gray-100 text-sm">
        {order.items.map((item) => (
          <li key={item.product_id} className="flex justify-between py-2">
            <span>
              {item.name} × {item.quantity}
            </span>
            <span>{formatPrice(item.price * item.quantity)}</span>
          </li>
        ))}
      </ul>

      <dl className="mt-4 space-y-1 border-t border-gray-200 pt-4 text-sm">
        <div className="flex justify-between">
          <dt>Subtotal</dt>
          <dd>{formatPrice(order.subtotal)}</dd>
        </div>
        <div className="flex justify-between">
          <dt>Shipping</dt>
          <dd>{order.shipping === 0 ? "Free" : formatPrice(order.shipping)}</dd>
        </div>
        {order.discount > 0 && (
          <div className="flex justify-between text-green-700">
            <dt>Coupon {order.coupon_code}</dt>
            <dd>-{formatPrice(order.discount)}</dd>
          </div>
        )}
        <div className="flex justify-between font-semibold">
          <dt>Total</dt>
          <dd>{formatPrice(order.total)}</dd>
        </div>
        <div className="flex justify-between text-gray-600">
          <dt>Payment</dt>
          <dd>{paymentMethodLabels[order.payment_method]}</dd>
        </div>
      </dl>

      <Link
        href="/"
        className="mt-8 block rounded-lg bg-indigo-600 py-2.5 text-center font-medium text-white hover:bg-indigo-700"
      >
        Continue shopping
      </Link>
    </div>
  );
}
