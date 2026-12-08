import { expect, test, type Locator, type Page } from "@playwright/test";
import { ACCOUNT, dropFile, goTo, openLedger, openRegister, registerRow, review } from "./helpers";

// The rules and the history proposing the other account of a transfer, on the mock bindings. The
// Nubank sample has three Pix sent to the same person from the same description.

// The register windows its rows, so a taller window keeps the row in view.
test.use({ viewport: { width: 1280, height: 900 } });

const TWO_ACCOUNTS = { accounts: [{ name: "Nubank" }, { name: "Reserva" }] };
const PIX = "JOAO EXEMPLO PEREIRA";
const MEMO = `Transferência enviada pelo Pix - ${PIX} - •••.222.222-•• - NU PAGAMENTOS - IP (0260) Agência: 1 Conta: 1111111-1`;

const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const pixRows = (page: Page) => rows(page).filter({ hasText: PIX });
const openPicker = (row: Locator) => row.getByRole("button", { name: /como transferência entre suas contas/ }).click();

async function chooseAccount(row: Locator, account = "Reserva") {
  await openPicker(row);
  await row.getByLabel("Foi para").selectOption({ label: account });
  await expect(row.getByTestId("counterpart-name")).toHaveText(account);
}

async function pickTag(page: Page, row: Locator, name: string) {
  await row.getByRole("button", { name: /^Mudar as tags de/ }).click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill(name);
  await page.getByRole("option", { name: `Criar “${name}”` }).click();
  const done = row.getByRole("button", { name: "Pronto" });
  if (await done.isVisible()) await done.click();
}

async function commit(page: Page, account: string) {
  await page.getByRole("button", { name: /^Importar \d+ lançamentos?$/ }).click();
  await expect(page.getByRole("heading", { name: `Extrato de ${account}` })).toBeVisible();
}

/** A statement of the following month with one Pix of the same description, into Nubank. */
async function reviewNextMonth(page: Page) {
  const ofx = `OFXHEADER:100
DATA:OFXSGML
VERSION:102
ENCODING:UTF-8
CHARSET:NONE

<OFX><BANKMSGSRSV1><STMTTRNRS><TRNUID>1</TRNUID><STMTRS><CURDEF>BRL</CURDEF>
<BANKACCTFROM><BANKID>0260</BANKID><ACCTID>0000001-1</ACCTID><ACCTTYPE>CHECKING</ACCTTYPE></BANKACCTFROM>
<BANKTRANLIST><DTSTART>20260401</DTSTART><DTEND>20260430</DTEND>
<STMTTRN><TRNTYPE>DEBIT</TRNTYPE><DTPOSTED>20260412</DTPOSTED><TRNAMT>-77.00</TRNAMT><FITID>N1</FITID><MEMO>${MEMO}</MEMO></STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>
`;
  await goTo(page, "Importar");
  await dropFile(page, "next-month.ofx", ofx);
  await page.getByLabel("Em qual conta entra?").selectOption({ label: "Nubank" });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
}

