import { expect, test, type Page } from "@playwright/test";
import { accountRow, createCard, createChecking, goTo, openLedger } from "./helpers";

// M2-S14 addition: the opening balance accepts a negative value (an overdrawn account, a credit on
// a card); every other money field stays digits-only.

function openingDialog(page: Page, name: string) {
  return page.getByRole("dialog", { name: `Saldo inicial de “${name}”` });
}

async function adjustFromAccounts(page: Page, name: string) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: `Ajustar o saldo inicial de ${name}` }).click();
  await expect(openingDialog(page, name)).toBeVisible();
}

test("creating an account with a negative opening balance through the sign control", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });
  await dialog.getByLabel("Nome da conta").fill("Santander");
  const amount = dialog.getByLabel(/Quanto você tem nela hoje/);
  await amount.fill("125000");
  await expect(amount).toHaveValue("1.250,00");
  await expect(dialog.getByText("Use negativo se a conta já começou no vermelho.")).toBeVisible();

  const sign = dialog.getByRole("group", { name: "Sinal do valor" });
  await expect(sign.getByRole("button", { name: "Positivo" })).toHaveAttribute("aria-pressed", "true");
  await sign.getByRole("button", { name: "Negativo" }).click();
  await expect(amount).toHaveValue("−1.250,00");
  await expect(sign.getByRole("button", { name: "Negativo" })).toHaveAttribute("aria-pressed", "true");
  await expect(dialog.getByLabel("Valor de que dia?")).toBeVisible();
  await dialog.getByRole("button", { name: "Criar conta" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Santander")).toContainText("−R$ 1.250,00");

  // Back to positive with the same control, in a second account.
  await adjustFromAccounts(page, "Santander");
  const adjust = openingDialog(page, "Santander");
  await expect(adjust.getByTestId("opening-current")).toContainText("Saldo inicial atual: −R$ 1.250,00");
  await expect(adjust.getByLabel("Quanto você tinha nela?")).toHaveValue("−1.250,00");
  await adjust.getByRole("button", { name: "Positivo" }).click();
  await expect(adjust.getByTestId("opening-preview")).toContainText("passa de −R$ 1.250,00 para R$ 1.250,00");
});

test("adjusting to a negative value by typing the minus key, keyboard only", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Inter", "10000");
  await adjustFromAccounts(page, "Inter");
  const dialog = openingDialog(page, "Inter");
  const amount = dialog.getByLabel("Quanto você tinha nela?");
  await expect(amount).toBeFocused();
  await expect(amount).toHaveValue("100,00");

  await page.keyboard.press("-");
  await expect(amount).toHaveValue("−100,00");
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de R$ 100,00 para −R$ 100,00");
  await page.keyboard.type("5"); // digits keep filling from the right, the sign stays
  await expect(amount).toHaveValue("−1.000,05");
  await page.keyboard.press("-"); // the key toggles back
  await expect(amount).toHaveValue("1.000,05");
  await page.keyboard.press("-");
  await expect(amount).toHaveValue("−1.000,05");

  // Tab reaches the sign control and the buttons work with the keyboard.
  await page.keyboard.press("Tab");
  await expect(dialog.getByRole("button", { name: "Positivo" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(amount).toHaveValue("1.000,05");
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("End"); // tabbing into a field selects its text; go to the end first
  await page.keyboard.press("-");
  await expect(amount).toHaveValue("−1.000,05");

  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Inter")).toContainText("−R$ 1.000,05");

  // Zero still removes it, from a negative value.
  await adjustFromAccounts(page, "Inter");
  await dialog.getByLabel("Quanto você tinha nela?").fill("");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await page.getByRole("dialog", { name: "Remover o saldo inicial de “Inter”?" }).getByRole("button", { name: "Remover saldo inicial" }).click();
  await expect(accountRow(page, "Inter")).toContainText("R$ 0,00");
});

test("a card takes a credit in the user's favor as a negative value", async ({ page }) => {
  await openLedger(page);
  await createCard(page, "Visa");
  await adjustFromAccounts(page, "Visa");
  const dialog = openingDialog(page, "Visa");
  await expect(dialog.getByText("Positivo é o que você devia; negativo é crédito a seu favor.")).toBeVisible();
  const amount = dialog.getByLabel("Quanto você devia nela?");
  await amount.fill("-30000");
  await expect(amount).toHaveValue("−300,00");
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de R$ 0,00 para −R$ 300,00");
  await dialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Visa")).toContainText("−R$ 300,00");

  await adjustFromAccounts(page, "Visa");
  await expect(dialog.getByTestId("opening-current")).toContainText("Saldo inicial atual: −R$ 300,00");
  await dialog.getByLabel("Quanto você devia nela?").fill("80000");
  await expect(dialog.getByTestId("opening-preview")).toContainText("passa de −R$ 300,00 para R$ 800,00");
});

test("other money fields stay digits-only and reject a minus", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Caixa", "10000");
  await page.keyboard.press("g");
  const amount = page.getByLabel("Quanto");
  await amount.fill("-1500");
  await expect(amount).toHaveValue("15,00");
  await page.keyboard.press("-");
  await expect(amount).toHaveValue("15,00");
  await expect(page.getByRole("group", { name: "Sinal do valor" })).toHaveCount(0);
});
