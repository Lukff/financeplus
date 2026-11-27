import { expect, test } from "@playwright/test";
import { openLedger } from "./helpers";

test("the app's own title bar: brand and window buttons everywhere, the command only inside a ledger", async ({
  page,
}) => {
  await page.goto("/");
  const bar = page.getByRole("banner", { name: "Barra de título" });

  // Ledger picker: window buttons, no command (nothing to search yet).
  await expect(bar).toBeVisible();
  await expect(bar.getByRole("button", { name: "Minimizar" })).toBeVisible();
  await expect(bar.getByRole("button", { name: "Fechar" })).toBeVisible();
  await expect(bar.getByRole("button", { name: /Buscar ou executar um comando/ })).toHaveCount(0);
  await expect(page).toHaveTitle("FinancePlus");

  await openLedger(page);
  await expect(page).toHaveTitle("FinancePlus · Pessoal");

  // The command opens the command bar, showing the shortcut in effect.
  const command = bar.getByRole("button", { name: /Buscar ou executar um comando/ });
  await expect(command).toContainText("Ctrl K");
  await command.click();
  await expect(page.getByRole("combobox", { name: "Barra de comandos" })).toBeFocused();
  await page.keyboard.press("Escape");

  // Maximize swaps to Restaurar and back (the mock shell only flips the state).
  await bar.getByRole("button", { name: "Maximizar" }).click();
  await bar.getByRole("button", { name: "Restaurar" }).click();
  await expect(bar.getByRole("button", { name: "Maximizar" })).toBeVisible();

  // The bar takes its height off the page: nothing scrolls the document.
  const scrolls = await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight);
  expect(scrolls).toBe(false);
});
