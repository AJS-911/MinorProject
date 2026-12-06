import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { expect, test } from "@playwright/test";

const apiUrl = process.env.API_URL ?? "http://localhost:8080";
const webUrl = process.env.WEB_URL ?? "http://localhost:3000";
const username = process.env.ADMIN_USERNAME ?? "";
const password = process.env.ADMIN_PASSWORD ?? "";
const siteName = "E2E Partner Store";

type Site = { site_id: string; site_key: string; name: string; settings: Record<string, unknown> & { actions: Record<string, boolean> } };

let partnerServer: Server;
let partnerOrigin = "";
let partnerPage = "";

test.beforeAll(async () => {
  partnerServer = createServer((_, response) => {
    response.writeHead(200, { "Content-Type": "text/html" });
    response.end(partnerPage);
  });
  await new Promise<void>((resolve) => partnerServer.listen(0, "127.0.0.1", resolve));
  partnerOrigin = `http://127.0.0.1:${(partnerServer.address() as AddressInfo).port}`;
});

test.afterAll(() => {
  partnerServer.close();
});

test("another store can use MIRA with one script tag", async ({ page, request }) => {
  test.skip(!username || !password, "set ADMIN_USERNAME and ADMIN_PASSWORD to run the embed test");
  const login = await request.post(`${apiUrl}/api/v1/admin/login`, { data: { username, password } });
  const headers = { Authorization: `Bearer ${(await login.json()).token}` };

  await request.post(`${apiUrl}/api/v1/admin/sites`, { headers, data: { name: siteName, allowed_origins: [partnerOrigin] } });
  const sites = (await (await request.get(`${apiUrl}/api/v1/admin/sites`, { headers })).json()) as Site[];
  const site = sites.find((candidate) => candidate.name === siteName) as Site;
  const settings = { ...site.settings, demo_mode: true, selection: "rules" };
  settings.actions = Object.fromEntries(Object.keys(site.settings.actions).map((key) => [key, key === "REMINDER"]));
  const saved = await request.put(`${apiUrl}/api/v1/admin/sites/${site.site_id}`, {
    headers,
    data: { name: siteName, allowed_origins: [partnerOrigin], settings, webhook_url: "" },
  });
  expect(saved.ok()).toBeTruthy();

  partnerPage = `<!doctype html><html><body><h1>Partner store</h1>
    <script src="${webUrl}/mira.js" data-site-key="${site.site_key}" data-api="${apiUrl}"></script></body></html>`;
  await page.goto(`${partnerOrigin}/books`);
  await page.waitForFunction(() => window.mira !== undefined);

  const decision = page.evaluate(
    () => new Promise((resolve) => window.addEventListener("mira:intervention", (event) => resolve((event as CustomEvent).detail.type))),
  );
  await page.evaluate(async () => {
    await window.mira?.track("PRODUCT_VIEW", { product_id: "b1", metadata: { category: "books", price: 450 } });
    await window.mira?.track("ADD_TO_CART", { product_id: "b1", metadata: { quantity: 1, cart_items: 1, cart_value: 450 } });
    document.documentElement.dispatchEvent(new MouseEvent("mouseleave", { clientY: -1 }));
  });

  expect(await decision).toBe("REMINDER");
  const popup = page.getByRole("dialog", { name: "Your items are waiting" });
  await expect(popup).toBeVisible();
  await popup.getByRole("button", { name: "Close" }).click();
  await expect(popup).toBeHidden();
});
