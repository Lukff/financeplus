import { expect, test, type Page } from "@playwright/test";
import { ACCOUNT, dropFile, goTo, openLedger, openRegister, registerRow, review } from "./helpers";

// A Pix the user made between two of their own banks, on the mock bindings: the Nubank sample has
// "Transferência recebida pelo Pix - MARIA TESTE DA SILVA" of R$ 3.200,00 on 04/03, and the
// synthetic other-bank-account.ofx has the same movement leaving the other bank that day.

// The register windows its rows, so a taller window keeps the row in view.
test.use({ viewport: { width: 1280, height: 900 } });

const OTHER = "other-bank-account.ofx";
const TWO_BANKS = { accounts: [{ name: "Nubank" }, { name: "Banco Exemplo" }] };
const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const pixRow = (page: Page) => rows(page).filter({ hasText: "MARIA TESTE DA SILVA" }).filter({ hasText: "3.200,00" });

test("a Pix between the user's own banks becomes a transfer, and the other bank's file does not repeat it", async ({
  page,
}) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }, { name: "Banco Exemplo" }] });

  await review(page, ACCOUNT, "Nubank");
  const row = pixRow(page);
  await expect(row).toHaveCount(1);
  const proposed = (await row.getByTestId("payee-name").textContent()) ?? "";
  expect(proposed).toMatch(/maria/i);

  // Money came in, so the choice reads "Veio de"; the target account itself is not offered.
  await row.getByRole("button", { name: /como transferência entre suas contas/ }).click();
  const picker = row.getByLabel("Veio de");
  await expect(picker.locator("option", { hasText: "Nubank" })).toHaveCount(0);
  await picker.selectOption({ label: "Banco Exemplo" });
  await expect(row.getByTestId("counterpart-name")).toHaveText("Banco Exemplo");
  await expect(row.getByText("Transferência", { exact: true })).toBeVisible();
  // No payee, no tags, no "remember" while it is a transfer.
  await expect(row.getByTestId("payee")).toHaveCount(0);
  await expect(row.getByTestId("tags")).toHaveCount(0);
  await expect(row.getByRole("checkbox", { name: /Lembrar/ })).toHaveCount(0);
  await expect(page.getByTestId("sum-transfer")).toHaveText("1 lançamento será uma transferência entre suas contas.");

  // Undoing the choice brings the proposal back; choosing again makes it a transfer again.
  await row.getByRole("button", { name: /não é transferência/ }).click();
  await expect(row.getByTestId("payee-name")).toHaveText(proposed);
  await expect(page.getByTestId("sum-transfer")).toHaveCount(0);
  await row.getByRole("button", { name: /como transferência entre suas contas/ }).click();
  await row.getByLabel("Veio de").selectOption({ label: "Banco Exemplo" });
  await expect(row.getByTestId("counterpart-name")).toHaveText("Banco Exemplo");

  await page.getByRole("button", { name: "Importar 22 lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();
  const inNubank = registerRow(page, "MARIA TESTE DA SILVA").filter({ hasText: "3.200,00" });
  await expect(inNubank).toContainText("Banco Exemplo");

  // The other account's register has the same movement, leaving it.
  await openRegister(page, "Banco Exemplo");
  const inOther = registerRow(page, "MARIA TESTE DA SILVA");
  await expect(inOther).toHaveCount(1);
  await expect(inOther).toContainText("Nubank");
  await expect(inOther).toContainText("−3.200,00");

  // The other bank's file: its side of the Pix is a possible duplicate, left out by default.
  await review(page, OTHER, "Banco Exemplo");
  const sameMove = rows(page).filter({ hasText: "PIX ENVIADO" });
  await expect(sameMove).toHaveAttribute("data-status", "possible_duplicate");
  await expect(sameMove.getByRole("checkbox")).not.toBeChecked();
  await expect(page.getByTestId("sum-create")).toHaveText("2");
  await page.getByRole("button", { name: "Importar 2 lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Extrato de Banco Exemplo" })).toBeVisible();

  await openRegister(page, "Banco Exemplo");
  await expect(registerRow(page, /3\.200,00/)).toHaveCount(1);
});

test("a payment out reads Foi para, and the choice can be cancelled before picking", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }, { name: "Banco Exemplo" }] });
  await review(page, ACCOUNT, "Nubank");

  const out = rows(page).filter({ hasText: "LOJA EXEMPLO DE RELOGIOS" });
  await out.getByRole("button", { name: /como transferência entre suas contas/ }).click();
  await expect(out.getByLabel("Foi para")).toBeVisible();
  await expect(out.getByTestId("payee")).toHaveCount(0);
  await out.getByRole("button", { name: "Cancelar" }).click();
  await expect(out.getByTestId("payee")).toBeVisible();
  await expect(page.getByTestId("sum-transfer")).toHaveCount(0);
});

async function commit(page: Page, account: string) {
  await page.getByRole("button", { name: /^Importar \d+ lançamentos$/ }).click();
  await expect(page.getByRole("heading", { name: `Extrato de ${account}` })).toBeVisible();
}

async function undoImport(page: Page, file: string) {
  await goTo(page, "Importar");
  await page.getByRole("tab", { name: "Histórico" }).click();
  await page.getByRole("link", { name: `Abrir a importação de ${file}` }).click();
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  const dialog = page.getByRole("dialog", { name: /^Desfazer a importação de / });
  await expect(dialog.getByTestId("undo-unlink")).toHaveText("1 transferência vinculada volta a ser como era antes.");
  await dialog.getByRole("button", { name: "Desfazer importação" }).click();
  await expect(dialog).toBeHidden();
}

