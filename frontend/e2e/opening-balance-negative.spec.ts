import { expect, test, type Page } from "@playwright/test";
import { accountRow, createCard, createChecking, goTo, openLedger } from "./helpers";

// M2-S14 addition: an opening balance can start below zero (an overdrawn account, a credit on a
// card). The amount is always typed as positive digits; the direction is an explicit choice.

function openingDialog(page: Page, name: string) {
  return page.getByRole("dialog", { name: `Saldo inicial de “${name}”` });
}

async function adjustFromAccounts(page: Page, name: string) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: `Ajustar o saldo inicial de ${name}` }).click();
  await expect(openingDialog(page, name)).toBeVisible();
}

test("creating an account 'no vermelho' through the direction choice, then adjusting back to positive", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });
  await dialog.getByLabel("Nome da conta").fill("Santander");
  const direction = dialog.getByRole("group", { name: "A conta começou:" });
  await expect(direction).toHaveCount(0); // no amount, no direction

  const amount = dialog.getByLabel(/Quanto você tem nela hoje/);
  await amount.fill("125000");
  await expect(amount).toHaveValue("1.250,00");
  await expect(direction.getByRole("button", { name: "Com saldo" })).toHaveAttribute("aria-pressed", "true");
  await expect(dialog.getByText("“No vermelho” é quando a conta já começou abaixo de zero.")).toBeVisible();
  await direction.getByRole("button", { name: "No vermelho" }).click();
  await expect(direction.getByRole("button", { name: "No vermelho" })).toHaveAttribute("aria-pressed", "true");
  await expect(amount).toHaveValue("1.250,00"); // the field itself stays positive
  await expect(dialog.getByLabel("Valor de que dia?")).toBeVisible();

  // Emptying the amount takes the control away and the choice back to the usual one.
  await amount.fill("");
  await expect(direction).toHaveCount(0);
  await amount.fill("125000");
  await expect(direction.getByRole("button", { name: "Com saldo" })).toHaveAttribute("aria-pressed", "true");
  await direction.getByRole("button", { name: "No vermelho" }).click();

  await dialog.getByRole("button", { name: "Criar conta" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Santander")).toContainText("−R$ 1.250,00");

  // The adjust dialog opens on the magnitude with the direction preselected.
  await adjustFromAccounts(page, "Santander");
  const adjust = openingDialog(page, "Santander");
  await expect(adjust.getByTestId("opening-current")).toContainText("Saldo inicial atual: −R$ 1.250,00");
  await expect(adjust.getByLabel("Quanto você tinha nela?")).toHaveValue("1.250,00");
  const adjustDirection = adjust.getByRole("group", { name: "A conta começou:" });
  await expect(adjustDirection.getByRole("button", { name: "No vermelho" })).toHaveAttribute("aria-pressed", "true");
  await adjustDirection.getByRole("button", { name: "Com saldo" }).click();
  await expect(adjust.getByTestId("opening-preview")).toContainText("passa de −R$ 1.250,00 para R$ 1.250,00");
  await adjust.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(adjust).toBeHidden();
  await expect(accountRow(page, "Santander")).toContainText("R$ 1.250,00");
  await expect(accountRow(page, "Santander")).not.toContainText("−");
});

test("adjusting to a negative balance by choosing the direction, keyboard only", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Inter", "10000");
  await adjustFromAccounts(page, "Inter");
  const dialog = openingDialog(page, "Inter");
  const amount = dialog.getByLabel("Quanto você tinha nela?");
  await expect(amount).toBeFocused();
  await expect(amount).toHaveValue("100,00");
  const direction = dialog.getByRole("group", { name: "A conta começou:" });
  await expect(direction.getByRole("button", { name: "Com saldo" })).toHaveAttribute("aria-pressed", "true");

  await page.keyboard.type("5"); // digits keep filling from the right
  await expect(amount).toHaveValue("1.000,05");
  await page.keyboard.press("-"); // a minus is not a sign here: it is dropped
  await expect(amount).toHaveValue("1.000,05");

  // Tab reaches the direction control (after the date parts) and its buttons work with the keyboard.
  const first = direction.getByRole("button", { name: "Com saldo" });
  for (let i = 0; i < 6 && !(await first.evaluate((el) => el === document.activeElement)); i++) {
    await page.keyboard.press("Tab"); // the date input has day, month and year parts first
  }
  await expect(direction.getByRole("button", { name: "Com saldo" })).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(direction.getByRole("button", { name: "No vermelho" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(direction.getByRole("button", { name: "No vermelho" })).toHaveAttribute("aria-pressed", "true");
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de R$ 100,00 para −R$ 1.000,05");

  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Inter")).toContainText("−R$ 1.000,05");

  // Zero still removes it, from a negative value; the control disappears with the amount.
  await adjustFromAccounts(page, "Inter");
  await dialog.getByLabel("Quanto você tinha nela?").fill("");
  await expect(direction).toHaveCount(0);
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await page.getByRole("dialog", { name: "Remover o saldo inicial de “Inter”?" }).getByRole("button", { name: "Remover saldo inicial" }).click();
  await expect(accountRow(page, "Inter")).toContainText("R$ 0,00");
});

test("a card takes a credit in the user's favor through the direction choice", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Visa");
  await adjustFromAccounts(page, "Visa");
  const dialog = openingDialog(page, "Visa");
  const amount = dialog.getByLabel("Quanto você devia nela?");
  const direction = dialog.getByRole("group", { name: "A conta começou:" });
  await expect(direction).toHaveCount(0);
  await amount.fill("30000");
  await expect(amount).toHaveValue("300,00");
  await expect(direction.getByRole("button", { name: "Devendo" })).toHaveAttribute("aria-pressed", "true");
  await expect(dialog.getByText(/“Com crédito a meu favor” é quando/)).toBeVisible();
  await direction.getByRole("button", { name: "Com crédito a meu favor" }).click();
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de R$ 0,00 para −R$ 300,00");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Visa")).toContainText("−R$ 300,00");

  await adjustFromAccounts(page, "Visa");
  await expect(dialog.getByTestId("opening-current")).toContainText("Saldo inicial atual: −R$ 300,00");
  await expect(amount).toHaveValue("300,00");
  await expect(direction.getByRole("button", { name: "Com crédito a meu favor" })).toHaveAttribute("aria-pressed", "true");
  await direction.getByRole("button", { name: "Devendo" }).click();
  await amount.fill("80000");
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de −R$ 300,00 para R$ 800,00");
});

test("money fields stay digits-only and reject a typed minus", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Caixa", "10000");
  await adjustFromAccounts(page, "Caixa");
  const opening = openingDialog(page, "Caixa").getByLabel("Quanto você tinha nela?");
  await opening.fill("-1500");
  await expect(opening).toHaveValue("15,00");
  await page.keyboard.press("Escape");

  await page.keyboard.press("g");
  const amount = page.getByLabel("Quanto");
  await amount.fill("-1500");
  await expect(amount).toHaveValue("15,00");
  await page.keyboard.press("-");
  await expect(amount).toHaveValue("15,00");
});
