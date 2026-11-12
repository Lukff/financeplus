import { readFileSync } from "node:fs";
import { expect, type Locator, type Page } from "@playwright/test";

/** Opens the app and enters the preselected ledger ("Pessoal" in the mock data). */
export async function openLedger(page: Page) {
  await page.goto("/");
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
}

/** Screens that became tabs of a sidebar item (UX1-S14): the item and the tab to open. */
const TABS: Record<string, { item: string; tab: string }> = {
  Agendados: { item: "Planejar", tab: "Contas fixas" },
  Orçamentos: { item: "Planejar", tab: "Orçamento" },
  Tags: { item: "Organizar", tab: "Tags" },
  Favorecidos: { item: "Organizar", tab: "Favorecidos" },
  Regras: { item: "Organizar", tab: "Regras" },
};

/**
 * Goes to a sidebar screen (or "Importar", from the Contas list) without reloading (the mock data lives in the page). The old names of
 * the screens that are now tabs (Agendados, Orçamentos, Tags, Favorecidos, Regras) open that tab.
 */
export async function goTo(page: Page, name: string) {
  if (name === "Importar") {
    // The importer has no sidebar item (UX1-S15): it opens from the Contas list.
    await page.getByRole("link", { name: "Contas" }).click();
    await page.getByRole("button", { name: "Importar extrato" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Importar extrato" })).toBeVisible();
    return;
  }
  const tabbed = TABS[name];
  if (!tabbed) {
    await page.getByRole("link", { name }).click();
    return;
  }
  await page.getByRole("link", { name: tabbed.item }).click();
  await page.getByRole("tab", { name: tabbed.tab, exact: true }).click();
}

/** Creates a checking account through the guided dialog, optionally with an opening balance. */
export async function createChecking(page: Page, name: string, openingDigits?: string) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  await page.getByLabel("Nome", { exact: true }).fill(name);
  if (openingDigits) await page.getByLabel(/Quanto tem nela hoje/).fill(openingDigits);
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
  await page.getByRole("link", { name: `Abrir o extrato de ${name}`, exact: true }).click();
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

// ---------- import screen (synthetic Nubank OFX samples of testdata/importers/ofx) ----------

export const sample = (name: string) => readFileSync(new URL(`../../testdata/importers/ofx/${name}`, import.meta.url));
export const ACCOUNT = "nubank-account.ofx";
export const CARD = "nubank-card.ofx";

/** Drops a file on the import screen, like dragging it from the file manager. */
export async function dropFile(page: Page, name: string, content: Buffer | string) {
  const b64 = Buffer.from(content).toString("base64");
  const transfer = await page.evaluateHandle(
    ({ name, b64 }) => {
      const dt = new DataTransfer();
      dt.items.add(new File([Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))], name));
      return dt;
    },
    { name, b64 },
  );
  await page.locator(".flow").dispatchEvent("drop", { dataTransfer: transfer });
}

export async function createCard(page: Page, name: string) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  await page.getByRole("button", { name: "Cartão de crédito" }).click();
  await page.getByLabel("Nome", { exact: true }).fill(name);
  await page.getByRole("button", { name: "Criar conta" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** Drops the file, picks the target account and opens the review. */
export async function review(page: Page, file: string, account: string) {
  await goTo(page, "Importar");
  await dropFile(page, file, sample(file));
  await expect(page.getByTestId("file-name")).toHaveText(file);
  await page.getByLabel("Em qual conta entra?").selectOption({ label: account });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
}

/** Hovers the list row that holds `button`, so its icon-only actions (pencil, "⋯") show, then clicks it, as a user would. */
export async function clickRowAction(button: Locator) {
  // Rows that are not ListRow (register, budgets) keep their buttons visible: nothing to reveal.
  const row = button.locator("xpath=ancestor::*[contains(concat(' ', normalize-space(@class), ' '), ' fp-list-row ')][1]");
  await button.waitFor({ state: "attached" });
  if ((await row.count()) > 0) await row.hover();
  await button.click();
}

/** Opens the "⋯" menu of a row (named in its accessible name) and picks one of its items. */
export async function pickFromRowMenu(page: Page, scope: Page | Locator, rowName: string, item: string | RegExp) {
  await clickRowAction(scope.getByRole("button", { name: `Mais ações: ${rowName}`, exact: true }));
  await page.getByRole("menuitem", { name: item }).click();
}
