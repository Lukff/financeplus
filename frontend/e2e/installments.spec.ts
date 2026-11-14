import { expect, test, type Page } from "@playwright/test";
import { clickRowAction, goTo, openLedger, openQuickEntry } from "./helpers";

// The mock backend reads "today" from window.__mockToday so the dates are the same every day.
const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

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

async function openEntry(page: Page, digits: string, description: string, from: string, date: string) {
  await goTo(page, "Início");
  await openQuickEntry(page, "Gastei");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByLabel("Saiu de").selectOption({ label: from });
  await page.getByRole("button", { name: "Outra data" }).click();
  await page.getByLabel("Escolha a data").fill(date);
}

async function spendOn(page: Page, digits: string, description: string, from: string, date: string) {
  await openEntry(page, digits, description, from, date);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** A purchase of R$ 100,00 in 4 installments on the first of April (installment 1 is posted). */
async function buyInInstallments(page: Page, card: string, description = "Fogão", digits = "10000", count = "4x") {
  await openEntry(page, digits, description, card, "2026-04-02");
  await page.getByLabel("Parcelar esta compra").check();
  await page.getByLabel("Em quantas parcelas").selectOption(count);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function openRegister(page: Page, name: string) {
  await goTo(page, "Contas");
  await page.getByRole("link", { name: `Abrir o extrato de ${name}`, exact: true }).click();
  await expect(page.getByRole("heading", { name: `Extrato de ${name}` })).toBeVisible();
}

async function setup(page: Page) {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 500000 }, { name: "Visa", kind: "credit_card", closingDay: 10, dueDay: 17 }] });
}

test("a purchase on the card can be split into installments, shown before saving", async ({ page }) => {
  await setup(page);
  await openEntry(page, "10000", "Fogão", "Visa", "2026-04-02");
  await expect(page.getByLabel("Parcelar esta compra")).toBeVisible();
  await page.getByLabel("Parcelar esta compra").check();
  await page.getByLabel("Em quantas parcelas").selectOption("4x");

  const preview = page.getByTestId("inst-preview");
  await expect(preview.getByRole("row")).toHaveCount(5); // header + 4
  await expect(preview).toContainText("25,00");
  await expect(preview).toContainText("Prevista");
  await expect(page.getByTestId("inst-total")).toContainText("R$ 100,00");

  // The amount can be read as per installment.
  await page.getByRole("button", { name: "o de cada parcela" }).click();
  await expect(page.getByTestId("inst-total")).toContainText("R$ 400,00");
  await page.getByRole("button", { name: "o total da compra" }).click();

  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("Compra parcelada em 4 vezes: R$ 100,00.")).toBeVisible();

  await openRegister(page, "Visa");
  // Installment 1 is posted, 2 to 4 are forecast and shown apart, never in the balance.
  await expect(page.getByTestId("plan-badge").first()).toBeVisible();
  const upcoming = page.getByTestId("upcoming");
  await upcoming.getByRole("button", { name: "Tudo" }).click();
  await expect(upcoming.getByTestId("upcoming-row")).toHaveCount(3);
  await expect(upcoming).toContainText("Fogão");
  await expect(page.getByText("Devo agora").first()).toBeVisible();
  // Rows under "Previstos" omit the visible "Previsto" badge (sr-only only); future card
  // installments read as spending with "−".
  const row = upcoming.getByTestId("upcoming-row").first();
  await expect(row.locator(".fp-badge--forecast")).toHaveCount(0);
  await expect(row.locator(".fp-sr")).toHaveText("Previsto");
  await expect(row.getByRole("cell").nth(3)).toContainText("−25,00");
});

test("an installment purchase asks for a name and the card's days", async ({ page }) => {
  await setup(page);
  await openEntry(page, "10000", "", "Visa", "2026-04-02");
  await page.getByLabel("Descrição").fill("");
  await page.getByLabel("Parcelar esta compra").check();
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByText("Dê um nome à compra para poder parcelá-la.")).toBeVisible();
});

