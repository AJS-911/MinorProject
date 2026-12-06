"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import SiteSelect from "./SiteSelect";
import { clearAdminToken } from "@/lib/adminAuth";

const links = [
  { href: "/admin", label: "Overview" },
  { href: "/admin/sessions", label: "Sessions" },
  { href: "/admin/learning", label: "Learning" },
  { href: "/admin/settings", label: "Settings" },
  { href: "/admin/model", label: "Model" },
];

export default function AdminNav({ username }: { username: string }) {
  const pathname = usePathname();

  function isActive(href: string) {
    return href === "/admin" ? pathname === href : pathname.startsWith(href);
  }

  return (
    <header className="border-b border-gray-200 bg-white">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-6 px-4 py-3">
        <span className="text-lg font-bold text-indigo-600">MIRA-Stream Admin</span>
        <SiteSelect />
        <nav className="flex gap-4 text-sm">
          {links.map((link) => (
            <Link
              key={link.href}
              href={link.href}
              className={isActive(link.href) ? "font-semibold text-indigo-600" : "text-gray-600 hover:text-gray-900"}
            >
              {link.label}
            </Link>
          ))}
        </nav>
        <div className="ml-auto flex items-center gap-4 text-sm">
          <Link href="/" className="text-gray-600 hover:text-gray-900">
            Back to shop
          </Link>
          <span className="text-gray-400">{username}</span>
          <button onClick={clearAdminToken} className="rounded-md border border-gray-300 px-3 py-1 hover:bg-gray-50">
            Logout
          </button>
        </div>
      </div>
    </header>
  );
}
