import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger, clickRowAction } from "./helpers";

// The mock backend reads "today" from window.__mockToday so the faturas are the same every day.
const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

async function createCard(page: Page, name: string, closing?: string, due?: string) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  await page.getByRole("button", { name: "Cartão de crédito" }).click();
  await page.getByLabel("Nome", { exact: true }).fill(name);
  if (closing) await page.getByLabel("Fecha dia").selectOption(closing);
  if (due) await page.getByLabel("Vence dia").selectOption(due);
  await page.getByRole("button", { name: "Criar conta" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function spendOn(page: Page, digits: string, description: string, from: string, date: string) {
  await goTo(page, "Início");
  await page.getByRole("button", { name: /^Gastei/ }).click();
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByLabel("Saiu de").selectOption({ label: from });
  await page.getByRole("button", { name: "Outra data" }).click();
  await page.getByLabel("Escolha a data").fill(date);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function openStatements(page: Page, name: string) {
  await goTo(page, "Contas");
  await page.getByRole("link", { name: `Abrir o extrato de ${name}`, exact: true }).click();
  await page.getByRole("button", { name: "Faturas" }).click();
  await expect(page.getByRole("heading", { name: `Faturas de ${name}` })).toBeVisible();
}

test("a card with its days shows the open and the closed faturas", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Visa", "10", "17");
  // 2026-03-11 .. 2026-04-10 is the open fatura today (April 5th); March's closed on the 10th.
  await spendOn(page, "10000", "Mercado de março", "Visa", "2026-03-05");
  await spendOn(page, "2500", "Fechamento de março", "Visa", "2026-03-10");
  await spendOn(page, "4000", "Primeiro dia da aberta", "Visa", "2026-03-11");
  await spendOn(page, "7000", "Farmácia", "Visa", "2026-04-02");

  await openStatements(page, "Visa");
  const open = page.getByTestId("statement-2026-04");
  await expect(open).toHaveAttribute("data-state", "open");
  // One status per fatura: the open one says "Aberta" and nothing else.
  await expect(open.locator(".fp-badge")).toHaveText(["Aberta"]);
  await expect(page.getByTestId("statement-total-2026-04")).toContainText("110,00");
  await expect(open).toContainText("Fecha em");
  await expect(open).toContainText("faltam 5 dias");
  // The open fatura starts expanded; the purchase on the closing day is in March's.
  await expect(open).toContainText("Farmácia");
  await expect(open).toContainText("Primeiro dia da aberta");
  await expect(open).not.toContainText("Fechamento de março");

  const march = page.getByTestId("statement-2026-03");
  await expect(march).toHaveAttribute("data-state", "closed");
  // Closed and not paid: "A pagar", never "Fechada" next to a payment badge.
  await expect(march.locator(".fp-badge")).toHaveText(["A pagar"]);
  await expect(page.getByTestId("statement-total-2026-03")).toContainText("125,00");
  await march.getByRole("button").first().click();
  await expect(march).toContainText("Fechamento de março");
  await expect(march).toContainText("Mercado de março");

  await expect(page.getByText("Nada previsto para as próximas faturas.")).toBeVisible();
});

test("a card without its days asks for them and then shows the fatura", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Sem dias");
  await openStatements(page, "Sem dias");
  await expect(page.getByRole("heading", { name: "Falta saber quando a fatura fecha" })).toBeVisible();

  await page.getByRole("button", { name: "Informar os dias" }).click();
  const dialog = page.getByRole("dialog", { name: "Dias da fatura" });
  await expect(dialog.getByRole("button", { name: "Salvar" })).toBeDisabled();
  await dialog.getByLabel("Fecha dia").selectOption("25");
  await dialog.getByLabel("Vence dia").selectOption("5");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  // Closing on the 25th: today (April 5th) is in the fatura that closes on April 25th.
  await expect(page.getByTestId("statement-2026-04")).toContainText("Fecha em");
  await expect(page.getByTestId("statement-2026-04")).toContainText("Vence em");
});

test("the days of an existing card are edited from the account dialog", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Visa", "10", "17");
  await goTo(page, "Contas");
  await clickRowAction(page.getByRole("button", { name: "Editar a conta Visa" }));
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByLabel("Fecha dia")).toHaveValue("10");
  await dialog.getByLabel("Fecha dia").selectOption("20");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await clickRowAction(page.getByRole("button", { name: "Editar a conta Visa" }));
  await expect(page.getByRole("dialog").getByLabel("Fecha dia")).toHaveValue("20");
});

test("only credit cards offer the faturas and the days", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  await expect(page.getByRole("button", { name: "Faturas" })).toHaveCount(0);

  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  await expect(page.getByLabel("Fecha dia")).toHaveCount(0);
  await page.getByRole("button", { name: "Cartão de crédito" }).click();
  await expect(page.getByLabel("Fecha dia")).toBeVisible();
});

