"use client";

import Link from "next/link";
import { Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import ProductImage from "@/components/shop/ProductImage";
import { useCart } from "@/lib/cart";
import { formatCategory, formatPrice } from "@/lib/format";
import type { Product } from "@/lib/types";
import { useApi } from "@/lib/useApi";

export default function ComparePage() {
  return (
    <Suspense fallback={<Loading />}>
      <Comparison />
    </Suspense>
  );
}

function Comparison() {
  const searchParams = useSearchParams();
  const ids = (searchParams.get("ids") ?? "").split(",").filter(Boolean).slice(0, 4);
  const canCompare = ids.length >= 2;
  const { data: products, loading, error, reload } = useApi<Product[]>(
    canCompare ? `/api/v1/products?ids=${ids.map(encodeURIComponent).join(",")}` : null,
  );

  if (!canCompare || (products && products.length < 2)) {
    return (
      <div className="rounded-xl border border-gray-200 bg-white p-10 text-center">
        <p className="font-medium">Pick at least two products to compare.</p>
        <Link href="/" className="mt-2 inline-block text-indigo-600 hover:underline">
          Browse products
        </Link>
      </div>
    );
  }

  if (loading) return <Loading />;
  if (error) return <ErrorMessage message={error} onRetry={reload} />;
  if (!products) return null;

  return (
    <div>
      <h1 className="mb-6 text-2xl font-bold">Compare products</h1>
      <CompareTable products={products} />
    </div>
  );
}

function CompareTable({ products }: { products: Product[] }) {
  const { addItem } = useCart();
  const [addedIds, setAddedIds] = useState<string[]>([]);

  function handleAdd(product: Product) {
    if (addItem(product, 1)) {
      setAddedIds((current) => [...current, product.product_id]);
    }
  }

  const rows: { label: string; value: (product: Product) => string }[] = [
    { label: "Price", value: (product) => formatPrice(product.price) },
    { label: "Rating", value: (product) => `★ ${product.rating.toFixed(1)}` },
    { label: "Category", value: (product) => formatCategory(product.category) },
    { label: "Availability", value: (product) => (product.stock > 0 ? `${product.stock} in stock` : "Out of stock") },
    { label: "Description", value: (product) => product.description },
  ];

  return (
    <div className="overflow-x-auto rounded-xl border border-gray-200 bg-white">
      <table className="w-full text-left text-sm">
        <thead>
          <tr>
            <th className="w-32 p-4" />
            {products.map((product) => (
              <th key={product.product_id} className="p-4 align-top">
                <ProductImage category={product.category} name={product.name} className="h-28 w-full" />
                <Link href={`/product/${product.product_id}`} className="mt-2 block font-semibold hover:text-indigo-600">
                  {product.name}
                </Link>
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {rows.map((row) => (
            <tr key={row.label}>
              <th className="p-4 font-medium text-gray-500">{row.label}</th>
              {products.map((product) => (
                <td key={product.product_id} className="p-4 align-top">
                  {row.value(product)}
                </td>
              ))}
            </tr>
          ))}
          <tr>
            <th className="p-4" />
            {products.map((product) => (
              <td key={product.product_id} className="p-4">
                {addedIds.includes(product.product_id) ? (
                  <Link href="/cart" className="text-sm font-medium text-green-700 hover:underline">
                    Added. View cart
                  </Link>
                ) : (
                  <button
                    onClick={() => handleAdd(product)}
                    disabled={product.stock === 0}
                    className="rounded-lg bg-indigo-600 px-4 py-2 text-white hover:bg-indigo-700 disabled:bg-gray-300"
                  >
                    Add to cart
                  </button>
                )}
              </td>
            ))}
          </tr>
        </tbody>
      </table>
    </div>
  );
}
