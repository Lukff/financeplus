import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, spend } from "./helpers";

// Budget vs. realized (M5-S4) on the mock bindings: the three states with text and icon, the
// remaining or exceeded line, the forecast line of the current month, the history panel, the
// register link and the sidebar badge. Spending is posted today; the mock clock is the first day of
// the current month so a forecast on the 15th is always "ahead".

const now = new Date();
const pad = (n: number) => String(n).padStart(2, "0");
const month = `${now.getFullYear()}-${pad(now.getMonth() + 1)}`;
const previous = (() => {
  const d = new Date(now.getFullYear(), now.getMonth() - 1, 1);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}`;
})();

const dialog = (page: Page) => page.getByRole("dialog");
const row = (page: Page, tag: string) => page.getByRole("row").filter({ hasText: tag });

async function openBudgets(page: Page, which = month) {
  await page.evaluate((m) => (window.location.hash = `/orcamentos?mes=${m}`), which);
  await expect(page.getByTestId("budget-month")).toBeVisible();
}

async function createBudget(page: Page, tag: string | RegExp, digits: string) {
  await page.getByRole("button", { name: "Novo orçamento" }).first().click();
  await dialog(page).getByRole("button", { name: /Escolher a tag|Tag/ }).first().click();
  await page.getByRole("option", { name: tag }).first().click();
  await dialog(page).getByLabel("Limite do mês").fill(digits);
  await dialog(page).getByRole("button", { name: "Criar orçamento" }).click();
  await expect(dialog(page)).toBeHidden();
}

const badge = (page: Page) => page.getByRole("link", { name: /Planejar/ }).locator(".fp-count");

/** A ledger with the tags below and the entries given (centavos, posted today). */
async function start(page: Page, entries: { amount: number; description: string; tags: string[] }[] = []) {
  await page.addInitScript((today) => ((window as unknown as { __mockToday: string }).__mockToday = today), `${month}-01`);
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }, { name: "Cartão A", kind: "credit_card" }],
    tags: [{ name: "Casa" }, { name: "Lazer" }, { name: "Viagem" }, { name: "Mercado", parent: "Casa" }],
    entries,
  });
}

test("each state has text, an icon and a bar, with the remaining or exceeded amount", async ({ page }) => {
  await start(page, [
    { amount: 7999, description: "Cinema", tags: ["Lazer"] }, // 79,99 of 100,00: within
    { amount: 8000, description: "Feira", tags: ["Mercado"] }, // 80,00 of 100,00 (counts in Casa): near, exactly 80%
    { amount: 10001, description: "Hotel", tags: ["Viagem"] }, // 100,01 of 100,00: over
  ]);
  await goTo(page, "Orçamentos");
  await openBudgets(page);
  await createBudget(page, "Lazer", "10000");
  await createBudget(page, /^Casa/, "10000");
  await createBudget(page, "Viagem", "10000");

  const lazer = row(page, "Lazer");
  await expect(lazer.getByTestId("budget-state")).toHaveText(/Dentro do limite/);
  await expect(lazer.getByTestId("budget-state").locator("svg")).toBeVisible();
  await expect(lazer.getByTestId("budget-left")).toHaveText(/Restam R\$\s20,01/);
  await expect(lazer.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "79");

  const casa = row(page, "Casa").filter({ hasNotText: "Mercado" });
  await expect(casa.getByTestId("budget-state")).toHaveText(/Perto do limite/);
  await expect(casa.getByTestId("budget-left")).toHaveText(/Restam R\$\s20,00/);
  await expect(casa.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "80");

  const viagem = row(page, "Viagem");
  await expect(viagem.getByTestId("budget-state")).toHaveText(/Estourou/);
  await expect(viagem.getByTestId("budget-left")).toHaveText(/Estourou em R\$\s0,01/);
  await expect(viagem.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "100");

  // What needs attention comes first.
  const states = page.getByTestId("budget-state");
  await expect(states.first()).toHaveText(/Estourou/);
  await expect(states.last()).toHaveText(/Dentro do limite/);
  await expect(page.getByTestId("budget-over-summary")).toContainText("1 orçamento estourou");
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
  await row(page, "Lazer").getByRole("button", { name: "Editar o orçamento de Lazer" }).click();
  await dialog(page).getByLabel("Limite do mês").fill("20000");
  await dialog(page).getByRole("button", { name: "Salvar em todos os meses" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(row(page, "Lazer").getByTestId("budget-state")).toHaveText(/Dentro do limite/);
  await expect(badge(page)).toHaveCount(0);
});

test("the current month shows what is still forecast, apart from the realized amount", async ({ page }) => {
  await start(page);
  await goTo(page, "Orçamentos");
  await openBudgets(page);
  await createBudget(page, "Lazer", "10000");
  await page.evaluate((day) => (window as unknown as { __mockAddForecast: (...a: unknown[]) => void }).__mockAddForecast(day, 2500, "Lazer", "Nubank"), `${month}-15`);
  await openBudgets(page, previous);
  await openBudgets(page, month);
  const lazer = row(page, "Lazer");
  await expect(lazer.getByTestId("budget-forecast")).toContainText(/Previstos neste mês: R\$\s25,00/); // full figures for screen readers
  await expect(lazer.getByTestId("budget-forecast")).toContainText(/Previstos R\$\s25,00/); // short, on the "Restam" line;
  await expect(lazer.getByTestId("budget-state")).toHaveText(/Dentro do limite/);
  await expect(lazer.getByTestId("budget-left")).toHaveText(/Restam R\$\s100,00/);
  // A past month has no forecast line.
  await page.getByRole("button", { name: "Mês anterior" }).click();
  await expect(page.getByTestId("budget-month")).toContainText(/\d{4}/);
  await expect(row(page, "Lazer")).toBeVisible();
  await expect(page.getByTestId("budget-forecast")).toHaveCount(0);
});

test("the history panel shows planned vs. realized for 12 months, with a table view and 6 or 24 months", async ({ page }) => {
  await start(page, [{ amount: 3000, description: "Cinema", tags: ["Lazer"] }]);
  await goTo(page, "Orçamentos");
  await openBudgets(page);
  await createBudget(page, "Lazer", "10000");
  await page.getByRole("button", { name: "Histórico do orçamento de Lazer" }).click();
  await expect(dialog(page).getByRole("heading", { name: "Histórico de Lazer" })).toBeVisible();
  await expect(dialog(page).getByRole("img", { name: "Planejado e gasto por mês" }).or(dialog(page).getByLabel("Planejado e gasto por mês")).first()).toBeVisible();
  await dialog(page).getByRole("button", { name: "Ver como tabela" }).click();
  const table = dialog(page).getByRole("table");
  await expect(table.getByRole("row")).toHaveCount(13); // header + 12 months
  await expect(table.getByRole("row").last()).toContainText(/30,00/);
  await expect(table.getByRole("row").last()).toContainText(/100,00/);
  await dialog(page).getByLabel("Período").selectOption("24");
  await expect(table.getByRole("row")).toHaveCount(25);
  await dialog(page).getByLabel("Período").selectOption("6");
  await expect(table.getByRole("row")).toHaveCount(7);
});

test("the realized amount opens the register on the tag, with the month in the link", async ({ page }) => {
  await start(page, [{ amount: 3000, description: "Cinema", tags: ["Lazer"] }]);
  await goTo(page, "Orçamentos");
  await openBudgets(page);
  await createBudget(page, "Lazer", "10000");
  await row(page, "Lazer").getByRole("link", { name: "Ver os lançamentos de Lazer" }).click();
  const hash = new URL(page.url()).hash;
  expect(hash).toMatch(/^#\/contas\/\d+\?/);
  expect(hash).toContain("tag=");
  expect(hash).toContain(`de=${month}-01`);
  await expect(page.getByText("Cinema")).toBeVisible();
});

test("an empty month explains how to start and months keep the tags loaded", async ({ page }) => {
  await start(page);
  await goTo(page, "Orçamentos");
  await openBudgets(page);
  await expect(page.getByText("Nenhum orçamento neste mês")).toBeVisible();
  await expect(page.getByText(/depois você pode mudar só um mês/)).toBeVisible();
  await createBudget(page, "Lazer", "10000");
  await page.getByRole("button", { name: "Próximo mês" }).click();
  await expect(row(page, "Lazer").getByTestId("budget-state")).toHaveText(/Dentro do limite/);
  await expect(page.getByTestId("budget-forecast")).toHaveCount(0);
});
