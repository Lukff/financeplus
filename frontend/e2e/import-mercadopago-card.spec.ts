import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { dropFile, goTo, openLedger } from "./helpers";

// The Mercado Pago credit card invoice (PDF) on the mock bindings. The browser cannot parse a PDF, so
// the mock recognises the synthetic invoice of testdata/importers/mercadopago and returns what the Go
// importer yields for it: 13 lines (the payment of the previous invoice first), two cards, and the
// interest of the previous month printed only in the summary.

const MP = "testdata/importers/mercadopago";
const INVOICE = "card-invoice.pdf";
const STATEMENT = "account-statement.csv";
const pdf = readFileSync(new URL(`../../${MP}/${INVOICE}`, import.meta.url));
const csv = readFileSync(new URL(`../../${MP}/${STATEMENT}`, import.meta.url), "utf-8");
const edited = (from: string, to: string) => Buffer.from(pdf.toString("latin1").replace(from, to), "latin1");

const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const rowOf = (page: Page, text: string | RegExp) => rows(page).filter({ hasText: text });
const payeeName = (row: ReturnType<typeof rowOf>) => row.getByTestId("payee-name");
const confirm = (page: Page, label: string | RegExp) => page.getByRole("button", { name: label });

async function dropInvoice(page: Page, content: Buffer | string = pdf) {
  await goTo(page, "Importar");
  await dropFile(page, INVOICE, content);
}

async function reviewInvoice(page: Page, account = "Mercado Pago cartão") {
  await dropInvoice(page);
  await expect(page.getByTestId("file-name")).toHaveText(INVOICE);
  await page.getByLabel("Em qual conta entra?").selectOption({ label: account });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
}

/** Imports the account statement CSV into the bank account, so its card payment exists on the bank side. */
async function importStatement(page: Page) {
  await goTo(page, "Importar");
  await dropFile(page, STATEMENT, csv);
  await page.getByLabel("Em qual conta entra?").selectOption({ label: "Mercado Pago" });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await confirm(page, "Importar 8 lançamentos").click();
  await expect(page.getByText("8 lançamentos importados")).toBeVisible();
}

async function setup(page: Page) {
  await openLedger(page, {
    accounts: [{ name: "Mercado Pago" }, { name: "Mercado Pago cartão", kind: "credit_card" }],
  });
}

test("imports the card invoice: summary, payment paired with the bank side, payees, commit and no repeat", async ({
  page,
}) => {
  await setup(page);
  await importStatement(page);
  await reviewInvoice(page);

  // The invoice summary: dates, total, per-card lines and the charge that has no line.
  await expect(page.getByTestId("invoice-summary")).toBeVisible();
  await expect(page.getByTestId("invoice-closing")).toContainText("27/03/2026");
  await expect(page.getByTestId("invoice-due")).toContainText("06/04/2026");
  await expect(page.getByTestId("invoice-total")).toContainText("1.827,50");
  await expect(page.getByTestId("invoice-cards")).toContainText("Cartão final 4821: 9 lançamentos");
  await expect(page.getByTestId("invoice-cards")).toContainText("Cartão final 7305: 3 lançamentos");
  await expect(page.getByTestId("invoice-cards")).toHaveCSS("list-style-type", "none");
  await expect(page.getByTestId("invoice-summary-only")).toContainText("Encargos só no resumo da fatura");
  await expect(page.getByTestId("invoice-charge-interest")).toContainText("Juros do mês anterior: R$");
  await expect(page.getByTestId("invoice-charge-interest")).toContainText("3,25");
  // Information only: it never becomes a line.
  await expect(rows(page)).toHaveCount(13);
  await expect(rowOf(page, /Juros/)).toHaveCount(0);

  // The invoice payment pairs with the bank-side payment imported from the account statement.
  const pair = page.locator('[data-status="transfer_pair"]');
  await expect(pair).toHaveCount(1);
  await expect(page.locator('[data-status="new"]')).toHaveCount(12);
  await expect(pair).toContainText("Pagamento da fatura de fevereiro/2026");
  await expect(pair).toContainText("Transferência provável");
  await expect(pair).toContainText("Mercado Pago");
  await pair.getByRole("button", { name: "Vincular como transferência" }).click();
  await expect(pair).toContainText("Vira transferência");
  await expect(page.getByTestId("sum-create")).toHaveText("12");
  await expect(page.getByTestId("sum-linked")).toContainText("1 linha vira transferência");

  // Payees: merchants without the installment text, refunds with the merchant, charges without payee.
  await expect(payeeName(rowOf(page, "Loja Teste Eletro Parcela 2 de 6"))).toHaveText("Loja Teste Eletro");
  await expect(payeeName(rowOf(page, "Estorno Livraria Inventada"))).toHaveText("Livraria Inventada");
  await expect(payeeName(rowOf(page, "Devolução Farmácia Exemplo"))).toHaveText("Farmácia Exemplo");
  await expect(payeeName(rowOf(page, "IOF de compra internacional"))).toHaveText("Sem favorecido");

  await confirm(page, "Importar 13 lançamentos").click();
  await expect(page.getByRole("heading", { name: "Extrato de Mercado Pago cartão" })).toBeVisible();
  await expect(page.getByText("12 lançamentos importados")).toBeVisible();
  await expect(page.getByText("1 linha virou transferência com um lançamento que você já tinha.")).toBeVisible();

  // The same invoice again: all duplicates.
  await reviewInvoice(page);
  await expect(page.getByTestId("same-file")).toBeVisible();
  await expect(page.getByTestId("sum-create")).toHaveText("0");
  await expect(page.locator('[data-status="duplicate"]')).toHaveCount(13);
  await expect(confirm(page, "Nada para importar")).toBeDisabled();
});

test("without the bank-side payment the invoice payment is just a new line", async ({ page }) => {
  await setup(page);
  await reviewInvoice(page);
  await expect(page.getByTestId("sum-create")).toHaveText("13");
  await expect(page.locator('[data-status="transfer_pair"]')).toHaveCount(0);
  await expect(page.locator('[data-status="new"]')).toHaveCount(13);
  await expect(page.getByTestId("invoice-summary")).toBeVisible();
});

test("an invoice whose total does not add up is refused, naming the check", async ({ page }) => {
  await setup(page);
  await dropInvoice(page, edited("Total R$ 1.827,50", "Total R$ 1.827,60"));
  const error = page.getByTestId("read-error");
  await expect(error).toContainText("O resumo da fatura não fecha");
  await expect(error).toContainText("1.827,60");
  await expect(error).toContainText("1.827,50");
  await expect(error).toContainText("Nada foi importado");
});

test("a PDF that cannot be read says why", async ({ page }) => {
  await setup(page);
  await dropInvoice(page, "%PDF-1.4\nthis is not a real invoice\n");
  await expect(page.getByTestId("read-error")).toContainText("parece danificado");

  await dropInvoice(page, edited("%%EOF", "%%EOF\n/Encrypt 9 0 R"));
  await expect(page.getByTestId("read-error")).toContainText("protegido por senha");
});
