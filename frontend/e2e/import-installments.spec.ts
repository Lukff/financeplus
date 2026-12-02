import { expect, test, type Page } from "@playwright/test";
import { dropFile, goTo, openLedger, openQuickEntry } from "./helpers";

// A card line with an installment marker can start the plan; a "Desconto Antecipação" credit joins the
// plan it belongs to (the mock bindings port the offers of internal/importers).

const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

const cardOfx = (lines: { date: string; amount: string; memo: string; id: string }[]) => `OFXHEADER:100
DATA:OFXSGML
VERSION:102
SECURITY:NONE
ENCODING:USASCII
CHARSET:1252
COMPRESSION:NONE
OLDFILEUID:NONE
NEWFILEUID:NONE
<OFX>
<CREDITCARDMSGSRSV1>
<CCSTMTTRNRS>
<CCSTMTRS>
<CURDEF>BRL</CURDEF>
<CCACCTFROM>
<ACCTID>card-1</ACCTID>
</CCACCTFROM>
<BANKTRANLIST>
<DTSTART>20260401000000[-3:BRT]</DTSTART>
<DTEND>20260405000000[-3:BRT]</DTEND>
${lines
  .map(
    (l) => `<STMTTRN>
<TRNTYPE>${Number(l.amount) < 0 ? "DEBIT" : "CREDIT"}</TRNTYPE>
<DTPOSTED>${l.date}000000[-3:BRT]</DTPOSTED>
<TRNAMT>${l.amount}</TRNAMT>
<FITID>${l.id}</FITID>
<MEMO>${l.memo}</MEMO>
</STMTTRN>`,
  )
  .join("\n")}
</BANKTRANLIST>
</CCSTMTRS>
</CCSTMTTRNRS>
</CREDITCARDMSGSRSV1>
</OFX>`;

