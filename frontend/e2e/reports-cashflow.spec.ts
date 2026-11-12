import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// The Caixa tab of Relatórios (M5-S8) on mock bindings: the projection, the horizon, the pending
// list, the payer chooser of a card that was never paid and the warning when the balance goes
// below zero. "Today" is fixed so the dates are the same every day.
const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

const panel = (page: Page) => page.getByTestId("cashflow");
const hash = (page: Page) => new URL(page.url()).hash;

async function newSchedule(page: Page, name: string, digits: string, opts: { unknown?: boolean; days?: string } = {}) {
  await goTo(page, "Agendados");
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await dialog.getByLabel("Nome", { exact: true }).fill(name);
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  if (opts.unknown) await dialog.getByRole("button", { name: "ainda não sei" }).click();
  else await dialog.getByLabel("Valor", { exact: true }).fill(digits);
  if (opts.days) await dialog.getByLabel("Dia do mês").fill(opts.days);
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function createCard(page: Page, name: string) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  await page.getByRole("button", { name: "Cartão de crédito" }).click();
  await page.getByLabel("Nome", { exact: true }).fill(name);
  await page.getByLabel("Fecha dia").selectOption("10");
  await page.getByLabel("Vence dia").selectOption("17");
  await page.getByRole("button", { name: "Criar conta" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function spendOnCard(page: Page, digits: string, from: string, date: string) {
  await goTo(page, "Início");
  await page.getByRole("button", { name: /^Gastei/ }).click();
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill("Compra no cartão");
  await page.getByLabel("Saiu de").selectOption({ label: from });
  await page.getByRole("button", { name: "Outra data" }).click();
  await page.getByLabel("Escolha a data").fill(date);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

test("segmented buttons do not wrap at 960 px and the accounts control looks like a select", async ({ page }) => {
  await page.setViewportSize({ width: 960, height: 800 });
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await openCash(page);
  const buttons = page.getByTestId("cashflow-horizon").getByRole("button");
  await expect(buttons).toHaveCount(3);
  for (const button of await buttons.all()) {
    await expect(button).toHaveCSS("white-space", "nowrap");
    expect((await button.boundingBox())!.height).toBeLessThan(44);
  }
  const accounts = page.getByTestId("cashflow-accounts-button");
  await expect(accounts).toHaveClass(/fp-input/);
  await expect(accounts).toContainText("Contas: Todas as contas de caixa");
});

async function openCash(page: Page) {
  await goTo(page, "Relatórios");
  await page.getByRole("tab", { name: "Caixa", exact: true }).click();
  await expect(panel(page)).toBeVisible();
}

test("with nothing planned the projection says so and is labeled as a projection", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await openCash(page);

  // One indication only: a single strip, not a badge plus a sentence plus a pill.
  await expect(page.getByTestId("cashflow-strip")).toContainText("Projeção");
  await expect(page.getByTestId("cashflow-strip")).toContainText("Não é o saldo real");
  await expect(panel(page).getByText(/Projeção/)).toHaveCount(1);
  await expect(page.getByTestId("cashflow-horizon").getByRole("button", { name: "6 meses" })).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("heading", { name: "Nada previsto neste horizonte" })).toBeVisible();
  await expect(page.getByTestId("cashflow-warning")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("a rent bigger than the balance warns, shows the lowest point and the event table", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await newSchedule(page, "Aluguel", "150000", { days: "20" });
  await openCash(page);

  await expect(page.getByTestId("cashflow-start")).toHaveText(/R\$\s1\.000,00/);
  await expect(page.getByTestId("cashflow-warning")).toContainText("fica abaixo de zero a partir de 20/04/2026");
  // Six monthly rents out of R$ 1.000,00: the lowest point is the last day.
  await expect(page.getByTestId("cashflow-lowest")).toHaveText(/−R\$\s8\.000,00/);
  await expect(panel(page).locator(".lc-root-container").first()).toBeAttached();

  const rows = page.getByTestId("cashflow-event");
  await expect(rows.first()).toContainText("Aluguel");
  await expect(rows.first()).toContainText("Nubank");
  await expect(rows.first()).toContainText(/−R\$\s1\.500,00/);
  await expect(rows.first()).toContainText(/−R\$\s500,00/); // running balance
  await expect(rows.first()).not.toContainText("Ponto mais baixo");
  await expect(rows.last()).toContainText("Ponto mais baixo");
});

test("changing the horizon rewrites the URL and shows more of the future", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await newSchedule(page, "Aluguel", "150000", { days: "20" });
  await openCash(page);

  const rows = page.getByTestId("cashflow-event");
  await expect(rows).toHaveCount(6);
  await page.getByTestId("cashflow-horizon").getByRole("button", { name: "12 meses" }).click();
  await expect(rows).toHaveCount(12);
  expect(hash(page)).toContain("horizonte=12");
  await page.getByTestId("cashflow-horizon").getByRole("button", { name: "3 meses" }).click();
  await expect(rows).toHaveCount(3);
  expect(hash(page)).toContain("horizonte=3");
});

test("a forecast without an amount is listed apart and links to the schedule", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await newSchedule(page, "Conta de luz", "", { unknown: true, days: "25" });
  await openCash(page);

  const pending = page.getByTestId("cashflow-pending");
  await expect(pending).toContainText("Fora da projeção");
  // Six monthly occurrences are one row with the count and the date range, and one link.
  const items = pending.getByTestId("cashflow-pending-item");
  await expect(items).toHaveCount(1);
  await expect(items.first()).toContainText("Conta de luz");
  await expect(items.first()).toContainText(/6 ocorrências sem valor definido, de 25\/04\/2026 a 25\/09\/2026/);
  await expect(pending).toContainText("Fora da projeção (1)");
  await expect(pending.getByRole("link")).toHaveCount(1);
  await expect(page.getByTestId("cashflow-event")).toHaveCount(0);
  await pending.getByRole("link", { name: "Definir valor de Conta de luz" }).click();
  await expect(page).toHaveURL(/#\/planejar/);
});

test("a card that was never paid asks which account pays it, once, and then counts the fatura", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }, { name: "Visa", kind: "credit_card", closingDay: 10, dueDay: 17 }] });
  await spendOnCard(page, "7000", "Visa", "2026-04-02");
  await openCash(page);

  const ask = page.getByTestId(/cashflow-payer-/);
  await expect(ask).toContainText("De qual conta você paga a fatura?");
  // The question is a row of the list, below the summary numbers.
  const summaryBox = (await page.getByTestId("cashflow-summary").boundingBox())!;
  expect((await ask.boundingBox())!.y).toBeGreaterThan(summaryBox.y + summaryBox.height - 1);
  await expect(page.getByTestId("cashflow-event")).toHaveCount(0);
  await ask.getByLabel("Conta que paga Visa").selectOption({ label: "Nubank" });

  await expect(ask).toHaveCount(0);
  const row = page.getByTestId("cashflow-event").first();
  await expect(row).toContainText("Fatura Visa");
  await expect(row).toContainText("17/04/2026");
  await expect(row).toContainText(/−R\$\s70,00/);
  await expect(row).toContainText("valor estimado");

  // Leaving the tab and coming back keeps the answer for the session.
  await goTo(page, "Início");
  await openCash(page);
  await expect(page.getByTestId("cashflow-event").first()).toContainText("Fatura Visa");
  await expect(page.getByTestId(/cashflow-payer-/)).toHaveCount(0);
});
