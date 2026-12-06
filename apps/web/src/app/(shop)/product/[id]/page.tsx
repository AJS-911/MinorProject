"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useParams } from "next/navigation";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import DeliveryNote from "@/components/shop/DeliveryNote";
import ProductImage from "@/components/shop/ProductImage";
import RelatedProducts from "@/components/shop/RelatedProducts";
import { maxQuantityFor, useCart } from "@/lib/cart";
import { formatCategory, formatPrice } from "@/lib/format";
import { getMira } from "@/lib/mira/tracker";
import type { Product } from "@/lib/types";
import { useApi } from "@/lib/useApi";

export default function ProductPage() {
  const { id } = useParams<{ id: string }>();
  const { data: product, loading, error, reload } = useApi<Product>(`/api/v1/products/${encodeURIComponent(id)}`);

  if (loading) return <Loading />;
  if (error) return <ErrorMessage message={error} onRetry={reload} />;
  if (!product) return null;

  return (
    <div>
      <ProductDetails key={product.product_id} product={product} />
      <RelatedProducts productId={product.product_id} />
    </div>
  );
}

const LOW_STOCK_LIMIT = 10;

function stockText(stock: number) {
  if (stock === 0) return "Out of stock";
  return stock <= LOW_STOCK_LIMIT ? `Only ${stock} left in stock` : "In stock";
}

function stockColor(stock: number) {
  if (stock === 0) return "text-red-600";
  return stock <= LOW_STOCK_LIMIT ? "text-amber-700" : "text-green-700";
}

function ProductDetails({ product }: { product: Product }) {
  const { addItem } = useCart();
  const [quantity, setQuantity] = useState(1);
  const [message, setMessage] = useState("");
  const viewTracked = useRef(false);
  const maxQuantity = maxQuantityFor(product.stock);

  useEffect(() => {
    if (viewTracked.current) {
      return;
    }
    viewTracked.current = true;
    getMira().track("PRODUCT_VIEW", {
      product_id: product.product_id,
      metadata: { category: product.category, price: product.price },
    });
  }, [product]);

  function handleAddToCart() {
    const added = addItem(product, quantity);
    setMessage(added ? "Added to cart." : "You already have the maximum quantity of this item in your cart.");
  }

  return (
    <div className="grid gap-8 md:grid-cols-2">
      <ProductImage category={product.category} name={product.name} className="h-80 w-full" />
      <div>
        <p className="text-sm uppercase tracking-wide text-gray-500">{formatCategory(product.category)}</p>
        <h1 className="mt-1 text-3xl font-bold">{product.name}</h1>
        <p className="mt-2 text-amber-600">★ {product.rating.toFixed(1)}</p>
        <p className="mt-4 text-2xl font-semibold">{formatPrice(product.price)}</p>
        <p className="mt-4 text-gray-700">{product.description}</p>
        <p className={`mt-4 text-sm ${stockColor(product.stock)}`}>{stockText(product.stock)}</p>
        {product.stock > 0 && <DeliveryNote />}

        {product.stock > 0 && (
          <div className="mt-6 flex items-center gap-3">
            <label className="flex items-center gap-2 text-sm">
              Qty
              <select
                value={quantity}
                onChange={(event) => setQuantity(Number(event.target.value))}
                className="rounded-md border border-gray-300 bg-white px-2 py-1"
              >
                {Array.from({ length: maxQuantity }, (_, index) => index + 1).map((value) => (
                  <option key={value} value={value}>
                    {value}
                  </option>
                ))}
              </select>
            </label>
            <button
              onClick={handleAddToCart}
              className="rounded-lg bg-indigo-600 px-5 py-2 font-medium text-white hover:bg-indigo-700"
            >
              Add to cart
            </button>
          </div>
        )}
        {product.stock === 0 && (
          <button disabled className="mt-6 cursor-not-allowed rounded-lg bg-gray-300 px-5 py-2 font-medium text-gray-600">
            Out of stock
          </button>
        )}

        {message && (
          <p className="mt-4 text-sm">
            {message}{" "}
            <Link href="/cart" className="font-medium text-indigo-600 hover:underline">
              View cart
            </Link>
          </p>
        )}
      </div>
    </div>
  );
}