test("the Home shows the open fatura of a card that has its days", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await createCard(page, "Visa", "10", "17");
  await spendOn(page, "5990", "Mercado", "Visa", "2026-04-02");
  await goTo(page, "Início");
  const line = page.locator("li.fp-acc").filter({ hasText: "Visa" }).getByTestId(/home-statement-/);
  await expect(line).toContainText("Fatura aberta: R$ 59,90");
  await expect(line).toContainText("17/04/2026");
});

// ---------- paying a fatura (M4-S2) ----------

async function transferTo(page: Page, digits: string, description: string, from: string, to: string, date: string) {
  await goTo(page, "Início");
  await page.getByRole("button", { name: /^Transferi/ }).click();
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByLabel("Saiu de").selectOption({ label: from });
  await page.getByLabel("Foi para").selectOption({ label: to });
  await page.getByRole("button", { name: "Outra data" }).click();
  await page.getByLabel("Escolha a data").fill(date);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function setup(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "500000");
  await createCard(page, "Visa", "10", "17");
  await spendOn(page, "10000", "Mercado", "Visa", "2026-03-05");
  await spendOn(page, "2500", "Padaria", "Visa", "2026-03-09");
  await openStatements(page, "Visa");
  await page.getByTestId("statement-2026-03").getByRole("button").first().click();
  return page.getByTestId("statement-2026-03");
}

test("paying a fatura in full marks it as paga", async ({ page }) => {
  const march = await setup(page);
  await march.getByRole("button", { name: /^Registrar o pagamento da fatura de/ }).click();
  const dialog = page.getByRole("dialog", { name: /^Registrar o pagamento da fatura de/ });
  // The remaining total comes filled in; the due date (17 March) is already past, so the date is today.
  await expect(dialog.getByLabel("Valor pago")).toHaveValue("125,00");
  await expect(dialog.getByLabel("Data do pagamento")).toHaveValue(TODAY);
  await dialog.getByRole("button", { name: "Registrar pagamento", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await expect(page.getByTestId("payment-state-2026-03")).toHaveText("Paga");
  await expect(march).not.toContainText("A pagar");
  await expect(march).not.toContainText("Fechada");
  await expect(page.getByTestId("payments-2026-03")).toContainText("125,00");
  // The total of the fatura does not include the payment.
  await expect(page.getByTestId("statement-total-2026-03")).toContainText("125,00");
});

test("a partial payment leaves the rest to pay, and a second one finishes it", async ({ page }) => {
  const march = await setup(page);
  await march.getByRole("button", { name: /^Registrar o pagamento da fatura de/ }).click();
  let dialog = page.getByRole("dialog", { name: /^Registrar o pagamento da fatura de/ });
  await dialog.getByLabel("Valor pago").fill("4000");
  await dialog.getByRole("button", { name: "Registrar pagamento", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByTestId("payment-state-2026-03")).toHaveText("Paga em parte");
  await expect(page.getByTestId("remaining-2026-03")).toContainText("Falta R$ 85,00");

  await march.getByRole("button", { name: /^Registrar o pagamento da fatura de/ }).click();
  dialog = page.getByRole("dialog", { name: /^Registrar o pagamento da fatura de/ });
  await expect(dialog.getByLabel("Valor pago")).toHaveValue("85,00");
  await dialog.getByRole("button", { name: "Registrar pagamento", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByTestId("payment-state-2026-03")).toHaveText("Paga");
});

test("paying more than the total warns about the credit and keeps the surplus visible", async ({ page }) => {
  const march = await setup(page);
  await march.getByRole("button", { name: /^Registrar o pagamento da fatura de/ }).click();
  const dialog = page.getByRole("dialog", { name: /^Registrar o pagamento da fatura de/ });
  await dialog.getByLabel("Valor pago").fill("15000");
  await expect(dialog.getByRole("status")).toContainText("crédito no cartão");
  await dialog.getByRole("button", { name: "Registrar pagamento", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByTestId("remaining-2026-03")).toContainText("Crédito de R$ 25,00");
});

test("an existing transfer is suggested and linked only when the user chooses, and it can be unlinked", async ({ page }) => {
  const march = await setup(page);
  await transferTo(page, "12500", "Pix para o cartão", "Nubank", "Visa", "2026-03-16");
  await openStatements(page, "Visa");
  await page.getByTestId("statement-2026-03").getByRole("button").first().click();

  // Nothing is linked by itself.
  await expect(page.getByTestId("payment-state-2026-03")).toHaveCount(0);
  await march.getByRole("button", { name: "Vincular um pagamento já registrado" }).click();
  const suggestions = page.getByTestId("suggestions-2026-03");
  await expect(suggestions).toContainText("Pix para o cartão");
  await suggestions.getByRole("button", { name: /^Vincular o pagamento de/ }).click();

  await expect(page.getByTestId("payment-state-2026-03")).toHaveText("Paga");
  await expect(page.getByTestId("payments-2026-03")).toContainText("Pix para o cartão");

  await page.getByTestId("payments-2026-03").getByRole("button", { name: /^Desvincular o pagamento de/ }).click();
  await expect(page.getByTestId("payment-state-2026-03")).toHaveCount(0);
  // The transfer is still there: the card's register keeps it.
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Visa", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: "Pix para o cartão" })).toBeVisible();
});

