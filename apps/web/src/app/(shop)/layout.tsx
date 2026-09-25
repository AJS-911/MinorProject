import type { ReactNode } from "react";
import MiraProvider from "@/components/mira/MiraProvider";
import Header from "@/components/shop/Header";

export default function ShopLayout({ children }: { children: ReactNode }) {
  return (
    <MiraProvider>
      <Header />
      <main className="mx-auto max-w-6xl px-4 py-6">{children}</main>
      <footer className="border-t border-gray-200 py-6 text-center text-sm text-gray-500">
        MIRA Store is a demo shop for the MIRA-Stream project. No real orders or payments are made.
      </footer>
    </MiraProvider>
  );
}
