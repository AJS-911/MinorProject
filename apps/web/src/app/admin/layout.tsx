"use client";

import { useEffect, useSyncExternalStore, type ReactNode } from "react";
import { usePathname, useRouter } from "next/navigation";
import AdminNav from "@/components/admin/AdminNav";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { adminFetch, hasAdminToken, subscribeToAdminToken } from "@/lib/adminAuth";
import { useApi } from "@/lib/useApi";

export default function AdminLayout({ children }: { children: ReactNode }) {
  const pathname = usePathname();

  if (pathname === "/admin/login") {
    return <div className="min-h-screen bg-gray-100">{children}</div>;
  }
  return <ProtectedArea>{children}</ProtectedArea>;
}

function ProtectedArea({ children }: { children: ReactNode }) {
  const router = useRouter();
  const loggedIn = useSyncExternalStore(subscribeToAdminToken, hasAdminToken, () => true);
  const { data: admin, error, reload } = useApi<{ username: string }>(loggedIn ? "/api/v1/admin/me" : null, {
    fetcher: adminFetch,
  });

  useEffect(() => {
    if (!loggedIn) {
      router.replace("/admin/login");
    }
  }, [loggedIn, router]);

  if (!loggedIn) {
    return <Loading />;
  }
  if (error) {
    return (
      <div className="mx-auto max-w-xl p-8">
        <ErrorMessage message={error} onRetry={reload} />
      </div>
    );
  }
  if (!admin) {
    return <Loading />;
  }

  return (
    <div className="min-h-screen bg-gray-100">
      <AdminNav username={admin.username} />
      <main className="mx-auto max-w-7xl px-4 py-6">{children}</main>
    </div>
  );
}
