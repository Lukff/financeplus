import { expect, test, type Page } from "@playwright/test";
import { ACCOUNT, CARD, createCard, createChecking, goTo, openLedger, openRegister, reconcileAll, registerRow, review } from "./helpers";

// The Histórico tab of the Importar screen and the undo dialog, on the mock bindings.

async function importFile(page: Page, file: string, account: string, link = false) {
  await review(page, file, account);
  if (link) await page.locator('[data-status="transfer_pair"]').getByRole("button", { name: "Vincular como transferência" }).click();
  await page.getByRole("button", { name: /^Importar \d+ lançamentos$/ }).click();
  await expect(page.getByRole("heading", { name: `Extrato de ${account}` })).toBeVisible();
}

async function openHistory(page: Page) {
  await goTo(page, "Importar");
  await page.getByRole("tab", { name: "Histórico" }).click();
}

async function openBatch(page: Page, file: string) {
  await openHistory(page);
  await page.getByRole("link", { name: `Abrir a importação de ${file}` }).click();
  await expect(page.getByRole("heading", { name: file })).toBeVisible();
}

/** A line that appears once in the account sample. */
const BOLETO = /ASSOCIACAO EXEMPLO DE ENSINO/;

const undoDialog = (page: Page) => page.getByRole("dialog", { name: /^Desfazer a importação de / });
const lineRows = (page: Page) => page.getByRole("region", { name: "Linhas do arquivo" }).getByRole("row").filter({ hasNot: page.getByRole("columnheader") });

test("the history lists imports newest first and opens one with its lines", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await createCard(page, "Nubank cartão");
  await importFile(page, ACCOUNT, "Nubank");
  await importFile(page, CARD, "Nubank cartão", true);

  await openHistory(page);
  const list = page.getByRole("region", { name: "Importações feitas" });
  const batches = list.locator("[data-batch]");
  await expect(batches).toHaveCount(2);
  await expect(batches.nth(0)).toContainText(CARD);
  await expect(batches.nth(0)).toContainText("Nubank cartão");
  await expect(batches.nth(0)).toContainText("43 criados");
  await expect(batches.nth(1)).toContainText(ACCOUNT);
  await expect(batches.nth(1)).toContainText("22 criados");
  await expect(batches.nth(1)).toContainText("OFX");

  // Opening a batch (a click anywhere on the row) shows its lines and what came out of them.
  await batches.nth(0).click();
  await expect(page.getByRole("heading", { name: CARD })).toBeVisible();
  await expect(page.getByTestId("batch-counts")).toHaveText("43 criados");
  await expect(lineRows(page)).toHaveCount(43);
  await expect(page.locator('[data-result="created"]')).toHaveCount(42);
  await expect(page.locator('[data-result="linked"]')).toHaveCount(1);
  await expect(page.locator('[data-result="linked"]')).toContainText("Virou transferência");

  // Each created line links to its register.
  await page.locator('[data-result="created"]').first().getByRole("link").click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank cartão" })).toBeVisible();
  await expect(page.getByTestId("import-filter")).toBeVisible();

  // Back to the list from a batch.
  await page.goBack();
  await expect(page.getByRole("heading", { name: CARD })).toBeVisible();
  await page.getByRole("button", { name: "Voltar ao histórico" }).click();
  await expect(list).toBeVisible();
});