test("a rule made from a chosen account fills the other undecided lines and the next imports", async ({ page }) => {
  await openLedger(page, TWO_ACCOUNTS);
  await review(page, ACCOUNT, "Nubank");
  const pix = pixRows(page);
  await expect(pix).toHaveCount(3);
  const payee = (await pix.nth(1).getByTestId("payee-name").textContent()) ?? "";

  // The user decides the third line as an expense before making the rule.
  await pickTag(page, pix.nth(2), "Presentes");
  await pix.nth(2).getByTestId("rule-offer").getByRole("button", { name: "Agora não" }).click();

  await chooseAccount(pix.nth(0));
  const offer = pix.nth(0).getByTestId("rule-offer");
  await expect(offer).toContainText("como transferência para Reserva?");
  await offer.getByRole("button", { name: "Criar regra" }).click();

  const dialog = page.getByRole("dialog", { name: "Nova regra" });
  await expect(dialog.getByRole("button", { name: "É transferência" })).toHaveAttribute("aria-pressed", "true");
  await expect(dialog.getByLabel("Texto", { exact: true })).toHaveValue(new RegExp(PIX, "i"));
  await expect(dialog.getByLabel("Sentido").locator("option:checked")).toHaveText("Saindo (Gastei)");
  await expect(dialog.getByLabel("Conta", { exact: true }).locator("option:checked")).toContainText("Nubank");
  await expect(dialog.getByLabel("Foi para").locator("option:checked")).toHaveText("Reserva");
  await expect(dialog.getByRole("button", { name: "Tags", exact: true })).toHaveCount(0);
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(dialog).toBeHidden();

  await expect(page.getByText("Regra aplicada em 1 outra linha desta importação")).toBeVisible();
  await expect(pix.nth(1).getByTestId("counterpart-name")).toHaveText("Reserva");
  await expect(pix.nth(1).getByTestId("counterpart-origin")).toContainText("Regra:");
  await expect(pix.nth(0).getByTestId("counterpart-origin")).toHaveCount(0);
  await expect(pix.nth(2).getByTestId("counterpart")).toHaveCount(0);
  await expect(pix.nth(2).getByTestId("tags")).toContainText("Presentes");

  // "Não é transferência" brings the line's payee and tags back.
  await pix
    .nth(1)
    .getByRole("button", { name: /não é transferência/ })
    .click();
  await expect(pix.nth(1).getByTestId("payee-name")).toHaveText(payee);
  await expect(pix.nth(1).getByTestId("tags-none")).toBeVisible();
  await expect(page.getByTestId("sum-transfer")).toHaveText("1 lançamento será uma transferência entre suas contas.");
  await commit(page, "Nubank");

  // The next statement comes filled in; choosing by hand is not needed, and no rule is offered.
  await reviewNextMonth(page);
  const next = pixRows(page);
  await expect(next.getByTestId("counterpart-name")).toHaveText("Reserva");
  await expect(next.getByTestId("counterpart-origin")).toContainText("Regra:");
  await expect(next.getByTestId("rule-offer")).toHaveCount(0);
  await commit(page, "Nubank");

  await openRegister(page, "Reserva");
  await expect(registerRow(page, /77,00/)).toContainText("Nubank");
});

test("without a rule, the account of the last import is offered and accepted with one click", async ({ page }) => {
  await openLedger(page, TWO_ACCOUNTS);
  await review(page, ACCOUNT, "Nubank");
  // The newest of the three (the first shown) is the one the history remembers.
  const newest = pixRows(page).nth(0);
  await chooseAccount(newest);
  await newest.getByTestId("rule-offer").getByRole("button", { name: "Agora não" }).click();
  await commit(page, "Nubank");

  await reviewNextMonth(page);
  const row = pixRows(page);
  await expect(row.getByTestId("counterpart")).toHaveCount(0);
  const offer = row.getByTestId("transfer-offer");
  await expect(offer).toContainText("Foi para: Reserva");
  await expect(offer).toContainText("Da última vez, foi uma transferência com esta conta");
  await offer.getByRole("button", { name: /^Usar a conta sugerida Reserva/ }).click();
  await expect(row.getByTestId("counterpart-name")).toHaveText("Reserva");
  await expect(row.getByTestId("counterpart-origin")).toHaveCount(0);
  await expect(row.getByTestId("rule-offer")).toBeVisible();
  await expect(page.getByTestId("sum-transfer")).toBeVisible();

  // Removing it brings the offer back.
  await row.getByRole("button", { name: /não é transferência/ }).click();
  await expect(offer).toBeVisible();
});

