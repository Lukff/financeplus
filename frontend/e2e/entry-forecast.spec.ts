import { expect, test, type Page } from "@playwright/test";
import { accountRow, goTo, openLedger } from "./helpers";

async function openForecast(page: Page, key: string) {
  await page.keyboard.press(key);
  const dialog = page.getByRole("dialog", { name: "Novo lançamento" });
  await dialog.getByRole("switch", { name: /Previsto/ }).check();
  return dialog;
}

test.beforeEach(async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }, { name: "Inter" }] });
  await goTo(page, "Contas");
});

test("a fixed forecast expense is saved without touching the balance", async ({ page }) => {
  const dialog = await openForecast(page, "g");
  await expect(dialog.getByRole("button", { name: "sempre o mesmo" })).toHaveAttribute("aria-pressed", "true");
  await expect(dialog.getByText("Data prevista")).toBeVisible();
  await expect(dialog.getByRole("button", { name: /^Em 1 semana/ })).toHaveAttribute("aria-pressed", "true");
  await dialog.getByLabel("Quanto").fill("60000");
  await dialog.getByLabel("Descrição").fill("Sinal da decoração");
  await dialog.getByRole("button", { name: /^Em 1 mês/ }).click();
  await expect(dialog.getByText("Sem divisão avançada em previstos")).toBeVisible();
  await dialog.getByRole("button", { name: /^Salvar previsto/ }).click();

  await expect(dialog).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "Previsto de R$ 600,00 salvo" })).toBeVisible();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 1.000,00");
});

test("an estimated forecast income labels its amount as an estimate", async ({ page }) => {
  const dialog = await openForecast(page, "r");
  await dialog.getByRole("button", { name: "uma estimativa" }).click();
  await dialog.getByLabel("Quanto (estimado)").fill("250000");
  await dialog.getByLabel("Foi para").selectOption({ label: "Nubank" });
  await dialog.getByRole("button", { name: /^Salvar previsto/ }).click();

  await expect(page.getByRole("status").filter({ hasText: "Previsto de R$ 2.500,00 salvo" })).toBeVisible();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 1.000,00");
});

test("an unknown amount hides the amount and saves without one", async ({ page }) => {
  const dialog = await openForecast(page, "g");
  await dialog.getByRole("button", { name: "ainda não sei" }).click();
  await expect(dialog.getByLabel("Quanto")).toHaveCount(0);
  await expect(dialog.getByText("conta como zero nas projeções")).toBeVisible();
  await dialog.getByLabel("Descrição").fill("Som e iluminação");
  await dialog.getByRole("button", { name: /^Salvar previsto/ }).click();

  await expect(page.getByRole("status").filter({ hasText: "Previsto salvo, sem valor por enquanto" })).toBeVisible();
});

test("a forecast transfer moves no money until it happens", async ({ page }) => {
  const dialog = await openForecast(page, "t");
  await dialog.getByLabel("Quanto").fill("30000");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Foi para").selectOption({ label: "Inter" });
  await dialog.getByRole("button", { name: /^Salvar previsto/ }).click();

  await expect(page.getByRole("status").filter({ hasText: "Previsto de R$ 300,00 salvo" })).toBeVisible();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 1.000,00");
  await expect(accountRow(page, "Inter")).toContainText("R$ 0,00");
});

test("the next entry starts as a posted one again", async ({ page }) => {
  const dialog = await openForecast(page, "g");
  await dialog.getByRole("button", { name: "Cancelar" }).click();
  await page.keyboard.press("g");
  await expect(page.getByRole("switch", { name: /Previsto/ })).not.toBeChecked();
  await expect(page.getByRole("button", { name: /^Salvar$|^Salvar Enter/ })).toBeVisible();
});
