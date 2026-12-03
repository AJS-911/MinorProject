"use client";

import Link from "next/link";
import ProductImage from "./ProductImage";
import { maxQuantityFor, useCart } from "@/lib/cart";
import { formatPrice } from "@/lib/format";
import type { CartItem } from "@/lib/types";

export default function CartItemRow({ item }: { item: CartItem }) {
  const { updateQuantity, removeItem } = useCart();

  return (
    <li className="flex gap-4 py-4">
      <ProductImage category={item.category} name={item.name} className="h-16 w-16 shrink-0 sm:h-20 sm:w-20" />
      <div className="min-w-0 flex-1">
        <div className="flex items-start justify-between gap-2">
          <Link href={`/product/${item.product_id}`} className="font-medium hover:text-indigo-600">
            {item.name}
          </Link>
          <p className="font-semibold">{formatPrice(item.price * item.quantity)}</p>
        </div>
        <p className="text-sm text-gray-500">{formatPrice(item.price)} each</p>
        <div className="mt-2 flex items-center gap-2">
          <button
            onClick={() => updateQuantity(item.product_id, item.quantity - 1)}
            disabled={item.quantity <= 1}
            aria-label="Decrease quantity"
            className="h-8 w-8 rounded border border-gray-300 disabled:opacity-40"
          >
            -
          </button>
          <span className="w-6 text-center">{item.quantity}</span>
          <button
            onClick={() => updateQuantity(item.product_id, item.quantity + 1)}
            disabled={item.quantity >= maxQuantityFor(item.stock)}
            aria-label="Increase quantity"
            className="h-8 w-8 rounded border border-gray-300 disabled:opacity-40"
          >
            +
          </button>
          <button onClick={() => removeItem(item.product_id)} className="ml-4 text-sm text-red-600 hover:underline">
            Remove
          </button>
        </div>
      </div>
    </li>
  );
}
