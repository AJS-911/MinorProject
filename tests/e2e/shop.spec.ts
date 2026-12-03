import { expect, test } from "@playwright/test";
import { closeInterventionsAutomatically, isEventsResponse } from "./helpers";

test("shopper can search, add to cart and place an order", async ({ page }) => {
  await closeInterventionsAutomatically(page);
  const firstBatch = page.waitForResponse(isEventsResponse, { timeout: 20_000 });

  await page.goto("/");
  await expect(page.getByRole("heading", { name: "All products" })).toBeVisible();

  await page.getByLabel("Search products").fill("bottle");
  await page.getByRole("button", { name: "Search" }).click();
  await expect(page.getByRole("heading", { name: 'Results for "bottle"' })).toBeVisible();

  await page.getByRole("link", { name: /Stainless Steel Water Bottle/ }).click();
  await page.getByRole("button", { name: "Add to cart" }).click();
  await expect(page.getByText("Added to cart.")).toBeVisible();

  expect((await firstBatch).status()).toBe(200);

  await page.getByRole("link", { name: "View cart" }).click();
  await expect(page.getByRole("heading", { name: "Your cart" })).toBeVisible();
  await page.getByRole("link", { name: "Proceed to checkout" }).click();

  await page.getByLabel("UPI (simulated)").check();
  const purchaseBatch = page.waitForResponse(isEventsResponse);
  await page.getByRole("button", { name: "Place order" }).click();

  expect((await purchaseBatch).status()).toBe(200);
  await expect(page.getByRole("heading", { name: "Thank you for your order!" })).toBeVisible();
});

test("a new visit is recorded right away", async ({ page }) => {
  const firstBatch = page.waitForResponse(isEventsResponse, { timeout: 3_000 });
  await page.goto("/");

  const body = await (await firstBatch).json();
  expect(body.accepted).toBeGreaterThan(0);
});

test("events recorded while offline are delivered when the connection returns", async ({ page, context }) => {
  await closeInterventionsAutomatically(page);
  await page.goto("/product/101");
  const addButton = page.getByRole("button", { name: "Add to cart" });
  await expect(addButton).toBeVisible();

  await context.setOffline(true);
  await addButton.click();
  await expect(page.getByText("Added to cart.")).toBeVisible();
  await page.waitForTimeout(2_000);

  const deliveredBatch = page.waitForResponse((response) => isEventsResponse(response) && response.ok(), {
    timeout: 30_000,
  });
  await context.setOffline(false);

  const body = await (await deliveredBatch).json();
  expect(body.accepted).toBeGreaterThan(0);
});
