import Link from "next/link";
import type { ReactNode } from "react";
import MiraProvider from "@/components/mira/MiraProvider";
import ChatWidget from "@/components/shop/ChatWidget";
import Header from "@/components/shop/Header";

export default function ShopLayout({ children }: { children: ReactNode }) {
  return (
    <MiraProvider>
      <Header />
      <main className="mx-auto max-w-6xl px-4 py-6">{children}</main>
      <ChatWidget />
      <footer className="border-t border-gray-200 py-6 text-center text-sm text-gray-500">
        MIRA Store is a demo shop for the MIRA-Stream project. No real orders or payments are made.{" "}
        <Link href="/admin" className="text-indigo-600 hover:underline">
          Admin dashboard
        </Link>
      </footer>
    </MiraProvider>
  );
}