async function createCard(page: Page, name: string, days = true) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  await page.getByRole("button", { name: "Cartão de crédito" }).click();
  await page.getByLabel("Nome", { exact: true }).fill(name);
  if (days) {
    await page.getByLabel("Fecha dia").selectOption("10");
    await page.getByLabel("Vence dia").selectOption("17");
  }
  await page.getByRole("button", { name: "Criar conta" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function reviewFile(page: Page, content: string, account: string) {
  await goTo(page, "Importar");
  await dropFile(page, "fatura.ofx", content);
  await expect(page.getByTestId("file-name")).toHaveText("fatura.ofx");
  await page.getByLabel("Em qual conta entra?").selectOption({ label: account });
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
}

async function openRegister(page: Page, name: string) {
  await goTo(page, "Contas");
  await page.getByRole("link", { name: `Abrir o extrato de ${name}`, exact: true }).click();
  await expect(page.getByRole("heading", { name: `Extrato de ${name}` })).toBeVisible();
}

test("an installment line offers the plan from its marker, and the undo takes it away", async ({ page }) => {
  await openLedger(page, {
    accounts: [
      { name: "Nubank", opening: 500000 },
      { name: "Visa", kind: "credit_card", closingDay: 10, dueDay: 17 },
    ],
  });
  await reviewFile(
    page,
    cardOfx([
      { date: "20260405", amount: "-139.00", memo: "Casa Exemplo - Parcela 3/12", id: "a" },
      { date: "20260405", amount: "-22.00", memo: "Padaria Exemplo", id: "b" },
    ]),
    "Visa",
  );
  // Only the line with a marker offers it, and nothing is created unless it is ticked.
  await expect(page.getByTestId("plan-offer")).toHaveCount(1);
  await expect(page.getByTestId("plan-offer")).toContainText("Criar o parcelamento (3 de 12)");
  await expect(page.getByTestId("sum-plans")).toHaveCount(0);
  await page.getByTestId("plan-offer").getByRole("checkbox").check();
  await expect(page.getByTestId("sum-plans")).toContainText("1 linha vai criar um parcelamento");
  await page.getByRole("button", { name: /^Importar 2 lançamentos$/ }).click();
  await expect(page.getByRole("heading", { name: "Extrato de Visa" })).toBeVisible();

  // The line is installment 3; the 9 that remain are forecast in the following statements.
  await openRegister(page, "Visa");
  await expect(page.getByTestId("plan-badge").first()).toBeVisible();
  // Only the next month shows at first; the rest are one click away.
  await page.getByTestId("upcoming").getByRole("button", { name: "Tudo" }).click();
  await expect(page.getByTestId("upcoming").getByTestId("upcoming-row")).toHaveCount(9);

  await goTo(page, "Importar");
  await page.getByRole("tab", { name: "Histórico" }).click();
  await page.getByRole("link", { name: "Abrir a importação de fatura.ofx" }).click();
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  const dialog = page.getByRole("dialog", { name: /^Desfazer a importação de / });
  await expect(dialog.getByTestId("undo-plans")).toContainText("1 parcelamento criado pela importação é removido");
  await expect(dialog.getByTestId("undo-changes")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Desfazer importação" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await openRegister(page, "Visa");
  await expect(page.getByTestId("upcoming-row")).toHaveCount(0);
});

test("a card without closing and due day refuses the plan and imports nothing", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Visa", false);
  await reviewFile(
    page,
    cardOfx([{ date: "20260405", amount: "-139.00", memo: "Casa Exemplo - Parcela 3/12", id: "a" }]),
    "Visa",
  );
  await page.getByTestId("plan-offer").getByRole("checkbox").check();
  await page.getByRole("button", { name: /^Importar 1 lançamento$/ }).click();
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Revisar antes de importar" })).toBeVisible();
});

async function buy(page: Page, description: string, digits: string, count: string) {
  await goTo(page, "Início");
  await openQuickEntry(page, "Gastei");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByLabel("Saiu de").selectOption({ label: "Visa" });
  await page.getByRole("button", { name: "Outra data" }).click();
  await page.getByLabel("Escolha a data").fill("2026-04-02");
  await page.getByLabel("Parcelar esta compra").check();
  await page.getByLabel("Em quantas parcelas").selectOption(count);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function anticipate(page: Page, plan: string) {
  await openRegister(page, "Visa");
  await page.getByTestId("plan-badge").filter({ hasText: "1 de" }).first().click();
  await page
    .getByRole("dialog", { name: new RegExp(`^Compra parcelada: ${plan}`) })
    .getByRole("button", { name: "Antecipar parcelas" })
    .click();
  const ant = page.getByRole("dialog", { name: "Antecipar parcelas" });
  await ant.getByLabel(/2\/4 ·/).check();
  await ant.getByLabel("Dia da antecipação").fill("2026-04-05");
  await ant.getByRole("button", { name: "Antecipar" }).click();
  await expect(page.getByText("Parcelas antecipadas.").first()).toBeVisible();
  await page.keyboard.press("Escape");
}

test("a Desconto Antecipação credit joins the plan it belongs to, and the undo is clean", async ({ page }) => {
  await openLedger(page, {
    accounts: [
      { name: "Nubank", opening: 500000 },
      { name: "Visa", kind: "credit_card", closingDay: 10, dueDay: 17 },
    ],
  });
  await buy(page, "Casa Exemplo", "10000", "4x");
  await anticipate(page, "Casa Exemplo");

  await reviewFile(
    page,
    cardOfx([
      { date: "20260405", amount: "3.00", memo: "Desconto Antecipação Casa Exemplo", id: "d" },
      { date: "20260405", amount: "5.00", memo: "Desconto Antecipação Livraria Sem Plano", id: "e" },
    ]),
    "Visa",
  );
  // Only the credit with a matching plan offers it, with that plan chosen; the other stays an ordinary credit.
  await expect(page.getByTestId("discount-offer")).toHaveCount(1);
  await expect(page.getByTestId("discount-offer")).toContainText("Desconto do parcelamento Casa Exemplo (4 parcelas)");
  await expect(page.getByTestId("discount-offer").getByLabel(/Desconto do parcelamento Casa Exemplo/)).toBeChecked();
  await expect(page.getByTestId("sum-discounts")).toContainText("1 crédito vai ser o desconto de um parcelamento");
  await page.getByRole("button", { name: /^Importar 2 lançamentos$/ }).click();
  await expect(page.getByRole("heading", { name: "Extrato de Visa" })).toBeVisible();

  // The plan now shows the discount it got from the statement.
  await openRegister(page, "Visa");
  await page.getByTestId("plan-badge").filter({ hasText: "1 de" }).first().click();
  const plan = page.getByRole("dialog", { name: /^Compra parcelada: Casa Exemplo/ });
  await expect(plan.getByTestId("plan-discount")).toContainText("R$ 3,00");
  await page.keyboard.press("Escape");

  // The undo deletes the discount without asking about edits.
  await goTo(page, "Importar");
  await page.getByRole("tab", { name: "Histórico" }).click();
  await page.getByRole("link", { name: "Abrir a importação de fatura.ofx" }).click();
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  const dialog = page.getByRole("dialog", { name: /^Desfazer a importação de / });
  await expect(dialog.getByTestId("undo-changes")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Desfazer importação" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await openRegister(page, "Visa");
  await page.getByTestId("plan-badge").filter({ hasText: "1 de" }).first().click();
  await expect(
    page.getByRole("dialog", { name: /^Compra parcelada: Casa Exemplo/ }).getByTestId("plan-discount"),
  ).toHaveCount(0);
});

test("two plans of one merchant are left to the user, who is never guessed for", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Visa");
  await buy(page, "Mercado Exemplo Sul", "10000", "4x");
  await buy(page, "Mercado Exemplo Sul", "9000", "3x");
  await openRegister(page, "Visa");
  for (const count of [3, 4]) {
    // By plan and by keyboard: the list is still reloading after an anticipation, and a click aimed
    // at a row that moves lands on its neighbour.
    await page
      .getByTestId("plan-badge")
      .filter({ hasText: `1 de ${count}` })
      .press("Enter");
    const dlg = page.getByRole("dialog", { name: /^Compra parcelada: Mercado Exemplo Sul/ });
    await dlg.getByRole("button", { name: "Antecipar parcelas" }).click();
    const ant = page.getByRole("dialog", { name: "Antecipar parcelas" });
    await ant.getByLabel(/2\/\d ·/).check();
    await ant.getByLabel("Dia da antecipação").fill("2026-04-05");
    await ant.getByRole("button", { name: "Antecipar" }).click();
    await expect(page.getByText("Parcelas antecipadas.").first()).toBeVisible();
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
  }

  await reviewFile(
    page,
    cardOfx([{ date: "20260405", amount: "2.35", memo: "Desconto Antecipação Mercado Exemplo Sul", id: "d" }]),
    "Visa",
  );
  const offer = page.getByTestId("discount-offer");
  await expect(offer.getByRole("radio")).toHaveCount(3); // two plans + an ordinary credit
  await expect(offer.getByLabel("Crédito comum")).toBeChecked();
  await expect(page.getByTestId("sum-discounts")).toHaveCount(0);
  await offer.getByLabel(/\(3 parcelas\)/).check();
  await expect(page.getByTestId("sum-discounts")).toBeVisible();
});

test("opening another plan never shows the one opened before", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Visa");
  await buy(page, "Mercado Exemplo Sul", "10000", "4x");
  await buy(page, "Mercado Exemplo Sul", "9000", "3x");
  await openRegister(page, "Visa");
  const badge = (count: number) => page.getByTestId("plan-badge").filter({ hasText: `1 de ${count}` });
  const summary = page.getByRole("dialog", { name: /^Compra parcelada/ }).getByTestId("plan-summary");
  await badge(3).press("Enter");
  await expect(summary).toContainText("3 parcelas");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toBeHidden();

  // The mock answers at once, so the old plan would only flash: keep every text the page ever held.
  await page.evaluate(() => {
    const seen: string[] = ((window as unknown as { seen: string[] }).seen = []);
    new MutationObserver((records) => {
      for (const r of records) seen.push(r.oldValue ?? "", r.target.textContent ?? "");
    }).observe(document.body, { subtree: true, childList: true, characterData: true, characterDataOldValue: true });
  });
  await badge(4).press("Enter");
  await expect(summary).toContainText("4 parcelas");
  const seen = await page.evaluate(() => (window as unknown as { seen: string[] }).seen.join("\n"));
  expect(seen).toContain("4 parcelas");
  expect(seen).not.toContain("3 parcelas");
});
