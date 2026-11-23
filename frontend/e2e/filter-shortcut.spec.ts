import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

test.beforeEach(async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    entries: [{ amount: 1500, description: "Padaria" }],
  });
});

test("Ctrl+F focuses the text filter of a register and selects what is typed there", async ({ page }) => {
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank" }).click();
  const filter = page.locator("main input[data-filter-text]");
  await expect(filter).toBeVisible();
  await page.locator("main").click({ position: { x: 5, y: 5 } });
  await page.keyboard.press("Control+f");
  await expect(filter).toBeFocused();
  await page.keyboard.type("pad");
  await page.locator("main").click({ position: { x: 5, y: 5 } });
  await page.keyboard.press("Control+f");
  await expect(filter).toBeFocused();
  expect(await filter.evaluate((el: HTMLInputElement) => [el.selectionStart, el.selectionEnd])).toEqual([0, 3]);
});

test("Ctrl+F focuses the filter of Todos os lançamentos", async ({ page }) => {
  await page.evaluate(() => (window.location.hash = "#/lancamentos"));
  const filter = page.locator("main input[data-filter-text]");
  await expect(filter).toBeVisible();
  await page.keyboard.press("Control+f");
  await expect(filter).toBeFocused();
});

test("outside the registers Ctrl+F is still kept from the webview's own find bar", async ({ page }) => {
  await page.evaluate(() => {
    (window as unknown as { findBlocked?: boolean }).findBlocked = false;
    window.addEventListener("keydown", (e) => {
      if (e.key === "f") (window as unknown as { findBlocked?: boolean }).findBlocked = e.defaultPrevented;
    });
  });
  await page.keyboard.press("Control+f");
  expect(await page.evaluate(() => (window as unknown as { findBlocked?: boolean }).findBlocked)).toBe(true);
});

test("outside the registers Ctrl+F is not a command of the bar", async ({ page }) => {
  await page.keyboard.press("Control+k");
  await page.getByTestId("command-bar").getByRole("combobox").pressSequentially("filtro");
  await expect(page.getByTestId("command-bar").getByRole("option", { name: /filtro de texto/ })).toHaveCount(0);
});
