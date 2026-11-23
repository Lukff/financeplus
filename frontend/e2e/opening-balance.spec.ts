import { expect, test, type Page } from "@playwright/test";
import {
  accountRow,
  createCard,
  createChecking,
  goTo,
  openLedger,
  openRegister,
  pickFromRowMenu,
  reconcileAll,
  registerRow,
  registerMenu,
} from "./helpers";

// Opening balance can be set or adjusted at any time; DateInput uses dd/mm/aaaa.
const shown = (d: Date) => iso(d).split("-").reverse().join("/");
const iso = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
const br = (s: string) => s.split("-").reverse().join("/");

function openingDialog(page: Page, name: string) {
  return page.getByRole("dialog", { name: `Saldo inicial de “${name}”` });
}

async function adjustFromAccounts(page: Page, name: string) {
  await goTo(page, "Contas");
  await pickFromRowMenu(page, accountRow(page, name), name, "Ajustar saldo inicial");
  await expect(openingDialog(page, name)).toBeVisible();
}

/** A quick expense from the given account, dated today. */
async function spend(page: Page, digits: string, description: string) {
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

test("from the Contas screen: set, change, move and remove the opening balance", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await spend(page, "5000", "Almoço");
  await goTo(page, "Contas");
  await expect(accountRow(page, "Nubank")).toContainText("−R$ 50,00");

  // Set: none yet; the date proposed is the day before the earliest entry (today's expense).
  await adjustFromAccounts(page, "Nubank");
  const dialog = openingDialog(page, "Nubank");
  await expect(dialog.getByTestId("opening-current")).toHaveText("Esta conta ainda não tem saldo inicial.");
  const yesterday = new Date();
  yesterday.setDate(yesterday.getDate() - 1);
  await expect(dialog.getByLabel("Valor de que dia?")).toHaveValue(shown(yesterday));
  await dialog.getByLabel("Quanto você tinha nela?").fill("100000");
  await expect(dialog.getByTestId("opening-preview")).toContainText("O saldo atual passa de −R$ 50,00 para R$ 950,00.");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "Saldo inicial registrado" })).toBeVisible();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 950,00");

  // Change the amount: the current one is shown and prefilled.
  await adjustFromAccounts(page, "Nubank");
  await expect(dialog.getByTestId("opening-current")).toHaveText(
    `Saldo inicial atual: R$ 1.000,00 em ${br(iso(yesterday))}.`,
  );
  await expect(dialog.getByLabel("Quanto você tinha nela?")).toHaveValue("1.000,00");
  await expect(dialog.getByRole("button", { name: "Salvar saldo inicial" })).toBeDisabled(); // nothing changed yet
  await dialog.getByLabel("Quanto você tinha nela?").fill("120000");
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de R$ 950,00 para R$ 1.150,00");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Saldo inicial atualizado" })).toBeVisible();
  await expect(accountRow(page, "Nubank")).toContainText("R$ 1.150,00");

  // Change the date only: the balance stays, the entry moves; still one opening entry.
  await adjustFromAccounts(page, "Nubank");
  await dialog.getByLabel("Valor de que dia?").fill("2026-01-15");
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de R$ 1.150,00 para R$ 1.150,00");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(dialog).toBeHidden();
  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Saldo inicial")).toHaveCount(1);
  await expect(registerRow(page, "Saldo inicial")).toContainText("15/01/2026");

  // Zero removes it, after a confirmation that says so.
  await adjustFromAccounts(page, "Nubank");
  await dialog.getByLabel("Quanto você tinha nela?").fill("");
  await expect(dialog.getByText("Deixe em zero para remover o saldo inicial.")).toBeVisible();
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  const confirm = page.getByRole("dialog", { name: "Remover o saldo inicial de “Nubank”?" });
  await expect(confirm).toContainText(
    "O saldo inicial de R$ 1.200,00 sai do extrato e o saldo atual passa de R$ 1.150,00 para −R$ 50,00.",
  );
  await confirm.getByRole("button", { name: "Remover saldo inicial" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Saldo inicial removido" })).toBeVisible();
  await expect(accountRow(page, "Nubank")).toContainText("−R$ 50,00");
});

test("from the register, keyboard only: the hint appears without an opening balance and goes away", async ({
  page,
}) => {
  await openLedger(page, { accounts: [{ name: "Inter" }] });
  await openRegister(page, "Inter");
  const hint = page.getByTestId("opening-hint");
  await expect(hint).toContainText("sem saldo inicial.");

  await hint.getByRole("button", { name: "Informar saldo inicial" }).focus();
  await page.keyboard.press("Enter");
  const dialog = openingDialog(page, "Inter");
  const amount = dialog.getByLabel("Quanto você tinha nela?");
  await expect(amount).toBeFocused();
  await expect(dialog.getByLabel("Valor de que dia?")).toHaveValue(shown(new Date())); // no entries: today
  await page.keyboard.type("25000");
  await expect(amount).toHaveValue("250,00");
  await page.keyboard.press("Enter");
  await expect(dialog).toBeHidden();
  await expect(hint).toBeHidden();
  await expect(registerRow(page, "Saldo inicial")).toContainText("250,00");
  await expect(page.locator("header").getByText("R$ 250,00")).toBeVisible();

  // The header action changes it; zero removes it and the hint comes back.
  await registerMenu(page, "Ajustar saldo inicial");
  await expect(amount).toBeFocused();
  await amount.fill("");
  await page.keyboard.press("Enter");
  const confirm = page.getByRole("dialog", { name: "Remover o saldo inicial de “Inter”?" });
  await expect(confirm).toBeVisible();
  await confirm.getByRole("button", { name: "Remover saldo inicial" }).click();
  await expect(hint).toBeVisible();
  await expect(registerRow(page, "Saldo inicial")).toHaveCount(0);
});

test("an account created with an opening balance shows no hint; a card takes what is owed", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Itaú", opening: 10000 }] });
  await openRegister(page, "Itaú");
  await page.getByRole("button", { name: "Mais ações do extrato" }).click();
  await expect(page.getByRole("menuitem", { name: "Ajustar saldo inicial" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("opening-hint")).toHaveCount(0);

  await createCard(page, "Visa");
  await adjustFromAccounts(page, "Visa");
  const dialog = openingDialog(page, "Visa");
  await dialog.getByLabel("Quanto você devia nela?").fill("80000");
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de R$ 0,00 para R$ 800,00");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(accountRow(page, "Visa")).toContainText("R$ 800,00");
  await expect(accountRow(page, "Visa")).toContainText("a pagar");
});

test("a reconciled opening balance cannot be adjusted", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Caixa", "10000"); // through the dialog: creating it with an opening balance is the subject
  await openRegister(page, "Caixa");
  await reconcileAll(page, "10000");
  await registerMenu(page, "Ajustar saldo inicial");
  const dialog = openingDialog(page, "Caixa");
  await expect(dialog).toContainText("Este saldo inicial já está conciliado e não pode mais ser alterado.");
  await expect(dialog.getByRole("button", { name: "Salvar saldo inicial" })).toBeDisabled();
});
