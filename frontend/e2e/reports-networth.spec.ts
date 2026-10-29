import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger } from "./helpers";

// The Patrimônio tab of Relatórios (M5-S7) on mock bindings: the chart, the variation under the
// title, the range options, the assets/debts view and the table.

const tab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true });
const hash = (page: Page) => new URL(page.url()).hash;
const panel = (page: Page) => page.getByTestId("networth");

async function openNetWorth(page: Page, opening?: string) {
  await openLedger(page);
  if (opening) await createChecking(page, "Nubank", opening);
  await goTo(page, "Relatórios");
  await tab(page, "Patrimônio").click();
  await expect(panel(page)).toBeVisible();
}

/** Switches the card to its table and returns the data rows. */
async function tableRows(page: Page) {
  const toggle = panel(page).getByRole("button", { name: "Ver como tabela" });
  if (await toggle.count()) await toggle.click();
  return panel(page).getByRole("table").locator("tbody tr");
}

test("shows the net worth with the variations, a chart and no tag filter", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  await openNetWorth(page, "100000");

  await expect(page).toHaveURL(/#\/relatorios\?aba=patrimonio$/);
  await expect(panel(page).getByRole("heading", { name: "Patrimônio", level: 2 })).toBeVisible();
  await expect(page.getByTestId("networth-current")).toHaveText(/R\$\s1\.000,00/);
  // Up since last month and since the start of the period, said with an arrow, a sign and words.
  const previous = page.getByTestId("networth-vs-previous");
  await expect(previous).toContainText("Desde o mês passado");
  await expect(previous).toContainText(/\+R\$\s1\.000,00/);
  await expect(previous.locator("svg")).toHaveCount(1);
  await expect(previous.locator(".fp-sr")).toHaveText(/Subiu R\$\s1\.000,00/);
  await expect(page.getByTestId("networth-vs-start")).toContainText("Desde o início do período");

  await expect(panel(page).locator(".lc-root-container").first()).toBeAttached();
  await expect(panel(page).getByRole("list", { name: "Legenda" })).toContainText("Patrimônio");
  await expect(page.getByTestId("report-filters").getByRole("button", { name: "Tags", exact: true })).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("the table has the three columns and the last row is today", async ({ page }) => {
  await openNetWorth(page, "100000");
  const rows = await tableRows(page);
  await expect(panel(page).getByRole("columnheader")).toHaveText(["Mês", "O que tenho", "O que devo", "Patrimônio"]);
  await expect(rows).toHaveCount(12);
  const last = rows.last();
  await expect(last.getByRole("rowheader")).toHaveText("Hoje");
  await expect(last.getByRole("cell").nth(0)).toHaveText(/R\$\s1\.000,00/);
  await expect(last.getByRole("cell").nth(1)).toHaveText(/R\$\s0,00/);
  await expect(last.getByRole("cell").nth(2)).toHaveText(/R\$\s1\.000,00/);
  await expect(rows.first().getByRole("cell").nth(2)).toHaveText(/R\$\s0,00/);

  await panel(page).getByRole("button", { name: "Ver como gráfico" }).click();
  await expect(panel(page).getByRole("table")).toHaveCount(0);
});

test("range options live in the URL and change the number of months", async ({ page }) => {
  await openNetWorth(page, "100000");
  const months = page.getByTestId("networth-months");
  await expect(months.getByRole("button", { name: "12 meses" })).toHaveAttribute("aria-pressed", "true");

  await months.getByRole("button", { name: "6 meses" }).click();
  expect(hash(page)).toBe("#/relatorios?aba=patrimonio&meses=6");
  await expect(months.getByRole("button", { name: "6 meses" })).toHaveAttribute("aria-pressed", "true");
  await expect(await tableRows(page)).toHaveCount(6);

  await months.getByRole("button", { name: "24 meses" }).click();
  expect(hash(page)).toBe("#/relatorios?aba=patrimonio&meses=24");
  await expect(await tableRows(page)).toHaveCount(24);

  // "Tudo" starts at the first movement: only this month in a new ledger, nothing to compare.
  await months.getByRole("button", { name: "Tudo" }).click();
  expect(hash(page)).toBe("#/relatorios?aba=patrimonio&meses=todos");
  await expect(await tableRows(page)).toHaveCount(1);
  await expect(page.getByTestId("networth-vs-previous")).toHaveCount(0);

  // The choice survives a change of the account filter and is dropped by a new period.
  await months.getByRole("button", { name: "6 meses" }).click();
  await page.getByTestId("report-filters").getByTestId("report-accounts").click();
  await page.getByRole("checkbox", { name: "Nubank" }).check();
  await page.keyboard.press("Escape");
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?aba=patrimonio&contas=\d+&meses=6$/);
  await page.getByTestId("report-filters").getByLabel("Período").selectOption("este-ano");
  await expect.poll(() => hash(page)).not.toContain("meses=");
});

test("a link with meses opens the chosen range after a reload", async ({ page }) => {
  await openNetWorth(page, "100000");
  await panel(page).getByRole("button", { name: "24 meses" }).click();
  await page.reload();
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await expect(tab(page, "Patrimônio")).toHaveAttribute("aria-selected", "true");
  await expect(page.getByTestId("networth-months").getByRole("button", { name: "24 meses" })).toHaveAttribute("aria-pressed", "true");
});

test("the assets and debts view swaps the chart and keeps the table", async ({ page }) => {
  await openNetWorth(page, "100000");
  const view = page.getByTestId("networth-view");
  await expect(view.getByRole("button", { name: "Patrimônio" })).toHaveAttribute("aria-pressed", "true");
  await view.getByRole("button", { name: "Tenho e devo" }).click();
  await expect(view.getByRole("button", { name: "Tenho e devo" })).toHaveAttribute("aria-pressed", "true");
  await expect(panel(page).getByRole("heading", { name: "O que tenho e o que devo, mês a mês" })).toBeVisible();
  await expect(panel(page).locator(".lc-bars-bar").first()).toBeAttached();
  const legend = panel(page).getByRole("list", { name: "Legenda" });
  await expect(legend).toContainText("O que tenho");
  await expect(legend).toContainText("O que devo");
  await expect(await tableRows(page)).toHaveCount(12);
});

test("a ledger without accounts shows the empty state", async ({ page }) => {
  await openNetWorth(page);
  await expect(panel(page).getByText("Ainda não há patrimônio para mostrar")).toBeVisible();
  await expect(page.getByTestId("networth-summary")).toHaveCount(0);
  await expect(panel(page).getByRole("button", { name: "Ver como tabela" })).toHaveCount(0);
});
