import { expect, type Page } from "@playwright/test";

/** Opens the app and enters the preselected ledger ("Pessoal" in the mock data). */
export async function openLedger(page: Page) {
  await page.goto("/");
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
}

/** Goes to a sidebar screen without reloading (the mock data lives in the page). */
export async function goTo(page: Page, name: string) {
  await page.getByRole("link", { name }).click();
}

/** Creates a checking account through the guided dialog, optionally with an opening balance. */
export async function createChecking(page: Page, name: string, openingDigits?: string) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  await page.getByLabel("Nome da conta").fill(name);
  if (openingDigits) await page.getByLabel(/Quanto você tem nela hoje/).fill(openingDigits);
  await page.getByRole("button", { name: "Criar conta" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** The row of an account on the Accounts screen. */
export function accountRow(page: Page, name: string) {
  return page.locator("li.fp-acc").filter({ hasText: name });
}

/** Opens the register of an account from the Accounts screen. */
export async function openRegister(page: Page, name: string) {
  await goTo(page, "Contas");
  await page.getByRole("link", { name: `Abrir o extrato de ${name}` }).click();
  await expect(page.getByRole("heading", { name: `Extrato de ${name}` })).toBeVisible();
}

/** A body row of the register whose text contains `text`. */
export function registerRow(page: Page, text: string | RegExp) {
  return page.getByRole("row").filter({ hasText: text });
}

/**
 * Reconciles the open register against a statement of `statementDigits` (centavos typed as
 * digits) by marking every line, through the real reconcile dialog.
 */
export async function reconcileAll(page: Page, statementDigits: string) {
  await page.getByRole("button", { name: "Conciliar", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: /^Conciliar / });
  await dialog.getByLabel("Saldo final do extrato").fill(statementDigits);
  await dialog.getByRole("button", { name: "Continuar" }).click();
  await dialog.getByRole("button", { name: "Marcar todos" }).click();
  await dialog.getByRole("button", { name: "Concluir conciliação" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}
