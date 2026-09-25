"use client";

import Link from "next/link";
import { useEffect } from "react";
import ProductGrid from "./ProductGrid";
import ErrorMessage from "@/components/common/ErrorMessage";
import type { Product } from "@/lib/types";
import { useApi } from "@/lib/useApi";

export default function RelatedProducts({ productId }: { productId: string }) {
  const { data: related, error, reload } = useApi<Product[]>(`/api/v1/products/${productId}/related`);

  useEffect(() => {
    if (related && window.location.hash === "#related") {
      document.getElementById("related")?.scrollIntoView({ behavior: "smooth" });
    }
  }, [related]);

  if (error) {
    return <ErrorMessage message={error} onRetry={reload} />;
  }
  if (!related || related.length === 0) {
    return null;
  }

  const compareIds = [productId, ...related.slice(0, 2).map((product) => product.product_id)];

  return (
    <section id="related" className="mt-12">
      <div className="mb-4 flex items-center justify-between">
        <h2 className="text-xl font-semibold">You may also like</h2>
        <Link href={`/compare?ids=${compareIds.join(",")}`} className="text-sm font-medium text-indigo-600 hover:underline">
          Compare with similar products
        </Link>
      </div>
      <ProductGrid products={related} />
    </section>
  );
}
