import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const apiUrl = process.env.API_URL ?? "http://localhost:8080";
const username = process.env.ADMIN_USERNAME ?? "";
const password = process.env.ADMIN_PASSWORD ?? "";

type SiteSettings = {
  demo_mode: boolean;
  selection: string;
  actions: Record<string, boolean>;
  coupon: { daily_budget: number };
};

type Site = {
  site_id: string;
  name: string;
  webhook_url: string;
  settings: SiteSettings;
};

let token = "";
let original: Site;

test.describe.configure({ mode: "serial" });

test.beforeAll(async ({ request }) => {
  test.skip(!username || !password, "set ADMIN_USERNAME and ADMIN_PASSWORD to run the retention tests");
  const login = await request.post(`${apiUrl}/api/v1/admin/login`, { data: { username, password } });
  token = (await login.json()).token;
  const sites = await request.get(`${apiUrl}/api/v1/admin/sites`, { headers: { Authorization: `Bearer ${token}` } });
  original = ((await sites.json()) as Site[]).find((site) => site.site_id === "demo") as Site;
});

test.afterAll(async ({ request }) => {
  if (token) {
    await saveSettings(request, original.settings);
  }
});

async function saveSettings(request: APIRequestContext, settings: SiteSettings) {
  const response = await request.put(`${apiUrl}/api/v1/admin/sites/demo`, {
    headers: { Authorization: `Bearer ${token}` },
    data: { name: original.name, settings, webhook_url: original.webhook_url },
  });
  expect(response.ok()).toBeTruthy();
}

async function onlyAction(request: APIRequestContext, interventionType: string) {
  const settings: SiteSettings = structuredClone(original.settings);
  settings.demo_mode = true;
  settings.selection = "rules";
  settings.coupon.daily_budget = 10_000_000;
  for (const key of Object.keys(settings.actions)) {
    settings.actions[key] = key === interventionType;
  }
  await saveSettings(request, settings);
}

async function addToCart(page: Page, productName: string) {
  await page.goto("/");
  await page.getByRole("link", { name: new RegExp(productName) }).first().click();
  await page.getByRole("button", { name: "Add to cart" }).click();
  await expect(page.getByText("Added to cart.")).toBeVisible();
}

async function moveTowardsTheTabs(page: Page) {
  await page.waitForTimeout(500);
  await page.evaluate(() => document.documentElement.dispatchEvent(new MouseEvent("mouseleave", { clientY: -1 })));
}

function popup(page: Page) {
  return page.locator('[aria-labelledby="intervention-title"]');
}

test("exit intent offers a coupon that checkout applies", async ({ page, request }) => {
  await onlyAction(request, "COUPON");
  await addToCart(page, "Wireless Bluetooth Earbuds");
  await page.getByRole("link", { name: "View cart" }).click();
  await moveTowardsTheTabs(page);

  await expect(popup(page)).toBeVisible({ timeout: 15_000 });
  await expect(popup(page).getByText(/^SAVE\d+-/)).toBeVisible();
  await popup(page).getByRole("button", { name: "Apply at checkout" }).click();

  await expect(page.getByText(/saves you/)).toBeVisible();
  await page.getByLabel("UPI (simulated)").check();
  await page.getByRole("button", { name: "Place order" }).click();
  await expect(page.getByRole("heading", { name: "Thank you for your order!" })).toBeVisible();
  await expect(page.getByText(/^Coupon SAVE\d+-/)).toBeVisible();
});

test("a shopper can save the cart and open it on another device", async ({ page, browser, request }) => {
  await onlyAction(request, "SAVE_CART");
  await addToCart(page, "Stainless Steel Water Bottle");
  await moveTowardsTheTabs(page);

  await expect(popup(page)).toBeVisible({ timeout: 15_000 });
  await popup(page).getByRole("button", { name: "Save my cart" }).click();
  await popup(page).getByRole("button", { name: "Save cart" }).click();
  await expect(popup(page).getByText("Your cart is saved for 7 days.")).toBeVisible();
  const link = await popup(page).locator(".font-mono").innerText();

  const otherDevice = await browser.newPage();
  await otherDevice.goto(link);
  await otherDevice.getByRole("button", { name: "Put these items in my cart" }).click();
  await expect(otherDevice.getByRole("heading", { name: "Your cart" })).toBeVisible();
  await expect(otherDevice.getByRole("link", { name: "Stainless Steel Water Bottle" })).toBeVisible();
  await otherDevice.close();
});

test("MIRA opens the store's own help chat at checkout", async ({ page, request }) => {
  await onlyAction(request, "HELP_CHAT");
  await addToCart(page, "Running Shoes");
  await page.getByRole("link", { name: "View cart" }).click();
  await page.getByRole("link", { name: "Proceed to checkout" }).click();
  await expect(page.getByRole("heading", { name: "Checkout" })).toBeVisible();
  await moveTowardsTheTabs(page);

  const chat = page.getByRole("dialog", { name: "Store help chat" });
  await expect(chat).toBeVisible({ timeout: 15_000 });
  await chat.getByRole("button", { name: "Returns" }).click();
  await expect(chat.getByText(/within 7 days/)).toBeVisible();
});

test("free shipping add-ons can be added from the popup", async ({ page, request }) => {
  await onlyAction(request, "FREE_SHIPPING_PROGRESS");
  await addToCart(page, "Stainless Steel Water Bottle");
  await moveTowardsTheTabs(page);

  await expect(popup(page)).toBeVisible({ timeout: 15_000 });
  await expect(popup(page).locator("#intervention-title")).toHaveText(/away from free shipping/);
  await popup(page).getByRole("button", { name: "Add" }).first().click();
  await expect(page.locator('header a[href="/cart"] span')).toHaveText("2");
});
