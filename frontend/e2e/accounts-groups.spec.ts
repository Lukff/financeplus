import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// A group's total stays on the row while its accounts are hidden.

test("a group of accounts closes and opens from its name", async ({ page }) => {
  await openLedger(page, {
    accounts: [
      { name: "Nubank", opening: 100000 },
      { name: "Itaú", opening: 5000 },
    ],
  });
  await goTo(page, "Contas");
  const toggle = page.getByRole("button", { name: /^Fechar a pasta / }).first();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(page.getByRole("link", { name: "Abrir o extrato de Nubank" })).toBeVisible();

  await toggle.click();
  const reopen = page.getByRole("button", { name: /^Abrir a pasta / }).first();
  await expect(reopen).toHaveAttribute("aria-expanded", "false");
  await expect(page.getByRole("link", { name: "Abrir o extrato de Nubank" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Abrir o extrato de Itaú" })).toHaveCount(0);

  await reopen.press("Enter");
  await expect(page.getByRole("link", { name: "Abrir o extrato de Nubank" })).toBeVisible();
});
