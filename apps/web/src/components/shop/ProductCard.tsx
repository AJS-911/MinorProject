"use client";

import Link from "next/link";
import ProductImage from "./ProductImage";
import { formatCategory, formatPrice } from "@/lib/format";
import { getMira } from "@/lib/mira/tracker";
import type { Product } from "@/lib/types";

export default function ProductCard({ product }: { product: Product }) {
  return (
    <Link
      href={`/product/${product.product_id}`}
      onClick={() => getMira().track("PRODUCT_CLICK", { product_id: product.product_id })}
      className="group flex flex-col rounded-xl border border-gray-200 bg-white p-3 shadow-sm transition hover:shadow-md"
    >
      <ProductImage category={product.category} name={product.name} className="h-40 w-full" />
      <p className="mt-3 text-xs uppercase tracking-wide text-gray-500">{formatCategory(product.category)}</p>
      <h3 className="mt-1 line-clamp-2 font-medium group-hover:text-indigo-600">{product.name}</h3>
      <div className="mt-auto flex items-center justify-between pt-3">
        <span className="font-semibold">{formatPrice(product.price)}</span>
        <span className="text-sm text-amber-600">★ {product.rating.toFixed(1)}</span>
      </div>
      {product.stock === 0 && <span className="mt-2 text-xs font-medium text-red-600">Out of stock</span>}
    </Link>
  );
}
