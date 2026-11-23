import { expect, test, type Page } from "@playwright/test";
import { dropFile, goTo, openLedger } from "./helpers";

// An imported line that seems to be a forecast of a scheduled transaction is proposed, never merged
// without the user's choice (the mock bindings port the matching of internal/importers).

const TODAY = "2026-04-01";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

const ofx = (
  lines: { date: string; amount: string; memo: string; id: string }[],
  start = "20260401",
  end = "20260410",
) => `OFXHEADER:100
DATA:OFXSGML
VERSION:102
SECURITY:NONE
ENCODING:USASCII
CHARSET:1252
COMPRESSION:NONE
OLDFILEUID:NONE
NEWFILEUID:NONE
<OFX>
<BANKMSGSRSV1>
<STMTTRNRS>
<STMTRS>
<CURDEF>BRL</CURDEF>
<BANKACCTFROM>
<BANKID>0260</BANKID>
<ACCTID>11111111-1</ACCTID>
<ACCTTYPE>CHECKING</ACCTTYPE>
</BANKACCTFROM>
<BANKTRANLIST>
<DTSTART>${start}000000[-3:BRT]</DTSTART>
<DTEND>${end}000000[-3:BRT]</DTEND>
${lines
  .map(
    (l) => `<STMTTRN>
<TRNTYPE>DEBIT</TRNTYPE>
<DTPOSTED>${l.date}000000[-3:BRT]</DTPOSTED>
<TRNAMT>${l.amount}</TRNAMT>
<FITID>${l.id}</FITID>
<MEMO>${l.memo}</MEMO>
</STMTTRN>`,
  )
  .join("\n")}
</BANKTRANLIST>
</STMTRS>
</STMTTRNRS>
</BANKMSGSRSV1>
</OFX>`;

async function newRent(page: Page) {
  await goTo(page, "Agendados");
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await dialog.getByLabel("Nome", { exact: true }).fill("Aluguel");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Valor", { exact: true }).fill("150000");
  await dialog.getByLabel("Dia do mês").fill("5");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function reviewFile(page: Page, content: string) {
  await goTo(page, "Importar");
  await dropFile(page, "conta.ofx", content);
  await expect(page.getByTestId("file-name")).toHaveText("conta.ofx");
  await page.getByLabel("Em qual conta entra?").selectOption({ label: "Nubank" });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
}

async function setup(page: Page) {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 1000000 }] });
  await newRent(page);
}

const rent = ofx([{ date: "20260407", amount: "-1500.00", memo: "TED IMOBILIARIA EXEMPLO", id: "r1" }]);

test("a line that seems to be a forecast is offered, and nothing merges unless the user chooses", async ({ page }) => {
  await setup(page);
  await reviewFile(page, rent);
  const offer = page.getByTestId("forecast-offer");
  await expect(offer).toContainText("Parece ser:");
  await expect(offer).toContainText("Usar a previsão: Aluguel · 05/04/2026 · R$ 1.500,00");
  await expect(offer).toContainText("confiança baixa");
  // A low-confidence match starts as "create new".
  await expect(offer.getByLabel("Criar nova")).toBeChecked();
  await expect(page.getByTestId("sum-forecast")).toHaveCount(0);

  await page.getByRole("button", { name: /^Importar 1 lançamento$/ }).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();

  // The forecast is still there next to the new transaction.
  await goTo(page, "Agendados");
  await expect(page.getByTestId("due-row").filter({ hasText: "Aluguel" }).first()).toContainText("05/04/2026");
});

test("choosing the forecast replaces it instead of creating a duplicate, and the undo brings it back", async ({
  page,
}) => {
  await setup(page);
  await reviewFile(page, rent);
  await page
    .getByTestId("forecast-offer")
    .getByLabel(/Usar a previsão:/)
    .check();
  await expect(page.getByTestId("sum-forecast")).toContainText("1 linha vai substituir uma previsão");
  await page.getByRole("button", { name: /^Importar 1 lançamento$/ }).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();

  // The line is the real transaction (its text, its date, its amount) and the 5 April forecast is gone.
  await expect(page.getByRole("row").filter({ hasText: "TED IMOBILIARIA EXEMPLO" })).toContainText("1.500,00");
  await goTo(page, "Agendados");
  await expect(page.getByTestId("due-row").filter({ hasText: "05/04/2026" })).toHaveCount(0);
  await expect(page.getByText("Nada previsto para os próximos 30 dias.")).toBeVisible();

  // Undoing the import turns it back into the forecast it was.
  await goTo(page, "Importar");
  await page.getByRole("tab", { name: "Histórico" }).click();
  await page.getByRole("link", { name: "Abrir a importação de conta.ofx" }).click();
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  const dialog = page.getByRole("dialog", { name: /^Desfazer a importação de / });
  await expect(dialog.getByTestId("undo-demote")).toContainText("1 lançamento volta a ser a previsão que era");
  await dialog.getByRole("button", { name: "Desfazer importação" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await goTo(page, "Agendados");
  await expect(page.getByTestId("due-row").filter({ hasText: "05/04/2026" })).toHaveCount(1);
});

test("forecasts the statement leaves behind are listed as overdue and kept", async ({ page }) => {
  await setup(page);
  const later = ofx([{ date: "20260620", amount: "-7.77", memo: "OUTRA COISA", id: "o1" }], "20260601", "20260620");
  await reviewFile(page, later);
  const box = page.getByTestId("overdue-forecasts");
  await expect(box).toContainText("Previsões atrasadas");
  await expect(box.getByTestId("overdue-forecast").first()).toContainText("Aluguel · 05/04/2026");
  await expect(box.getByTestId("overdue-forecast").first()).toContainText("Atrasado");
  await page.getByRole("button", { name: /^Importar 1 lançamento$/ }).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();
  // Nothing was deleted.
  await goTo(page, "Agendados");
  await expect(page.getByTestId("due-row").filter({ hasText: "05/04/2026" })).toHaveCount(1);
});
