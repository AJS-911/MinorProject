"use client";

import { adminFetch } from "@/lib/adminAuth";
import { selectSite, useAdminSite } from "@/lib/adminSite";
import type { Site } from "@/lib/adminTypes";
import { useApi } from "@/lib/useApi";

export default function SiteSelect() {
  const siteId = useAdminSite();
  const { data: sites } = useApi<Site[]>("/api/v1/admin/sites", { fetcher: adminFetch, refreshMs: 30000 });

  return (
    <select
      value={siteId}
      onChange={(event) => selectSite(event.target.value)}
      aria-label="Site"
      className="rounded-md border border-gray-300 bg-white px-2 py-1 text-sm"
    >
      {sites ? (
        sites.map((site) => (
          <option key={site.site_id} value={site.site_id}>
            {site.name}
          </option>
        ))
      ) : (
        <option value={siteId}>{siteId}</option>
      )}
    </select>
  );
}
