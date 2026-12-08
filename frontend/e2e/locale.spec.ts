import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

const lang = (page: import("@playwright/test").Page) => page.locator("html");

test("switches the UI language to English and persists across reload", async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 200000 }],
    entries: [{ amount: 76544, description: "Supermercado", account: "Nubank", date: "2026-10-20" }],
  });

  await expect(lang(page)).toHaveAttribute("lang", "pt-BR");

  await goTo(page, "Configurações");
  await page.getByRole("tab", { name: "Este computador" }).click();
  const group = page.getByRole("group", { name: "Idioma" });
  await expect(group.getByRole("button", { name: "Português (Brasil)" })).toHaveAttribute("aria-pressed", "true");

  await group.getByRole("button", { name: "English" }).click();
  await expect(lang(page)).toHaveAttribute("lang", "en");
  await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Main navigation" })).toBeVisible();

  // Numbers and dates format in English (10/20/2026, R$ 1,234.56).
  await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Accounts" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Accounts" })).toBeVisible();
  await expect(page.getByText(/1,234\.56/).first()).toBeVisible();

  await page.getByRole("link", { name: "Open register for Nubank" }).click();
  await expect(page.getByRole("heading", { name: "Nubank register" })).toBeVisible();
  await expect(page.getByText("10/20/2026")).toBeVisible();

  // Reloading keeps English on the ledger picker and inside the ledger.
  await page.reload();
  await expect(lang(page)).toHaveAttribute("lang", "en");
  await expect(page.getByRole("heading", { level: 1, name: "Which profile would you like to open?" })).toBeVisible();
  await page.getByRole("button", { name: "Open profile Pessoal" }).click();
  await expect(page.getByRole("navigation", { name: "Main navigation" })).toBeVisible();
  await expect(lang(page)).toHaveAttribute("lang", "en");

  // Switching back to PT-BR works immediately.
  await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Settings" }).click();
  await page.getByRole("tab", { name: "This computer" }).click();
  await page.getByRole("group", { name: "Language" }).getByRole("button", { name: "Português (Brasil)" }).click();
  await expect(lang(page)).toHaveAttribute("lang", "pt-BR");
  await expect(page.getByRole("heading", { level: 1, name: "Configurações" })).toBeVisible();
});

test("a profile can use another language, never on the start screen", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Configurações");
  const card = page.getByTestId("settings-profile-locale");
  await card.getByRole("switch").click();
  await card.getByRole("button", { name: "English" }).click();
  await expect(lang(page)).toHaveAttribute("lang", "en");

  await page.reload();
  await expect(lang(page)).toHaveAttribute("lang", "pt-BR");
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await expect(lang(page)).toHaveAttribute("lang", "en");
});