test("at the smallest window the transfer buttons and the direction field are not cut off", async ({ page }) => {
  // 960 wide less the 15px the table's scrollbar takes in the app, which headless Chromium hides.
  await page.setViewportSize({ width: 945, height: 600 });
  await openLedger(page, TWO_ACCOUNTS);
  await review(page, ACCOUNT, "Nubank");
  const buttons = page.getByRole("button", { name: /como transferência entre suas contas/ });
  await expect(buttons.first()).toBeVisible();
  const past = await buttons.evaluateAll((all) =>
    all.map((b) => b.getBoundingClientRect().right - b.closest("[role=cell]")!.getBoundingClientRect().right),
  );
  // With room to spare: another system's font draws the same label a fraction wider.
  expect(Math.max(...past)).toBeLessThanOrEqual(-4);

  await chooseAccount(pixRows(page).nth(0));
  await pixRows(page).nth(0).getByTestId("rule-offer").getByRole("button", { name: "Criar regra" }).click();
  const direction = page.getByRole("dialog", { name: "Nova regra" }).getByLabel("Sentido");
  // A select as wide as its content needs is wide enough for its longest option.
  const missing = await direction.evaluate((select: HTMLSelectElement) => {
    const width = select.getBoundingClientRect().width;
    select.style.cssText = "flex: none; width: max-content";
    return select.getBoundingClientRect().width - width;
  });
  expect(missing).toBeLessThanOrEqual(0.5);
});

test("saving without the other account brings its field into view and choosing one clears the error", async ({
  page,
}) => {
  await page.setViewportSize({ width: 945, height: 600 });
  await openLedger(page, TWO_ACCOUNTS);
  await goTo(page, "Regras");
  await page.getByRole("button", { name: "Nova regra" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Nova regra" });
  await dialog.getByLabel("Nome").fill("Para a reserva");
  await dialog.getByLabel("Texto", { exact: true }).fill(PIX);
  await dialog.getByRole("button", { name: "É transferência" }).click();
  const field = dialog.getByLabel("Outra conta");
  await dialog.getByLabel("Nome").scrollIntoViewIfNeeded();
  await expect(field).not.toBeInViewport();

  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(field).toBeFocused();
  await expect(field).toBeInViewport();
  await expect(dialog.getByText(/Escolha a outra conta/)).toBeInViewport();

  await field.selectOption({ label: "Reserva" });
  await expect(dialog.getByText(/Escolha a outra conta/)).toHaveCount(0);
});

test("the rules screen sets a transfer instead of tags, and applying to the untagged ignores it", async ({ page }) => {
  await openLedger(page, TWO_ACCOUNTS);
  await review(page, ACCOUNT, "Nubank");
  await commit(page, "Nubank");

  await goTo(page, "Regras");
  await page.getByRole("button", { name: "Nova regra" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Nova regra" });
  await dialog.getByLabel("Nome").fill("Para a reserva");
  await dialog.getByLabel("Texto", { exact: true }).fill(PIX);
  await expect(dialog.getByTestId("rule-preview-count")).toContainText("3");
  await dialog.getByRole("button", { name: "É transferência" }).click();
  await expect(dialog.getByLabel("Continuar testando as próximas regras")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(dialog.getByLabel("Outra conta")).toHaveAccessibleDescription(/Escolha a outra conta/);
  await dialog.getByLabel("Outra conta").selectOption({ label: "Reserva" });
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(dialog).toBeHidden();

  const list = page.getByTestId("rules");
  await expect(list).toContainText("transferência com Reserva");
  await page.getByRole("button", { name: "Editar a regra “Para a reserva”" }).click();
  const edit = page.getByRole("dialog", { name: "Editar regra" });
  await expect(edit.getByRole("button", { name: "É transferência" })).toHaveAttribute("aria-pressed", "true");
  await expect(edit.getByLabel("Outra conta").locator("option:checked")).toHaveText("Reserva");
  await edit.getByRole("button", { name: "Cancelar" }).click();

  await page.getByRole("button", { name: "Aplicar aos sem tags" }).click();
  await expect(page.getByRole("dialog")).toContainText("Nenhum lançamento sem tags combina com as regras ativas.");
});