for (const [first, firstAccount, second, secondAccount, sentence] of [
  [ACCOUNT, "Nubank", OTHER, "Banco Exemplo", "Transferência recebida pelo Pix"],
  [OTHER, "Banco Exemplo", ACCOUNT, "Nubank", "PIX ENVIADO"],
]) {
  test(`the second bank's file pairs the Pix with ${firstAccount}'s, links it and the undo brings the entry back`, async ({
    page,
  }) => {
    await openLedger(page, TWO_BANKS);
    await review(page, first, firstAccount);
    await commit(page, firstAccount);
    const earlier = registerRow(page, "MARIA TESTE DA SILVA").filter({ hasText: "3.200,00" });
    await expect(earlier).toContainText(/Maria Teste da Silva/);
    await expect(earlier).not.toContainText(secondAccount);

    await review(page, second, secondAccount);
    const pair = page.locator('[data-status="transfer_pair"]');
    await expect(pair).toHaveCount(1);
    // Created unless the user links it; the other side is shown next to the button.
    await expect(pair.getByRole("checkbox", { name: /^Incluir/ })).toBeChecked();
    await expect(pair).toContainText("Transferência provável");
    const side = pair.getByTestId("transfer-side");
    await expect(side).toContainText(`Outro lado em ${firstAccount}:`);
    await expect(side).toContainText("04/03/2026");
    await expect(side).toContainText(sentence);
    await side.getByRole("button", { name: "Vincular como transferência" }).click();
    await expect(pair).toContainText("Vira transferência");
    await expect(side).toContainText("sem favorecido e sem tags");
    await expect(pair.getByTestId("payee")).toHaveCount(0);
    await commit(page, secondAccount);

    // One movement, now a transfer between the two accounts and without its payee.
    await openRegister(page, firstAccount);
    const linked = registerRow(page, /3\.200,00/);
    await expect(linked).toHaveCount(1);
    await expect(linked).toContainText(secondAccount);

    await undoImport(page, second);
    await openRegister(page, firstAccount);
    await expect(linked).toHaveCount(1);
    await expect(linked).not.toContainText(secondAccount);
  });
}

// A line that does not read as a money movement is not suggested, but choosing the account that has
// the other side offers the link.
const UNWORDED = `OFXHEADER:100
DATA:OFXSGML
VERSION:102
ENCODING:UTF-8
CHARSET:NONE

<OFX><BANKMSGSRSV1><STMTTRNRS><TRNUID>1</TRNUID><STMTRS><CURDEF>BRL</CURDEF>
<BANKACCTFROM><BANKID>0999</BANKID><ACCTID>0012345-6</ACCTID><ACCTTYPE>CHECKING</ACCTTYPE></BANKACCTFROM>
<BANKTRANLIST><DTSTART>20260301</DTSTART><DTEND>20260331</DTEND>
<STMTTRN><TRNTYPE>DEBIT</TRNTYPE><DTPOSTED>20260305</DTPOSTED><TRNAMT>-3200.00</TRNAMT><FITID>U1</FITID><MEMO>DEB TITULARIDADE 0012345</MEMO></STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>
`;

test("choosing the account that has the other side offers to link it instead of creating another", async ({ page }) => {
  await openLedger(page, TWO_BANKS);
  await review(page, ACCOUNT, "Nubank");
  await commit(page, "Nubank");

  await goTo(page, "Importar");
  await dropFile(page, "unworded.ofx", UNWORDED);
  await page.getByLabel("Em qual conta entra?").selectOption({ label: "Banco Exemplo" });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  const row = rows(page).filter({ hasText: "DEB TITULARIDADE" });
  await expect(row).toHaveAttribute("data-status", "new");
  const side = row.getByTestId("transfer-side");
  await expect(side).toHaveCount(0);

  await row.getByRole("button", { name: /como transferência entre suas contas/ }).click();
  await row.getByLabel("Foi para").selectOption({ label: "Nubank" });
  await expect(side).toContainText("Nubank já tem o outro lado:");
  await expect(side).toContainText("04/03/2026");
  await expect(side).toContainText("a importação cria outro lançamento em Nubank");
  await expect(page.getByTestId("sum-transfer")).toBeVisible();

  await side.getByRole("button", { name: "Vincular como transferência" }).click();
  await expect(row).toContainText("Vira transferência");
  await expect(page.getByTestId("sum-linked")).toContainText("1 linha vira transferência");
  await expect(page.getByTestId("sum-transfer")).toHaveCount(0);
  // Unlinking goes back to the chosen account, still offering the link.
  await side.getByRole("button", { name: "Não vincular" }).click();
  await expect(row.getByTestId("counterpart-name")).toHaveText("Nubank");
  await side.getByRole("button", { name: "Vincular como transferência" }).click();
  // Marking all the new lines keeps it linked.
  await page.getByRole("button", { name: "Marcar todas as novas", exact: true }).click();
  await expect(row).toContainText("Vira transferência");
  // The only line is a link: nothing was created, and the batch view still shows it.
  await page.getByRole("button", { name: "Importar 1 lançamento" }).click();
  await expect(page.getByText("Nenhum lançamento novo")).toBeVisible();
  await expect(page.getByTestId("import-filter")).toBeVisible();
  await expect(registerRow(page, /3\.200,00/)).toHaveCount(1);

  await openRegister(page, "Nubank");
  const linked = registerRow(page, /3\.200,00/);
  await expect(linked).toHaveCount(1);
  await expect(linked).toContainText("Banco Exemplo");
});