test("undoing a whole import deletes what it created, keeps the record and lets the file in again", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await importFile(page, ACCOUNT, "Nubank");
  await page.getByRole("button", { name: "Ver histórico" }).click();
  await expect(page.getByRole("heading", { name: ACCOUNT })).toBeVisible();

  await page.getByRole("button", { name: "Desfazer importação" }).click();
  const dialog = undoDialog(page);
  await expect(dialog).toBeVisible();
  await expect(dialog.getByTestId("undo-delete")).toHaveText("22 lançamentos criados por ela serão excluídos.");
  await expect(dialog).toContainText("cópia de segurança");
  await expect(dialog).toContainText("Favorecidos, tags e regras");
  await expect(dialog.getByTestId("undo-changes")).toHaveCount(0);

  // Cancel changes nothing.
  await dialog.getByRole("button", { name: "Cancelar" }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  await dialog.getByRole("button", { name: "Desfazer importação" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("Importação desfeita: 22 lançamentos excluídos")).toBeVisible();

  // The batch stays as undone, with its lines and outcomes, and cannot be undone again.
  await expect(page.getByTestId("batch-undone")).toHaveText("Desfeita");
  await expect(page.getByText(/^Desfeita em /)).toBeVisible();
  await expect(page.getByRole("button", { name: "Desfazer importação" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Ver no registro" })).toHaveCount(0);
  await expect(lineRows(page)).toHaveCount(22);
  await expect(page.locator('[data-result="created"]')).toHaveCount(22);
  await expect(lineRows(page).getByRole("link")).toHaveCount(0);
  await page.getByRole("button", { name: "Voltar ao histórico" }).click();
  await expect(page.locator("[data-batch]")).toContainText("Desfeita");

  await openRegister(page, "Nubank");
  await expect(registerRow(page, BOLETO)).toHaveCount(0);

  // The same file imports again: its lines are new, not duplicates.
  await review(page, ACCOUNT, "Nubank");
  await expect(page.getByTestId("sum-create")).toHaveText("22");
  await expect(page.getByTestId("same-file")).toHaveCount(0);
  await page.getByRole("button", { name: "Importar 22 lançamentos" }).click();
  await expect(registerRow(page, BOLETO)).toHaveCount(1);
});

test("changes made after the import are listed and need an explicit confirmation", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await importFile(page, ACCOUNT, "Nubank");
  await page.getByRole("button", { name: /^Editar o lançamento Pagamento de boleto efetuado - ASSOCIACAO/ }).click();
  await page.getByLabel("Descrição").fill("Resgate da reserva");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await openBatch(page, ACCOUNT);
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  const dialog = undoDialog(page);
  const changes = dialog.getByTestId("undo-changes");
  await expect(changes).toContainText("Alguns lançamentos mudaram depois da importação");
  await expect(changes).toContainText("1 foi editado");
  const go = dialog.getByRole("button", { name: "Desfazer importação" });
  await expect(go).toBeDisabled();
  await dialog.getByLabel("Entendi, desfazer mesmo assim").check();
  await expect(go).toBeEnabled();
  await go.click();
  await expect(dialog).toBeHidden();
  await expect(page.getByTestId("batch-undone")).toBeVisible();
  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Resgate da reserva")).toHaveCount(0);
});

test("an import with reconciled entries cannot be undone", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await importFile(page, ACCOUNT, "Nubank");
  await reconcileAll(page, "64740");

  await openBatch(page, ACCOUNT);
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  const dialog = undoDialog(page);
  await expect(dialog.getByRole("alert")).toContainText("Não é possível desfazer");
  await expect(dialog.getByRole("alert")).toContainText("22 lançamentos desta importação já foram conciliados.");
  await expect(dialog.getByRole("button", { name: "Desfazer importação" })).toBeDisabled();
});

test("a payment linked as a transfer goes back to how it was, and the earlier import waits for it", async ({ page }) => {
  // The register lists only the rows that fit; the header now holds "Importar extrato" too (UX1-S15), so give it room.
  await page.setViewportSize({ width: 1280, height: 900 });
  await openLedger(page);
  await createChecking(page, "Nubank");
  await createCard(page, "Nubank cartão");
  await importFile(page, ACCOUNT, "Nubank");
  await importFile(page, CARD, "Nubank cartão", true);
  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Pagamento de fatura").filter({ hasText: "Nubank cartão" })).toHaveCount(1);

  // The account import comes first: the card import used its payment, so it is blocked.
  await openBatch(page, ACCOUNT);
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  let dialog = undoDialog(page);
  await expect(dialog.getByRole("alert")).toContainText("Desfaça aquela primeiro");
  await expect(dialog.getByRole("button", { name: "Desfazer importação" })).toBeDisabled();
  await dialog.getByRole("button", { name: "Abrir a outra importação" }).click();
  await expect(page.getByRole("heading", { name: CARD })).toBeVisible();

  await page.getByRole("button", { name: "Desfazer importação" }).click();
  dialog = undoDialog(page);
  await expect(dialog.getByTestId("undo-delete")).toHaveText("42 lançamentos criados por ela serão excluídos.");
  await expect(dialog.getByTestId("undo-unlink")).toHaveText("1 pagamento ligado como transferência volta a ser como era antes.");
  await dialog.getByRole("button", { name: "Desfazer importação" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("1 pagamento voltou a ser como era.")).toBeVisible();
  await expect(page.getByTestId("batch-undone")).toBeVisible();

  // The payment is back in the account as a plain expense; the card is empty.
  await openRegister(page, "Nubank");
  const payments = registerRow(page, "Pagamento de fatura");
  await expect(payments).toHaveCount(2);
  for (const row of await payments.all()) await expect(row).not.toContainText("Nubank cartão");

  // Now the account import can be undone too.
  await openBatch(page, ACCOUNT);
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  dialog = undoDialog(page);
  await expect(dialog.getByTestId("undo-delete")).toHaveText("22 lançamentos criados por ela serão excluídos.");
  await dialog.getByRole("button", { name: "Desfazer importação" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByTestId("batch-undone")).toBeVisible();
});

test("the history fits the minimum window and the narrow sizes", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await importFile(page, ACCOUNT, "Nubank");
  for (const [width, height] of [[960, 600], [640, 800], [1440, 800]]) {
    await page.setViewportSize({ width, height });
    await openHistory(page);
    await expect(page.locator("[data-batch]")).toHaveCount(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.getByRole("link", { name: `Abrir a importação de ${ACCOUNT}` }).click();
    await expect(lineRows(page)).toHaveCount(22);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  }
});
