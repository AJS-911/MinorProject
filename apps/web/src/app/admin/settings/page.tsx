"use client";

import IntegrationPanel from "@/components/admin/IntegrationPanel";
import NewSiteForm from "@/components/admin/NewSiteForm";
import ProductFeedPanel from "@/components/admin/ProductFeedPanel";
import SiteSettingsForm from "@/components/admin/SiteSettingsForm";
import WebhookPanel from "@/components/admin/WebhookPanel";
import ErrorMessage from "@/components/common/ErrorMessage";
import Loading from "@/components/common/Loading";
import { adminFetch } from "@/lib/adminAuth";
import { useAdminSite } from "@/lib/adminSite";
import type { CatalogEntry, Site } from "@/lib/adminTypes";
import { useApi } from "@/lib/useApi";

export default function AdminSettingsPage() {
  const siteId = useAdminSite();
  const sites = useApi<Site[]>("/api/v1/admin/sites", { fetcher: adminFetch });
  const catalog = useApi<CatalogEntry[]>("/api/v1/admin/actions", { fetcher: adminFetch });

  if (sites.loading || catalog.loading) return <Loading />;
  if (sites.error || catalog.error) return <ErrorMessage message={sites.error || catalog.error} onRetry={sites.reload} />;
  if (!sites.data || !catalog.data) return null;

  const site = sites.data.find((candidate) => candidate.site_id === siteId) ?? sites.data[0];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold">Settings for {site.name}</h1>
        <p className="text-sm text-gray-500">
          Choose which interventions MIRA may use on this site and how your platform receives them.
        </p>
      </div>
      <SiteSettingsForm key={site.site_id} site={site} catalog={catalog.data} onSaved={sites.reload} />
      <IntegrationPanel site={site} />
      <WebhookPanel key={`hooks-${site.site_id}`} site={site} onChanged={sites.reload} />
      {site.site_id !== "demo" && <ProductFeedPanel key={`feed-${site.site_id}`} siteId={site.site_id} />}
      <NewSiteForm onCreated={sites.reload} />
    </div>
  );
}