test("the faturas show the installments one per statement, the future ones as forecast", async ({ page }) => {
  await setup(page);
  await buyInInstallments(page, "Visa");
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Visa", exact: true }).click();
  await page.getByRole("button", { name: "Faturas" }).click();

  await expect(page.getByTestId("statement-total-2026-04")).toContainText("25,00");
  const may = page.getByTestId("statement-2026-05");
  await expect(may).toContainText("Previsto: R$ 25,00");
  await may.getByRole("button").first().click();
  await expect(may).toContainText("Fogão");
  await expect(may.getByTestId("plan-badge")).toContainText("2 de 4");
  await expect(page.getByTestId("statement-2026-06")).toBeVisible();
  await expect(page.getByTestId("statement-2026-07")).toBeVisible();
});

test("the plan opens from the badge and anticipating records the discount apart", async ({ page }) => {
  await setup(page);
  await buyInInstallments(page, "Visa");
  await openRegister(page, "Visa");
  await page.getByTestId("plan-badge").first().click();

  const plan = page.getByRole("dialog", { name: /^Compra parcelada: Fogão/ });
  await expect(plan.getByTestId("plan-paid")).toContainText("R$ 25,00");
  await expect(plan.getByTestId("plan-left")).toContainText("R$ 75,00");

  await plan.getByRole("button", { name: "Antecipar parcelas" }).click();
  const ant = page.getByRole("dialog", { name: "Antecipar parcelas" });
  await ant.getByLabel(/3\/4 ·/).check();
  await ant.getByLabel(/4\/4 ·/).check();
  await expect(ant.getByTestId("ant-sum")).toContainText("R$ 50,00");
  await ant.getByLabel("Desconto dado pelo banco").fill("300");
  await ant.getByLabel("Dia da antecipação").fill("2026-04-05");
  await ant.getByRole("button", { name: "Antecipar" }).click();
  await expect(page.getByText("Parcelas antecipadas.")).toBeVisible();

  // Full values stay; the discount is its own line and the plan shows what it saved.
  await expect(plan.getByTestId("plan-paid")).toContainText("R$ 75,00");
  await expect(plan.getByTestId("plan-left")).toContainText("R$ 25,00");
  await expect(plan.getByTestId("plan-discount")).toContainText("R$ 3,00");
  await expect(plan.getByTestId("plan-row-3")).toContainText("Lançada");

  // The open fatura holds 25 + 50 - 3, the future ones lost installments 3 and 4.
  await page.keyboard.press("Escape");
  await openRegister(page, "Visa");
  await page.getByRole("button", { name: "Faturas" }).click();
  await expect(page.getByTestId("statement-total-2026-04")).toContainText("72,00");
  await expect(page.getByTestId("statement-2026-06")).toHaveCount(0);
});

test("the installments still to come can be changed, resized or cancelled", async ({ page }) => {
  await setup(page);
  await buyInInstallments(page, "Visa");
  await openRegister(page, "Visa");
  await page.getByTestId("plan-badge").first().click();
  const plan = page.getByRole("dialog", { name: /^Compra parcelada: Fogão/ });

  await plan.getByRole("button", { name: "Mudar as próximas" }).click();
  const edit = page.getByRole("dialog", { name: "Mudar as próximas parcelas" });
  await edit.getByLabel("Novo valor de cada parcela").fill("3000");
  await edit.getByRole("button", { name: "Salvar" }).click();
  await expect(plan.getByTestId("plan-left")).toContainText("R$ 90,00");

  await plan.getByRole("button", { name: /^Mais ações: compra/ }).click();
  await page.getByRole("menuitem", { name: "Mudar quantidade ou total" }).click();
  const resize = page.getByRole("dialog", { name: "Mudar quantidade ou total" });
  await resize.getByLabel("Quantidade de parcelas").selectOption("5x");
  await resize.getByLabel("Total da compra").fill("12500");
  await resize.getByRole("button", { name: "Salvar" }).click();
  await expect(plan.getByTestId("plan-row-5")).toBeVisible();
  await expect(plan.getByTestId("plan-paid")).toContainText("R$ 25,00");

  await plan.getByRole("button", { name: /^Mais ações: compra/ }).click();
  await page.getByRole("menuitem", { name: "Cancelar parcelas restantes" }).click();
  await page.getByRole("dialog", { name: "Cancelar as parcelas restantes?" }).getByRole("button", { name: "Cancelar parcelas" }).click();
  await expect(plan.getByText("As parcelas restantes foram canceladas.")).toBeVisible();
  await expect(plan.getByTestId("plan-left")).toContainText("R$ 0,00");

  await page.keyboard.press("Escape");
  await expect(page.getByTestId("upcoming")).toHaveCount(0);
});

