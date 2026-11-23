import { expect, test, type Locator, type Page } from "@playwright/test";
import { ACCOUNT, CARD, createCard, dropFile, goTo, openLedger, review } from "./helpers";

// Payees proposed from the raw description in the import review, and the aliases that remember
// them (Favorecidos screen), on the mock bindings.

const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const rowOf = (page: Page, text: string | RegExp) => rows(page).filter({ hasText: text });
const payeeName = (row: Locator) => row.getByTestId("payee-name");
const importButton = (page: Page) =>
  page.getByRole("button", { name: /^Importar \d+ lançamentos?$|^Importar 1 lançamento$/ });

/** A minimal card statement, in the same OFX dialect as the Nubank samples. */
function cardOfx(lines: { date: string; amount: string; fitid: string; memo: string }[]): string {
  const trns = lines
    .map(
      (l) =>
        `<STMTTRN>\n<TRNTYPE>DEBIT</TRNTYPE>\n<DTPOSTED>${l.date}000000[-3:GMT]</DTPOSTED>\n<TRNAMT>${l.amount}</TRNAMT>\n<FITID>${l.fitid}</FITID>\n<MEMO>${l.memo}</MEMO>\n</STMTTRN>`,
    )
    .join("\n");
  return [
    "OFXHEADER:100",
    "DATA:OFXSGML",
    "VERSION:102",
    "SECURITY:NONE",
    "ENCODING:USASCII",
    "CHARSET:1252",
    "COMPRESSION:NONE",
    "OLDFILEUID:NONE",
    "NEWFILEUID:NONE",
    "<OFX>",
    "<CREDITCARDMSGSRSV1>",
    "<CCSTMTTRNRS>",
    "<CCSTMTRS>",
    "<CURDEF>BRL</CURDEF>",
    "<CCACCTFROM>",
    "<ACCTID>tiny-card</ACCTID>",
    "</CCACCTFROM>",
    "<BANKTRANLIST>",
    "<DTSTART>20260901000000[-3:GMT]</DTSTART>",
    "<DTEND>20261231000000[-3:GMT]</DTEND>",
    trns,
    "</BANKTRANLIST>",
    "</CCSTMTRS>",
    "</CCSTMTTRNRS>",
    "</CREDITCARDMSGSRSV1>",
    "</OFX>",
    "",
  ].join("\n");
}

async function reviewTiny(page: Page, name: string, lines: Parameters<typeof cardOfx>[0], account: string) {
  await goTo(page, "Importar");
  await dropFile(page, name, cardOfx(lines));
  await expect(page.getByTestId("file-name")).toHaveText(name);
  await page.getByLabel("Em qual conta entra?").selectOption({ label: account });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
}

const aliasRows = (page: Page) =>
  page
    .getByTestId("aliases")
    .getByRole("row")
    .filter({ hasNot: page.getByRole("columnheader") });

test("the review proposes a clean payee from the raw description, keeping the raw text", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }, { name: "Nubank cartão", kind: "credit_card" }] });

  await review(page, ACCOUNT, "Nubank");
  // Pix out: the counterparty name, with the masked document and the bank kept apart.
  const pix = rowOf(page, "enviada pelo Pix - JOAO EXEMPLO PEREIRA").first();
  await expect(payeeName(pix)).toHaveText("Joao Exemplo Pereira");
  await expect(pix.getByText("Novo", { exact: true })).toBeVisible();
  await expect(pix).toContainText("NU PAGAMENTOS - IP (0260) · documento •••.222.222-••");
  // The raw memo is still what the line shows.
  await expect(pix).toContainText("Transferência enviada pelo Pix - JOAO EXEMPLO PEREIRA");
  // Pix in, a company with a full document (not shown), the debit prefix and the boleto prefix.
  await expect(payeeName(rowOf(page, "recebida pelo Pix - MARIA TESTE DA SILVA").first())).toHaveText(
    "Maria Teste da Silva",
  );
  const company = rowOf(page, "LOJA EXEMPLO DE RELOGIOS").first();
  await expect(payeeName(company)).toHaveText("Loja Exemplo de Relogios Ltda");
  await expect(company).toContainText("BANCO EXEMPLO S.A. (0999)");
  await expect(company).not.toContainText("documento"); // a full document is never kept apart from the raw memo
  await expect(payeeName(rowOf(page, "Compra no débito").first())).toHaveText("Exemplo Pedagio S.A*Atm Tmob");
  await expect(payeeName(rowOf(page, "Pagamento de boleto efetuado - ASSOCIACAO").first())).toHaveText(
    "Associacao Exemplo de Ensino",
  );
  // Movements of the user's own money get no payee and nothing to remember.
  const own = rowOf(page, "Aplicação RDB").first();
  await expect(payeeName(own)).toHaveText("Sem favorecido");
  await expect(own.getByRole("checkbox", { name: /Lembrar/ })).toHaveCount(0);
  await page.getByRole("button", { name: "Cancelar" }).click();

  // Card: installments, IOF and refunds all point at the merchant's name.
  await review(page, CARD, "Nubank cartão");
  await expect(payeeName(rowOf(page, "Escola Exemplo - Parcela 11/12").first())).toHaveText("Escola Exemplo");
  await expect(payeeName(rowOf(page, 'IOF de "Servico Exemplo"').first())).toHaveText("Servico Exemplo");
  await expect(payeeName(rowOf(page, "IOF de volta de Servico Exemplo").first())).toHaveText("Servico Exemplo");
  await expect(payeeName(rowOf(page, "Estorno de").first())).toHaveText("Amazon Marketplace");
  await expect(payeeName(rowOf(page, "Pagamento recebido").first())).toHaveText("Sem favorecido");
});

