import { expect, test, type Page } from "@playwright/test";
import { createCard, createChecking, goTo, openLedger } from "./helpers";

const dialog = (page: Page) => page.getByRole("dialog");

async function newTag(page: Page, name: string) {
  await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(dialog(page)).toBeHidden();
}

/** Opens the Orçamento screen on a fixed month so the test does not depend on today's date. */
async function openBudgets(page: Page, month = "2026-05") {
  await page.evaluate((m) => (window.location.hash = `/orcamentos?mes=${m}`), month);
  await expect(page.getByRole("heading", { name: "Orçamento", level: 1 })).toBeVisible();
}

async function pickTag(page: Page, name: string | RegExp) {
  await dialog(page).getByRole("button", { name: /Escolher a tag|Tag/ }).first().click();
  await page.getByRole("option", { name }).first().click();
}

/** Fills and saves the dialog of a new budget. */
async function createBudget(page: Page, o: { tag: string | RegExp; digits: string; accounts?: string[]; everyMonth?: boolean }) {
  await page.getByRole("button", { name: "Novo orçamento" }).first().click();
  await pickTag(page, o.tag);
  await dialog(page).getByLabel("Limite do mês").fill(o.digits);
  for (const a of o.accounts ?? []) await dialog(page).getByLabel(a).check();
  if (o.everyMonth === false) await dialog(page).getByRole("switch", { name: /Todo mês/ }).uncheck();
  await dialog(page).getByRole("button", { name: "Criar orçamento" }).click();
}

const row = (page: Page, tag: string) => page.getByRole("row").filter({ hasText: tag });

test.beforeEach(async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await createCard(page, "Cartão A");
  await createCard(page, "Cartão B");
  await goTo(page, "Tags");
  await newTag(page, "Casa");
  await newTag(page, "Lazer");
  await page.getByRole("button", { name: "Adicionar uma subtag em Casa" }).click();
  await page.getByLabel("Nome da tag").fill("Mercado");
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(dialog(page)).toBeHidden();
  await goTo(page, "Orçamentos");
});

test("empty state, then a default budget shows in every month with the mark", async ({ page }) => {
  await openBudgets(page);
  await expect(page.getByText("Nenhum orçamento neste mês")).toBeVisible();
  await createBudget(page, { tag: "Lazer", digits: "50000" });
  await expect(dialog(page)).toBeHidden();
  await expect(row(page, "Lazer")).toContainText("R$");
  await expect(row(page, "Lazer")).toContainText("Todo mês");
  await expect(row(page, "Lazer")).toContainText("Todas as contas");
  // The default also shows in another month, and the month is kept in the URL.
  await page.getByRole("button", { name: "Próximo mês" }).click();
  await expect(page.getByTestId("budget-month")).toContainText("junho de 2026");
  expect(new URL(page.url()).hash).toContain("mes=2026-06");
  await expect(row(page, "Lazer")).toContainText("Todo mês");
});

test("'Mudar só neste mês' makes an exception that leaves other months alone; deleting it falls back", async ({ page }) => {
  await openBudgets(page);
  await createBudget(page, { tag: "Lazer", digits: "50000" });
  await row(page, "Lazer").getByRole("button", { name: "Mudar só neste mês o orçamento de Lazer" }).click();
  await dialog(page).getByLabel("Limite do mês").fill("90000");
  await dialog(page).getByRole("button", { name: "Salvar", exact: true }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(row(page, "Lazer")).toContainText("Só neste mês");
  await expect(row(page, "Lazer")).toContainText("900,00");
  await page.getByRole("button", { name: "Próximo mês" }).click();
  await expect(row(page, "Lazer")).toContainText("500,00");
  await expect(row(page, "Lazer")).toContainText("Todo mês");
  await page.getByRole("button", { name: "Mês anterior" }).click();
  await row(page, "Lazer").getByRole("button", { name: "Excluir o orçamento de Lazer" }).click();
  await dialog(page).getByRole("button", { name: "Excluir orçamento" }).click();
  await expect(row(page, "Lazer")).toContainText("Todo mês");
  await expect(row(page, "Lazer")).toContainText("500,00");
});

test("editing a default warns that past months change too", async ({ page }) => {
  await openBudgets(page);
  await createBudget(page, { tag: "Lazer", digits: "50000" });
  await row(page, "Lazer").getByRole("button", { name: "Editar o orçamento de Lazer" }).click();
  await expect(page.getByTestId("budget-default-warning")).toContainText("inclusive os passados");
  await dialog(page).getByLabel("Limite do mês").fill("60000");
  await dialog(page).getByRole("button", { name: "Salvar em todos os meses" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(row(page, "Lazer")).toContainText("600,00");
});

test("one budget on two cards, and an overlapping one is refused", async ({ page }) => {
  await openBudgets(page);
  await createBudget(page, { tag: "Lazer", digits: "30000", accounts: ["Cartão A", "Cartão B"] });
  await expect(dialog(page)).toBeHidden();
  await expect(row(page, "Lazer")).toContainText("Cartão A, Cartão B");

  // A second budget for the same tag on one of those cards overlaps.
  await createBudget(page, { tag: "Lazer", digits: "10000", accounts: ["Cartão B"] });
  await expect(dialog(page)).toContainText("se sobrepõe");
  await dialog(page).getByLabel("Cartão B").uncheck();
  await dialog(page).getByLabel("Nubank").check();
  await dialog(page).getByRole("button", { name: "Criar orçamento" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(page.getByRole("row").filter({ hasText: "Lazer" })).toHaveCount(2);

  // "All accounts" overlaps with everything.
  await createBudget(page, { tag: "Lazer", digits: "10000" });
  await expect(dialog(page)).toContainText("se sobrepõe");
});

test("a parent and a child may both have a budget, with a notice on the child", async ({ page }) => {
  await openBudgets(page);
  await createBudget(page, { tag: "Casa", digits: "100000" });
  await expect(dialog(page)).toBeHidden();
  await createBudget(page, { tag: /Mercado/, digits: "40000" });
  await expect(dialog(page)).toBeHidden();
  await expect(row(page, "Mercado")).toContainText("também conta em Casa");
  await expect(row(page, "Casa").filter({ hasNotText: "Mercado" })).not.toContainText("também conta em");
});

test("a tag with a budget cannot be deleted until the budget goes", async ({ page }) => {
  await openBudgets(page);
  await createBudget(page, { tag: "Lazer", digits: "50000" });
  await expect(dialog(page)).toBeHidden();
  await goTo(page, "Tags");
  await page.getByRole("button", { name: "Editar a tag Lazer" }).click();
  await page.getByRole("button", { name: "Excluir tag" }).click();
  await dialog(page).getByRole("button", { name: "Excluir", exact: true }).click();
  await expect(page.getByText(/Essa tag tem 1 orçamentos/)).toBeVisible();
});

test("the screen works from the keyboard: Ctrl+7 opens it and the dialog takes the amount first", async ({ page }) => {
  await page.keyboard.press("Control+7");
  await expect(page.getByRole("heading", { name: "Orçamento", level: 1 })).toBeVisible();
  await page.getByRole("button", { name: "Novo orçamento" }).first().focus();
  await page.keyboard.press("Enter");
  await expect(dialog(page)).toBeVisible();
  await expect(dialog(page).getByLabel("Limite do mês")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toBeHidden();
});
