"use client";

import Link from "next/link";
import { Suspense } from "react";
import SearchBar from "./SearchBar";
import { useCart } from "@/lib/cart";

export default function Header() {
  const { itemCount } = useCart();

  return (
    <header className="sticky top-0 z-10 border-b border-gray-200 bg-white">
      <div className="mx-auto flex max-w-6xl items-center gap-4 px-4 py-3">
        <Link href="/" className="text-xl font-bold text-indigo-600">
          MIRA Store
        </Link>
        <div className="flex flex-1 justify-center">
          <Suspense fallback={null}>
            <SearchBar />
          </Suspense>
        </div>
        <Link href="/cart" className="flex items-center gap-2 font-medium hover:text-indigo-600">
          Cart
          <span className="rounded-full bg-indigo-600 px-2 py-0.5 text-xs text-white">{itemCount}</span>
        </Link>
      </div>
    </header>
  );
}