test("a new payee is remembered, proposed from the alias next time, and the alias can be edited and deleted", async ({
  page,
}) => {
  await openLedger(page);
  await createCard(page, "Nubank cartão");

  // 1. Create: the proposed payee is changed to another name; remembering is on by default for new payees.
  await reviewTiny(
    page,
    "fatura-1.ofx",
    [{ date: "20261001", amount: "-35.80", fitid: "t1", memo: "Padaria da Praca" }],
    "Nubank cartão",
  );
  const first = rowOf(page, "Padaria da Praca");
  await expect(payeeName(first)).toHaveText("Padaria da Praca");
  const remember = first.getByRole("checkbox", { name: /Lembrar o favorecido de Padaria da Praca/ });
  await expect(remember).toBeChecked();
  await first.getByRole("button", { name: /^Alterar o favorecido/ }).click();
  await first.getByRole("combobox", { name: "Favorecido" }).fill("Padaria Central");
  await page.getByRole("option", { name: "Criar “Padaria Central”" }).click();
  await first.getByRole("button", { name: "Pronto" }).click();
  await expect(payeeName(first)).toHaveText("Padaria Central");
  await expect(remember).toBeChecked();
  await importButton(page).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank cartão" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Padaria da Praca" })).toContainText("Padaria Central");

  await goTo(page, "Favorecidos");
  await expect(aliasRows(page)).toHaveCount(1);
  await expect(aliasRows(page).first()).toContainText("padaria da praca");
  await expect(aliasRows(page).first()).toContainText("For igual a");
  await expect(aliasRows(page).first()).toContainText("Padaria Central");

  // 2. Reuse: the next statement (an installment) proposes the payee from the alias; nothing to remember again.
  await reviewTiny(
    page,
    "fatura-2.ofx",
    [{ date: "20261101", amount: "-35.80", fitid: "t2", memo: "Padaria da Praca - Parcela 2/3" }],
    "Nubank cartão",
  );
  const second = rowOf(page, "Padaria da Praca - Parcela 2/3");
  await expect(payeeName(second)).toHaveText("Padaria Central");
  await expect(second.getByText("Lembrado", { exact: true })).toBeVisible();
  await expect(second.getByRole("checkbox", { name: /Lembrar/ })).toHaveCount(0);
  await page.getByRole("button", { name: "Cancelar" }).click();

  // 3. Edit: the match type changes; a duplicate of another alias is refused.
  await goTo(page, "Favorecidos");
  await page.getByRole("button", { name: "Editar o reconhecimento de padaria da praca" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Combina quando o texto do extrato").selectOption({ label: "Conter" });
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(dialog).toBeHidden();
  await expect(aliasRows(page).first()).toContainText("Conter");

  await page.getByRole("button", { name: "Novo reconhecimento" }).first().click();
  await dialog.getByRole("textbox", { name: "Texto do extrato" }).fill("  PADARIA da praca - parcela 1/2 ");
  await dialog.getByLabel("Combina quando o texto do extrato").selectOption({ label: "Conter" });
  await dialog.getByRole("combobox", { name: "Favorecido" }).fill("Padaria Central");
  await page.getByRole("option", { name: "Padaria Central" }).click();
  await dialog.getByRole("button", { name: "Criar reconhecimento" }).click();
  await expect(dialog).toContainText("Já existe um reconhecimento com esse texto");
  await dialog.getByRole("button", { name: "Cancelar" }).click();
  await expect(aliasRows(page)).toHaveCount(1);

  // 4. Delete: the payee already on the transaction stays; the next review no longer recognizes the text.
  await page.getByRole("button", { name: "Excluir o reconhecimento de padaria da praca" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Excluir" }).click();
  await expect(page.getByText("Reconhecimento excluído")).toBeVisible();
  await expect(aliasRows(page)).toHaveCount(0);
  await expect(page.getByText("Nenhum reconhecimento ainda")).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Padaria Central" })).toContainText("1 lançamento");

  await reviewTiny(
    page,
    "fatura-3.ofx",
    [{ date: "20261201", amount: "-10.00", fitid: "t3", memo: "Padaria da Praca" }],
    "Nubank cartão",
  );
  const third = rowOf(page, "Padaria da Praca");
  await expect(payeeName(third)).toHaveText("Padaria da Praca");
  await expect(third.getByText("Novo", { exact: true })).toBeVisible();
});

test("without remembering, only that line gets the payee", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Nubank cartão");
  await reviewTiny(
    page,
    "fatura-1.ofx",
    [{ date: "20261001", amount: "-12.00", fitid: "u1", memo: "Mercado Unico" }],
    "Nubank cartão",
  );
  await rowOf(page, "Mercado Unico")
    .getByRole("checkbox", { name: /Lembrar/ })
    .uncheck();
  await importButton(page).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank cartão" })).toBeVisible();
  await expect(page.getByRole("row").filter({ hasText: "Mercado Unico" })).toContainText("Mercado Unico");

  await goTo(page, "Favorecidos");
  await expect(page.getByRole("row").filter({ hasText: "Mercado Unico" })).toContainText("1 lançamento");
  await expect(page.getByText("Nenhum reconhecimento ainda")).toBeVisible();

  // The payee exists now, so the next review proposes it as already registered, with something to remember.
  await reviewTiny(
    page,
    "fatura-2.ofx",
    [{ date: "20261101", amount: "-12.00", fitid: "u2", memo: "Mercado Unico" }],
    "Nubank cartão",
  );
  const next = rowOf(page, "Mercado Unico");
  await expect(next.getByText("Já cadastrado", { exact: true })).toBeVisible();
  await expect(next.getByRole("checkbox", { name: /Lembrar/ })).not.toBeChecked();
});

test("a payee can be left empty or picked from the existing ones, and lines left out ignore it", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Nubank cartão");
  await reviewTiny(
    page,
    "fatura-1.ofx",
    [
      { date: "20261001", amount: "-5.00", fitid: "v1", memo: "Cafe Exemplo" },
      { date: "20261002", amount: "-6.00", fitid: "v2", memo: "Banca Exemplo" },
    ],
    "Nubank cartão",
  );
  const cafe = rowOf(page, "Cafe Exemplo");
  await cafe.getByRole("button", { name: /^Alterar o favorecido/ }).click();
  await cafe.getByRole("combobox", { name: "Favorecido" }).fill("");
  await cafe.getByRole("button", { name: "Pronto" }).click();
  await expect(payeeName(cafe)).toHaveText("Sem favorecido");
  await expect(cafe.getByRole("checkbox", { name: /Lembrar/ })).toHaveCount(0);
  // A line left out shows no payee at all.
  await rowOf(page, "Banca Exemplo")
    .getByRole("checkbox", { name: /^Incluir/ })
    .uncheck();
  await expect(rowOf(page, "Banca Exemplo").getByTestId("payee")).toHaveCount(0);
  await page.getByRole("button", { name: "Importar 1 lançamento" }).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank cartão" })).toBeVisible();

  await goTo(page, "Favorecidos");
  await expect(page.getByText("Nenhum favorecido ainda")).toBeVisible();
});