test("installments imported one by one are grouped into a plan, and one can be taken out", async ({ page }) => {
  await setup(page);
  await spendOn(page, "3350", "Loja Exemplo - Parcela 2/5", "Visa", "2026-03-05");
  await spendOn(page, "3350", "Loja Exemplo - Parcela 3/5", "Visa", "2026-04-02");
  await openRegister(page, "Visa");

  await page.getByRole("checkbox", { name: /Loja Exemplo - Parcela 2\/5/ }).check();
  await page.getByRole("checkbox", { name: /Loja Exemplo - Parcela 3\/5/ }).check();
  await page.getByRole("button", { name: "Agrupar como parcelas" }).click();
  await page.getByRole("dialog", { name: "Agrupar como parcelas de uma compra" }).getByRole("button", { name: "Agrupar" }).click();

  // The markers give the numbers and the count; the missing ones are created as forecast.
  const plan = page.getByRole("dialog", { name: /^Compra parcelada: Loja Exemplo/ });
  await expect(plan.getByTestId("plan-row-1")).toContainText("Prevista");
  await expect(plan.getByTestId("plan-row-2")).toContainText("Lançada");
  await expect(plan.getByTestId("plan-row-3")).toContainText("Lançada");
  await expect(plan.getByTestId("plan-row-5")).toContainText("Prevista");

  // Taking one out renumbers what is left.
  await plan.getByRole("button", { name: "Tirar a parcela 5 da compra parcelada" }).click();
  await page.getByRole("dialog", { name: "Tirar da compra parcelada?" }).getByRole("button", { name: "Tirar da compra" }).click();
  await expect(plan.getByTestId("plan-row-5")).toHaveCount(0);
  await expect(plan.getByText("4 parcelas")).toBeVisible();
  // The generated descriptions follow the new count, posted ones included.
  await page.keyboard.press("Escape");
  await expect(page.getByRole("checkbox", { name: /Loja Exemplo - Parcela 3\/4/ })).toBeVisible();
  await expect(page.getByRole("checkbox", { name: /Loja Exemplo - Parcela 3\/5/ })).toHaveCount(0);
});

test("the plan opens from the transaction details and the register can show only that purchase", async ({ page }) => {
  await setup(page);
  await buyInInstallments(page, "Visa");
  await spendOn(page, "500", "Café", "Visa", "2026-04-03");
  await openRegister(page, "Visa");

  await clickRowAction(page.getByRole("button", { name: /^Mais ações: Fogão/ }).first());
  await page.getByRole("menuitem", { name: /Ver os detalhes do lançamento Fogão/ }).click();
  const details = page.getByRole("dialog");
  const section = details.getByTestId("txd-plan");
  await expect(section).toContainText("1 de 4");
  await expect(section).toContainText("4 de 4");
  await section.getByRole("button", { name: "Abrir a compra" }).click();

  const plan = page.getByRole("dialog", { name: /^Compra parcelada: Fogão/ });
  await plan.getByRole("button", { name: "Ver só esta compra no extrato" }).click();
  await expect(page.getByTestId("plan-filter")).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Café" })).toHaveCount(0);
  await page.getByRole("button", { name: "Mostrar tudo" }).click();
  await expect(page.getByRole("row").filter({ hasText: "Café" })).toBeVisible();
});

test("a long plan opens with its whole table inside the dialog, no sideways scroll", async ({ page }) => {
  await setup(page);
  await buyInInstallments(page, "Visa", "Casa Exemplo", "166800", "12x");
  await openRegister(page, "Visa");
  await page.getByTestId("plan-badge").first().click();
  const plan = page.getByRole("dialog", { name: /^Compra parcelada: Casa Exemplo/ });
  await expect(plan.getByTestId("plan-row-12")).toBeVisible();
  expect(await plan.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
});
