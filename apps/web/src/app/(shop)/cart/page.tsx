"use client";

import Link from "next/link";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import CartItemRow from "@/components/shop/CartItemRow";
import EmptyCart from "@/components/shop/EmptyCart";
import OrderSummary from "@/components/shop/OrderSummary";
import { useCart } from "@/lib/cart";
import type { StoreSettings } from "@/lib/types";
import { useApi } from "@/lib/useApi";

export default function CartPage() {
  const { items, cartValue } = useCart();
  const { data: settings, loading, error, reload } = useApi<StoreSettings>("/api/v1/store/settings");

  if (items.length === 0) {
    return <EmptyCart />;
  }

  return (
    <div>
      <h1 className="mb-6 text-2xl font-bold">Your cart</h1>
      <div className="grid gap-8 lg:grid-cols-3">
        <ul className="divide-y divide-gray-200 rounded-xl border border-gray-200 bg-white px-5 lg:col-span-2">
          {items.map((item) => (
            <CartItemRow key={item.product_id} item={item} />
          ))}
        </ul>
        <div>
          {loading && <Loading />}
          {error && <ErrorMessage message={error} onRetry={reload} />}
          {settings && (
            <OrderSummary subtotal={cartValue} settings={settings}>
              <Link
                href="/checkout"
                className="mt-5 block rounded-lg bg-indigo-600 py-2.5 text-center font-medium text-white hover:bg-indigo-700"
              >
                Proceed to checkout
              </Link>
            </OrderSummary>
          )}
        </div>
      </div>
    </div>
  );
}
