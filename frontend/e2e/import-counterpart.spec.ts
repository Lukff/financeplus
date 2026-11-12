import { expect, test, type Page } from "@playwright/test";
import { ACCOUNT, createChecking, openLedger, openRegister, registerRow, review } from "./helpers";

// A Pix the user made between two of their own banks, on the mock bindings: the Nubank sample has
// "Transferência recebida pelo Pix - MARIA TESTE DA SILVA" of R$ 3.200,00 on 04/03, and the
// synthetic other-bank-account.ofx has the same movement leaving the other bank that day.

// The register windows its rows, and the page margin (UX1-S4) leaves it a little less height: a taller window keeps the row in view.
test.use({ viewport: { width: 1280, height: 900 } });

const OTHER = "other-bank-account.ofx";
const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const pixRow = (page: Page) => rows(page).filter({ hasText: "MARIA TESTE DA SILVA" }).filter({ hasText: "3.200,00" });

test("a Pix between the user's own banks becomes a transfer, and the other bank's file does not repeat it", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await createChecking(page, "Banco Exemplo");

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
  await openLedger(page);
  await createChecking(page, "Nubank");
  await createChecking(page, "Banco Exemplo");
  await review(page, ACCOUNT, "Nubank");

  const out = rows(page).filter({ hasText: "LOJA EXEMPLO DE RELOGIOS" });
  await out.getByRole("button", { name: /como transferência entre suas contas/ }).click();
  await expect(out.getByLabel("Foi para")).toBeVisible();
  await expect(out.getByTestId("payee")).toHaveCount(0);
  await out.getByRole("button", { name: "Cancelar" }).click();
  await expect(out.getByTestId("payee")).toBeVisible();
  await expect(page.getByTestId("sum-transfer")).toHaveCount(0);
});
