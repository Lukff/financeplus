import { readFileSync } from "node:fs";
import { expect, type Locator, type Page } from "@playwright/test";
import type { MockSeed } from "../src/mocks/seed";

export type { MockSeed };

/**
 * Opens the app and enters the preselected ledger ("Pessoal" in the mock data).
 *
 * With a `seed` the ledger starts with those accounts, tags and entries already in the mock
 * bindings (frontend/src/mocks/seed.ts), instead of building them through dialogs. Use the seed
 * when creating them is only the setup of the test; a test whose subject is the creation (the new
 * account, tag or entry dialog) goes through the UI. Amounts are in centavos.
 */
export async function openLedger(page: Page, seed?: MockSeed) {
  if (seed) await page.addInitScript((s) => ((globalThis as { __mockSeed?: unknown }).__mockSeed = s), seed);
  await page.goto("/");
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
}

/** Opens the "Filtros" panel of a filter bar unless it is open already. */
export async function openFilters(scope: Page | Locator) {
  const more = scope.getByTestId("filter-more");
  if (!(await more.evaluate((el) => (el.parentElement as HTMLDetailsElement).open))) await more.click();
}

/** Screens that live as tabs inside a sidebar item: the item and the tab to open. */
const TABS: Record<string, { item: string; tab: string }> = {
  Agendados: { item: "Planejar", tab: "Contas fixas" },
  Orçamentos: { item: "Planejar", tab: "Orçamento" },
  Tags: { item: "Organizar", tab: "Tags" },
  Favorecidos: { item: "Organizar", tab: "Favorecidos" },
  Regras: { item: "Organizar", tab: "Regras" },
};

/**
 * Goes to a sidebar screen (or a tabbed screen by tab name, or "Importar" from Contas) without reloading
 * so in-memory mock data stays intact.
 */
export async function goTo(page: Page, name: string) {
  if (name === "Importar") {
    // Importar opens from the Contas list rather than a sidebar link.
    await page.getByRole("link", { name: "Contas" }).click();
    await page.getByRole("button", { name: "Importar extrato" }).click();
    await expect(page.getByRole("heading", { level: 1, name: "Importar extrato" })).toBeVisible();
    return;
  }
  const tabbed = TABS[name];
  if (!tabbed) {
    await page.getByRole("navigation", { name: "Navegação principal" }).getByRole("link", { name }).click();
    return;
  }
  await page.getByRole("navigation", { name: "Navegação principal" }).getByRole("link", { name: tabbed.item }).click();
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
  await registerMenu(page, "Conciliar");
  const dialog = page.getByRole("dialog", { name: /^Conciliar / });
  await dialog.getByLabel("Saldo final do extrato").fill(statementDigits);
  await dialog.getByRole("button", { name: "Continuar" }).click();
  await dialog.getByRole("button", { name: "Marcar todos" }).click();
  await dialog.getByRole("button", { name: "Concluir conciliação" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

// ---------- import screen (synthetic Nubank OFX samples of testdata/importers/ofx) ----------

export const samplePath = (name: string) => new URL(`../../testdata/importers/ofx/${name}`, import.meta.url);
export const sample = (name: string) => readFileSync(samplePath(name));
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
  const row = button.locator(
    "xpath=ancestor::*[contains(concat(' ', normalize-space(@class), ' '), ' fp-list-row ')][1]",
  );
  await button.waitFor({ state: "attached" });
  if ((await row.count()) > 0) await row.hover();
  await button.click();
}

/** Opens the "⋯" menu of a row (named in its accessible name) and picks one of its items. */
export async function pickFromRowMenu(page: Page, scope: Page | Locator, rowName: string, item: string | RegExp) {
  await clickRowAction(scope.getByRole("button", { name: `Mais ações: ${rowName}`, exact: true }));
  await page.getByRole("menuitem", { name: item }).click();
}

/** Creates a tag through the "Nova tag" dialog on the Tags screen (a subtag when `parent` is given). */
export async function newTag(page: Page, name: string, parent?: string) {
  if (parent) await page.getByRole("button", { name: `Adicionar uma subtag em ${parent}` }).click();
  else await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** Records an expense ("Gastei") of `digits` centavos through the quick entry dialog, optionally with tags. */
export async function spend(page: Page, digits: string, description: string, tags: string | string[] = []) {
  const names = typeof tags === "string" ? [tags] : tags;
  await goTo(page, "Início");
  await openQuickEntry(page, "Gastei");
  const dialog = page.getByRole("dialog");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  if (names.length) {
    await dialog.getByRole("button", { name: "Tags", exact: true }).click();
    for (const name of names) await page.getByRole("option", { name, exact: true }).click();
    await page.keyboard.press("Escape");
  }
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog).toBeHidden();
}

/**
 * Opens the quick entry already on `kind` with the global shortcut (G, R or T), the way a user
 * would, with focus on the page and not in an input.
 */
export async function openQuickEntry(page: Page, kind: "Gastei" | "Recebi" | "Transferi") {
  const key = { Gastei: "g", Recebi: "r", Transferi: "t" }[kind];
  await page.keyboard.press(key);
  await expect(page.getByRole("dialog")).toBeVisible();
}

/** Opens the ledger menu of the sidebar and picks "Trocar de perfil" (back to the picker). */
export async function switchLedger(page: Page) {
  await page
    .getByRole("navigation", { name: "Navegação principal" })
    .getByRole("button", { name: /^Perfil / })
    .click();
  await page.getByRole("menuitem", { name: "Trocar de perfil" }).click();
}

/** Opens the "⋯" of the register's page head and picks one of its items. */
export async function registerMenu(page: Page, item: string) {
  await page.getByRole("button", { name: "Mais ações do extrato" }).click();
  await page.getByRole("menuitem", { name: item, exact: true }).click();
}
