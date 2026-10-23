import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { createChecking, dropFile, goTo, openLedger } from "./helpers";

// The Mercado Pago account statement (CSV) on the mock bindings, with the synthetic sample of
// testdata/importers/mercadopago: 8 lines, 2 of them yield (no payee), 1 the card statement payment.

const FILE = "account-statement.csv";
const csv = readFileSync(new URL(`../../testdata/importers/mercadopago/${FILE}`, import.meta.url), "utf-8");

const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const rowOf = (page: Page, text: string | RegExp) => rows(page).filter({ hasText: text });
const payeeName = (row: ReturnType<typeof rowOf>) => row.getByTestId("payee-name");
const confirm = (page: Page, label: string | RegExp) => page.getByRole("button", { name: label });

async function drop(page: Page, content: string) {
  await goTo(page, "Importar");
  await dropFile(page, FILE, content);
}

async function review(page: Page, account: string) {
  await drop(page, csv);
  await expect(page.getByTestId("file-name")).toHaveText(FILE);
  await page.getByLabel("Em qual conta entra?").selectOption({ label: account });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
}

test("imports the Mercado Pago statement: review, payees, commit and no repeat", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Mercado Pago");

  await review(page, "Mercado Pago");
  await expect(page.getByTestId("sum-create")).toHaveText("8");
  await expect(page.getByTestId("sum-in")).toContainText("393,33");
  await expect(page.getByTestId("sum-out")).toContainText("888,40");
  await expect(page.getByTestId("balance-check")).toContainText("R$ 1.004,93");
  await expect(rows(page)).toHaveCount(8);

  // Payees come from the counterparty in the movement type; yield and the card payment have none.
  await expect(payeeName(rowOf(page, "Pix enviado Joao Exemplo Pereira"))).toHaveText("Joao Exemplo Pereira");
  await expect(payeeName(rowOf(page, "Pix recebido Maria Teste da Silva"))).toHaveText("Maria Teste da Silva");
  await expect(payeeName(rowOf(page, "Estorno Pix enviado Padaria Exemplo"))).toHaveText("Padaria Exemplo Ltda");
  await expect(payeeName(rowOf(page, "Rendimentos").first())).toHaveText("Sem favorecido");
  await expect(payeeName(rowOf(page, "Pagamento de fatura do cartao"))).toHaveText("Sem favorecido");

  await confirm(page, "Importar 8 lançamentos").click();
  await expect(page.getByRole("heading", { name: "Extrato de Mercado Pago" })).toBeVisible();
  await expect(page.getByText("8 lançamentos importados")).toBeVisible();

  // The same file again: all duplicates.
  await review(page, "Mercado Pago");
  await expect(page.getByTestId("same-file")).toBeVisible();
  await expect(page.getByTestId("sum-create")).toHaveText("0");
  await expect(page.locator('[data-status="duplicate"]')).toHaveCount(8);
  await expect(confirm(page, "Nada para importar")).toBeDisabled();
});

test("a statement whose balances do not add up is refused, naming the line", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Mercado Pago");
  await drop(page, csv.replace(";-120,00;", ";-121,00;"));
  await expect(page.getByTestId("read-error")).toContainText("não fecha na linha 9");
  await expect(page.getByTestId("read-error")).toContainText("Nada foi importado");
});

test("a statement with no movements says it has no lines", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Mercado Pago");
  const empty = csv.split("\n").slice(0, 4).join("\n").replace("1500,00;393,33;-888,40;1004,93", "10,00;0,00;0,00;10,00") + "\n";
  await drop(page, empty);
  await expect(page.getByTestId("read-error")).toContainText("não tem nenhum lançamento");
});
