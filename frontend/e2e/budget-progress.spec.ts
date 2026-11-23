import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, pickFromRowMenu, spend } from "./helpers";

// Planejar › Orçamento: monthly limits, month exceptions, totals, and sidebar badge.
// Spending is posted today; the mock clock is the first day of the current month.

const now = new Date();
const pad = (n: number) => String(n).padStart(2, "0");
const month = `${now.getFullYear()}-${pad(now.getMonth() + 1)}`;

const dialog = (page: Page) => page.getByRole("dialog");
const row = (page: Page, tag: string) => page.getByRole("row").filter({ hasText: tag });

async function openBudgets(page: Page, which = month) {
  await page.evaluate((m) => (window.location.hash = `/orcamentos?mes=${m}`), which);
  await expect(page.getByTestId("budget-month")).toBeVisible();
}

async function createBudget(page: Page, tag: string | RegExp, digits: string) {
  await page.getByRole("button", { name: "Novo limite" }).first().click();
  await dialog(page)
    .getByRole("button", { name: /Escolher a tag|Tag/ })
    .first()
    .click();
  await page.getByRole("option", { name: tag }).first().click();
  await dialog(page).getByLabel("Limite do mês").fill(digits);
  await dialog(page).getByRole("button", { name: "Criar limite" }).click();
  await expect(dialog(page)).toBeHidden();
}

const badge = (page: Page) => page.getByRole("link", { name: /Planejar/ }).locator(".fp-count");

/** A ledger with the tags below and the entries given (centavos, posted today). */
async function start(page: Page, entries: { amount: number; description: string; tags: string[] }[] = []) {
  await page.addInitScript(
    (today) => ((window as unknown as { __mockToday: string }).__mockToday = today),
    `${month}-01`,
  );
  await openLedger(page, {
    accounts: [
      { name: "Nubank", opening: 100000 },
      { name: "Cartão A", kind: "credit_card" },
    ],
    tags: [{ name: "Casa" }, { name: "Lazer" }, { name: "Viagem" }, { name: "Mercado", parent: "Casa" }],
    entries,
  });
}

test("the tab lists the monthly limits, the month's exception and their total, without tracking", async ({ page }) => {
  await start(page, [{ amount: 10001, description: "Hotel", tags: ["Viagem"] }]);
  await goTo(page, "Orçamentos");
  await openBudgets(page);
  await createBudget(page, /^Casa/, "10000");
  await createBudget(page, "Mercado", "4000");
  await createBudget(page, "Viagem", "10000");
  await page.getByTestId("help-tip").click();
  await expect(page.getByText(/acompanhamento fica em Relatórios/)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("columnheader", { name: "Limite mensal" })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Contas" })).toBeVisible();
  // Tracking lives in Relatórios: each limit links to its spending in the month.
  await expect(
    row(page, "Viagem").getByRole("link", { name: "Ver os gastos de Viagem no mês nos relatórios" }),
  ).toHaveAttribute("href", /aba=gastos|relatorios\?/);
  await expect(row(page, "Viagem").getByTestId("budget-this-month")).toHaveText("igual");
  // Mercado counts inside Casa, so the total is Casa + Viagem.
  await expect(page.getByTestId("budget-total")).toContainText("200,00");
  await expect(page.getByRole("progressbar")).toHaveCount(0);
  await expect(page.getByTestId("budget-state")).toHaveCount(0);

  await pickFromRowMenu(page, row(page, "Viagem"), "Viagem", "Mudar só neste mês");
  await dialog(page).getByLabel("Limite do mês").fill("50000");
  await dialog(page).getByRole("button", { name: "Salvar", exact: true }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(row(page, "Viagem").getByTestId("budget-this-month")).toHaveText(/R\$\s500,00 só em/);
  await expect(row(page, "Viagem")).not.toContainText("100,00"); // the month's own limit replaces the monthly one
});

test("the sidebar badge counts the budgets that went over and hides at zero", async ({ page }) => {
  await start(page);
  await goTo(page, "Orçamentos");
  await openBudgets(page);
  await createBudget(page, "Lazer", "10000");
  await expect(badge(page)).toHaveCount(0);
  await spend(page, "10001", "Cinema", "Lazer");
  await goTo(page, "Orçamentos");
  await expect(badge(page)).toHaveText("1");
  // Raising the ceiling brings the count back to zero, without leaving the screen.
  await row(page, "Lazer").getByRole("button", { name: "Editar o limite de Lazer" }).click();
  await dialog(page).getByLabel("Limite do mês").fill("20000");
  await dialog(page).getByRole("button", { name: "Salvar em todos os meses" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(badge(page)).toHaveCount(0);
});

test("an empty month explains how to start and months keep the tags loaded", async ({ page }) => {
  await start(page);
  await goTo(page, "Orçamentos");
  await openBudgets(page);
  await expect(page.getByText("Nenhum limite neste mês")).toBeVisible();
  await expect(page.getByText(/depois você pode mudar só um mês/)).toBeVisible();
  await createBudget(page, "Lazer", "10000");
  await page.getByRole("button", { name: "Próximo mês" }).click();
  await expect(row(page, "Lazer").getByTestId("budget-this-month")).toHaveText("igual");
});
