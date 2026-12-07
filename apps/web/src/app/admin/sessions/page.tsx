"use client";

import { useState, type FormEvent } from "react";
import SessionTable from "@/components/admin/SessionTable";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { adminFetch } from "@/lib/adminAuth";
import { useAdminSite } from "@/lib/adminSite";
import type { SessionPage } from "@/lib/adminTypes";
import { formatCount } from "@/lib/format";
import { useApi } from "@/lib/useApi";

const PAGE_SIZE = 20;

export default function AdminSessionsPage() {
  const siteId = useAdminSite();
  const [status, setStatus] = useState("");
  const [searchText, setSearchText] = useState("");
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);

  const params = new URLSearchParams({ page: String(page), limit: String(PAGE_SIZE), site: siteId });
  if (status) params.set("status", status);
  if (search) params.set("search", search);
  const { data, loading, error, reload } = useApi<SessionPage>(`/api/v1/admin/sessions?${params}`, {
    fetcher: adminFetch,
  });

  const totalPages = data ? Math.max(1, Math.ceil(data.total / PAGE_SIZE)) : 1;

  function handleSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSearch(searchText.trim());
    setPage(1);
  }

  return (
    <div className="space-y-6">
      <h1 className="text-2xl font-bold">Sessions</h1>

      <div className="flex flex-wrap items-center gap-4">
        <select
          value={status}
          onChange={(event) => {
            setStatus(event.target.value);
            setPage(1);
          }}
          aria-label="Filter by status"
          className="rounded-md border border-gray-300 bg-white px-3 py-1.5 text-sm"
        >
          <option value="">All statuses</option>
          <option value="active">Active</option>
          <option value="converted">Converted</option>
          <option value="abandoned">Abandoned</option>
        </select>

        <form onSubmit={handleSearch} className="flex gap-2">
          <input
            value={searchText}
            onChange={(event) => setSearchText(event.target.value)}
            placeholder="Session id starts with..."
            pattern="[A-Za-z0-9_]*"
            maxLength={40}
            aria-label="Search by session id"
            className="rounded-md border border-gray-300 px-3 py-1.5 text-sm"
          />
          <button type="submit" className="rounded-md bg-indigo-600 px-3 py-1.5 text-sm text-white hover:bg-indigo-700">
            Search
          </button>
        </form>
      </div>

      <section className="rounded-xl border border-gray-200 bg-white p-5">
        {loading && <Loading />}
        {error && <ErrorMessage message={error} onRetry={reload} />}
        {data && (
          <>
            <p className="mb-3 text-sm text-gray-500">{formatCount(data.total, "session")}</p>
            <SessionTable sessions={data.items} />
            <div className="mt-4 flex items-center justify-between text-sm">
              <button
                onClick={() => setPage(page - 1)}
                disabled={page <= 1}
                className="rounded-md border border-gray-300 px-3 py-1 disabled:opacity-40"
              >
                Previous
              </button>
              <span className="text-gray-500">
                Page {page} of {totalPages}
              </span>
              <button
                onClick={() => setPage(page + 1)}
                disabled={page >= totalPages}
                className="rounded-md border border-gray-300 px-3 py-1 disabled:opacity-40"
              >
                Next
              </button>
            </div>
          </>
        )}
      </section>
    </div>
  );
}
