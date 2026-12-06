"use client";

import Link from "next/link";
import { useState } from "react";
import { useParams, useRouter } from "next/navigation";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { useCart } from "@/lib/cart";
import { formatPrice } from "@/lib/format";
import type { SavedCart } from "@/lib/types";
import { useApi } from "@/lib/useApi";

export default function RestoreCartPage() {
  const router = useRouter();
  const { token } = useParams<{ token: string }>();
  const { addItem } = useCart();
  const { data: cart, loading, error } = useApi<SavedCart>(`/api/v1/saved-carts/${encodeURIComponent(token)}`);
  const [skipped, setSkipped] = useState<string[]>([]);

  if (loading) return <Loading />;
  if (error) {
    return (
      <div className="mx-auto max-w-xl space-y-4">
        <ErrorMessage message={error} />
        <Link href="/" className="text-indigo-600 hover:underline">
          Back to the shop
        </Link>
      </div>
    );
  }
  if (!cart) return null;

  function restore(savedCart: SavedCart) {
    const unavailable = savedCart.items.filter((item) => item.stock === 0).map((item) => item.name);
    savedCart.items
      .filter((item) => item.stock > 0)
      .forEach((item) => addItem(item, Math.min(item.quantity, item.stock)));
    if (unavailable.length > 0) {
      setSkipped(unavailable);
      return;
    }
    router.push("/cart");
  }

  return (
    <div className="mx-auto max-w-xl rounded-xl border border-gray-200 bg-white p-8">
      <h1 className="text-2xl font-bold">Welcome back</h1>
      <p className="mt-2 text-gray-600">These are the items you saved. Prices are today&apos;s prices.</p>
      <ul className="mt-6 divide-y divide-gray-100 text-sm">
        {cart.items.map((item) => (
          <li key={item.product_id} className="flex justify-between py-2">
            <span>
              {item.name} × {item.quantity}
              {item.stock === 0 && <span className="ml-2 text-red-600">out of stock</span>}
            </span>
            <span>{formatPrice(item.price * item.quantity)}</span>
          </li>
        ))}
      </ul>
      <p className="mt-4 flex justify-between border-t border-gray-200 pt-4 font-semibold">
        <span>Subtotal</span>
        <span>{formatPrice(cart.cart_value)}</span>
      </p>
      {skipped.length > 0 ? (
        <div className="mt-6 space-y-3">
          <p className="text-sm text-amber-700">The other items are in your cart. Out of stock: {skipped.join(", ")}.</p>
          <Link href="/cart" className="block rounded-lg bg-indigo-600 py-2.5 text-center font-medium text-white hover:bg-indigo-700">
            Go to cart
          </Link>
        </div>
      ) : (
        <button
          onClick={() => restore(cart)}
          className="mt-6 w-full rounded-lg bg-indigo-600 py-2.5 font-medium text-white hover:bg-indigo-700"
        >
          Put these items in my cart
        </button>
      )}
    </div>
  );
}
