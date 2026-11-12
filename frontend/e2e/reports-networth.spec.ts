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
  // The data-driven y axis (UX1-S12) must not let the area fill spill below the plot (seen in the
  // real window, where zero lay outside the domain).
  const svg = panel(page).locator(".lc-root-container svg").first();
  const plot = await svg.boundingBox();
  for (const path of await panel(page).locator(".lc-root-container path.lc-area-path, .lc-root-container path[class*='area']").all()) {
    const box = await path.boundingBox();
    if (box && plot) expect(box.y + box.height).toBeLessThanOrEqual(plot.y + plot.height + 1);
  }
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

const period = (page: Page) => page.getByTestId("report-filters").getByLabel("Período");

test("the period is the shared control only: no second range buttons, 24 months and tudo in the select", async ({ page }) => {
  await openNetWorth(page, "100000");
  await expect(page.getByTestId("networth-months")).toHaveCount(0);
  await expect(period(page).locator("option")).toHaveText([
    "Este mês", "Mês passado", "Últimos 3 meses", "Últimos 6 meses", "Últimos 12 meses", "Últimos 24 meses", "Tudo", "Este ano", "Personalizado",
  ]);

  await period(page).selectOption("6-meses");
  await expect.poll(() => hash(page)).toBe("#/relatorios?aba=patrimonio&periodo=6-meses");
  await expect(await tableRows(page)).toHaveCount(6);

  await period(page).selectOption("24-meses");
  await expect.poll(() => hash(page)).toBe("#/relatorios?aba=patrimonio&periodo=24-meses");
  await expect(await tableRows(page)).toHaveCount(24);

  // "Tudo" starts at the first movement: only this month in a new ledger, nothing to compare.
  await period(page).selectOption("tudo");
  await expect.poll(() => hash(page)).toBe("#/relatorios?aba=patrimonio&periodo=tudo");
  await expect(await tableRows(page)).toHaveCount(1);
  await expect(page.getByTestId("networth-vs-previous")).toHaveCount(0);

  // The account filter keeps the period; the other tabs do not offer 24 months or tudo.
  await page.getByTestId("report-filters").getByTestId("report-accounts").click();
  await page.getByRole("checkbox", { name: "Nubank" }).check();
  await page.keyboard.press("Escape");
  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?aba=patrimonio&periodo=tudo&contas=\d+$/);
  await tab(page, "Gastos").click();
  await expect(period(page).locator("option", { hasText: "Últimos 24 meses" })).toHaveCount(0);
});

test("an old link with meses maps onto the shared period, also after a reload", async ({ page }) => {
  await openNetWorth(page, "100000");
  await page.evaluate(() => (location.hash = "#/relatorios?aba=patrimonio&meses=24"));
  await expect(period(page)).toHaveValue("24-meses");
  await expect(await tableRows(page)).toHaveCount(24);
  await page.evaluate(() => (location.hash = "#/relatorios?aba=patrimonio&meses=todos"));
  await expect(period(page)).toHaveValue("tudo");
  await expect(await tableRows(page)).toHaveCount(1);

  await period(page).selectOption("24-meses");
  await page.reload();
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await expect(tab(page, "Patrimônio")).toHaveAttribute("aria-selected", "true");
  await expect(period(page)).toHaveValue("24-meses");
});

test("the value label says Hoje only when the period ends today, otherwise the date", async ({ page }) => {
  await openNetWorth(page, "100000");
  // A purchase last month, so the past period has something to show.
  const now = new Date();
  const lastMonth = new Date(now.getFullYear(), now.getMonth() - 1, 1);
  const date = `${lastMonth.getFullYear()}-${String(lastMonth.getMonth() + 1).padStart(2, "0")}-01`;
  await goTo(page, "Início");
  await page.getByRole("button", { name: /^Gastei/ }).click();
  await page.getByLabel("Quanto").fill("2500");
  await page.getByLabel("Descrição").fill("Compra antiga");
  await page.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await page.getByRole("button", { name: "Outra data" }).click();
  await page.getByLabel("Escolha a data").fill(date);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await goTo(page, "Relatórios");
  await tab(page, "Patrimônio").click();
  const label = page.getByTestId("networth-current-label");
  await expect(label).toHaveText("Hoje");

  await period(page).selectOption("mes-passado");
  await expect(label).toHaveText(/^Em \d{2}\/\d{2}\/\d{4}$/);
  await expect(label).not.toHaveText("Hoje");

  await period(page).selectOption("este-mes");
  await expect(label).toHaveText("Hoje");
});

test("segmented buttons do not wrap their text at 960 px", async ({ page }) => {
  await page.setViewportSize({ width: 960, height: 800 });
  await openNetWorth(page, "100000");
  const buttons = page.getByTestId("networth-view").getByRole("button");
  await expect(buttons).toHaveCount(2);
  for (const button of await buttons.all()) {
    await expect(button).toHaveCSS("white-space", "nowrap");
    const box = (await button.boundingBox())!;
    expect(box.height).toBeLessThan(44); // one line (min-height 36px), not two
  }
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
