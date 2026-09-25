import type { Page, Response } from "@playwright/test";

export async function closeInterventionsAutomatically(page: Page) {
  await page.addLocatorHandler(page.getByRole("button", { name: "Close" }), async (closeButton) => {
    await closeButton.click();
  });
}

export function isEventsResponse(response: Response) {
  return response.url().includes("/api/v1/events") && response.request().method() === "POST";
}
