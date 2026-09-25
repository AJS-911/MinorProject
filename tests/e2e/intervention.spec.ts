import { expect, test, type Page } from "@playwright/test";

async function browseAndAddToCart(page: Page) {
  await page.goto("/");
  await page.getByRole("link", { name: /Wireless Bluetooth Earbuds/ }).click();
  await page.getByRole("button", { name: "Add to cart" }).click();
  await page.getByRole("link", { name: "MIRA Store" }).click();
  await page.getByRole("link", { name: /Smart Fitness Band/ }).click();
}

function interventionPopup(page: Page) {
  return page.locator('[aria-labelledby="intervention-title"]');
}

test("a hesitating shopper sees an intervention and can act on it", async ({ page }) => {
  await browseAndAddToCart(page);

  const popup = interventionPopup(page);
  await expect(popup).toBeVisible({ timeout: 45_000 });
  const urlBefore = page.url();

  await popup.getByRole("button").last().click();

  await expect(popup).toBeHidden();
  await expect(page).not.toHaveURL(urlBefore);
});

test("dismissing an intervention hides it", async ({ page }) => {
  await browseAndAddToCart(page);

  const popup = interventionPopup(page);
  await expect(popup).toBeVisible({ timeout: 45_000 });
  await popup.getByRole("button", { name: "Close" }).click();

  await expect(popup).toBeHidden();
});
