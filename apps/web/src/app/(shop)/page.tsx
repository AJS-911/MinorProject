"use client";

import Link from "next/link";
import { Suspense } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import CategoryFilter from "@/components/shop/CategoryFilter";
import ProductGrid from "@/components/shop/ProductGrid";
import SortSelect from "@/components/shop/SortSelect";
import { formatCategory } from "@/lib/format";
import type { Product } from "@/lib/types";
import { useApi } from "@/lib/useApi";

export default function CatalogPage() {
  return (
    <Suspense fallback={<Loading />}>
      <Catalog />
    </Suspense>
  );
}

function Catalog() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const query = searchParams.get("q") ?? "";
  const category = searchParams.get("category") ?? "";
  const sort = searchParams.get("sort") ?? "relevance";

  const apiParams = new URLSearchParams({ sort });
  if (query) apiParams.set("q", query);
  if (category) apiParams.set("category", category);
  const { data: products, loading, error, reload } = useApi<Product[]>(`/api/v1/products?${apiParams}`);

  function updateParams(changes: Record<string, string>) {
    const params = new URLSearchParams(searchParams.toString());
    for (const [key, value] of Object.entries(changes)) {
      if (value) params.set(key, value);
      else params.delete(key);
    }
    const queryString = params.toString();
    router.push(queryString ? `/?${queryString}` : "/");
  }

  let heading = "All products";
  if (query) heading = `Results for "${query}"`;
  else if (category) heading = formatCategory(category);

  return (
    <div>
      <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-2xl font-bold">{heading}</h1>
        <SortSelect value={sort} onChange={(value) => updateParams({ sort: value === "relevance" ? "" : value })} />
      </div>
      <div className="mb-6">
        <CategoryFilter selected={category} onSelect={(value) => updateParams({ category: value })} />
      </div>

      {loading && <Loading />}
      {error && <ErrorMessage message={error} onRetry={reload} />}
      {products && products.length === 0 && (
        <div className="rounded-xl border border-gray-200 bg-white p-10 text-center">
          <p className="font-medium">No products match your search.</p>
          <Link href="/" className="mt-2 inline-block text-indigo-600 hover:underline">
            Clear filters
          </Link>
        </div>
      )}
      {products && products.length > 0 && <ProductGrid products={products} />}
    </div>
  );
}
