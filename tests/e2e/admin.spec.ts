import { expect, test } from "@playwright/test";

const username = process.env.ADMIN_USERNAME ?? "";
const password = process.env.ADMIN_PASSWORD ?? "";

test("admin can log in and browse the dashboard", async ({ page }) => {
  test.skip(!username || !password, "set ADMIN_USERNAME and ADMIN_PASSWORD to run the admin test");

  await page.goto("/admin");
  await expect(page).toHaveURL(/\/admin\/login/);

  await page.getByLabel("Username").fill(username);
  await page.getByLabel("Password").fill("wrong-password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByText("Wrong username or password.")).toBeVisible();

  await page.getByLabel("Password").fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
  await expect(page.getByText("Risk score distribution")).toBeVisible();

  await page.getByRole("link", { name: "Sessions", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sessions" })).toBeVisible();
  await page.locator("tbody a").first().click();
  await expect(page.getByText("Risk over time")).toBeVisible();

  await page.getByRole("link", { name: "Learning", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Which interventions work" })).toBeVisible();

  await page.getByRole("link", { name: "Settings", exact: true }).click();
  await expect(page.getByRole("heading", { name: /Settings for/ })).toBeVisible();
  await expect(page.getByText("Webhook secret and deliveries")).toBeVisible();

  await page.getByRole("link", { name: "Model", exact: true }).click();
  await expect(page.getByText("Model comparison")).toBeVisible();

  await page.getByRole("button", { name: "Logout" }).click();
  await expect(page).toHaveURL(/\/admin\/login/);
});
