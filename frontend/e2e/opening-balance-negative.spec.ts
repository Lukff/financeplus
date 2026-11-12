import { expect, test, type Page } from "@playwright/test";
import { accountRow, createCard, goTo, openLedger, pickFromRowMenu } from "./helpers";

// M2-S14 addition: an opening balance can start below zero (an overdrawn account, a credit on a
// card). The amount is always typed as positive digits; the direction is an explicit choice.

function openingDialog(page: Page, name: string) {
  return page.getByRole("dialog", { name: `Saldo inicial de “${name}”` });
}

async function adjustFromAccounts(page: Page, name: string) {
  await goTo(page, "Contas");
  await pickFromRowMenu(page, accountRow(page, name), name, "Ajustar saldo inicial");
  await expect(openingDialog(page, name)).toBeVisible();
}

test("creating an account 'no vermelho' through the direction choice, adjusting back to positive, then adjusting to negative by keyboard only", async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });
  await dialog.getByLabel("Nome", { exact: true }).fill("Santander");
  const direction = dialog.getByRole("group", { name: "A conta começou:" });
  await expect(direction).toHaveCount(0); // no amount, no direction

  const amount = dialog.getByLabel(/Quanto tem nela hoje/);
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

  // Adjusting to a negative balance by choosing the direction, keyboard only.
  await adjustFromAccounts(page, "Santander");
  const kdialog = openingDialog(page, "Santander");
  const kamount = kdialog.getByLabel("Quanto você tinha nela?");
  await expect(kamount).toBeFocused();
  await expect(kamount).toHaveValue("1.250,00");
  const kdirection = kdialog.getByRole("group", { name: "A conta começou:" });
  await expect(kdirection.getByRole("button", { name: "Com saldo" })).toHaveAttribute("aria-pressed", "true");

  await page.keyboard.type("5"); // digits keep filling from the right
  await expect(kamount).toHaveValue("12.500,05");
  await page.keyboard.press("-"); // a minus is not a sign here: it is dropped
  await expect(kamount).toHaveValue("12.500,05");

  // Tab reaches the direction control (after the date parts) and its buttons work with the keyboard.
  const first = kdirection.getByRole("button", { name: "Com saldo" });
  for (let i = 0; i < 6 && !(await first.evaluate((el) => el === document.activeElement)); i++) {
    await page.keyboard.press("Tab"); // the date input has day, month and year parts first
  }
  await expect(kdirection.getByRole("button", { name: "Com saldo" })).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(kdirection.getByRole("button", { name: "No vermelho" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(kdirection.getByRole("button", { name: "No vermelho" })).toHaveAttribute("aria-pressed", "true");
  await expect(kdialog.getByTestId("opening-preview")).toContainText("passa de R$ 1.250,00 para −R$ 12.500,05");

  await kdialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await expect(kdialog).toBeHidden();
  await expect(accountRow(page, "Santander")).toContainText("−R$ 12.500,05");

  // Zero still removes it, from a negative value; the control disappears with the amount.
  await adjustFromAccounts(page, "Santander");
  await kdialog.getByLabel("Quanto você tinha nela?").fill("");
  await expect(kdirection).toHaveCount(0);
  await kdialog.getByRole("button", { name: "Salvar saldo inicial" }).click();
  await page.getByRole("dialog", { name: "Remover o saldo inicial de “Santander”?" }).getByRole("button", { name: "Remover saldo inicial" }).click();
  await expect(accountRow(page, "Santander")).toContainText("R$ 0,00");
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
  await openLedger(page, { accounts: [{ name: "Caixa", opening: 10000 }] });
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

// Presentation of the negative state: color is never the only signal (minus sign, option text and
// a screen-reader description stay), and it is a stable hook (data-tone) rather than a pixel color.
test("a negative opening balance shows the negative tone, in both themes, and clears with the direction", async ({ page }) => {
  const errors: string[] = [];
  page.on("console", (msg) => msg.type() === "error" && errors.push(msg.text()));
  page.on("pageerror", (err) => errors.push(err.message));

  await openLedger(page, { accounts: [{ name: "Itaú", opening: 10000 }, { name: "Elo", kind: "credit_card" }] });

  // Dark only (T11): the negative tone is a data-tone hook, the same in both themes.
  for (const scheme of ["dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await adjustFromAccounts(page, "Itaú");
    const dialog = openingDialog(page, "Itaú");
    const amount = dialog.getByLabel("Quanto você tinha nela?");
    const control = amount.locator("..");
    const direction = dialog.getByRole("group", { name: "A conta começou:" });

    await expect(control).not.toHaveAttribute("data-tone", "negative");
    await expect(control).toContainText("R$");
    await expect(control).not.toContainText("−R$");
    await expect(amount).not.toHaveAccessibleDescription(/Valor negativo/);

    await direction.getByRole("button", { name: "No vermelho" }).click();
    await expect(control).toHaveAttribute("data-tone", "negative");
    await expect(control).toContainText("−R$");
    await expect(amount).toHaveValue("100,00"); // still the positive digits
    await expect(amount).toHaveAccessibleDescription(/Valor negativo: a conta começa no vermelho/);
    await expect(dialog.getByTestId("opening-preview").locator(".neg")).toHaveText("−R$ 100,00");

    await direction.getByRole("button", { name: "Com saldo" }).click();
    await expect(control).not.toHaveAttribute("data-tone", "negative");
    await expect(dialog.getByTestId("opening-preview").locator(".neg")).toHaveCount(0);
    await direction.getByRole("button", { name: "No vermelho" }).click();
    await expect(control).toHaveAttribute("data-tone", "negative");
    await amount.fill("");
    await expect(direction).toHaveCount(0);
    await expect(control).not.toHaveAttribute("data-tone", "negative");
    await amount.fill("5000");
    await expect(control).not.toHaveAttribute("data-tone", "negative"); // back to the default direction
    await direction.getByRole("button", { name: "No vermelho" }).click();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
  }

  // Card: a credit in the user's favor is the unusual choice and gets the same tone.
  await adjustFromAccounts(page, "Elo");
  const card = openingDialog(page, "Elo");
  const owed = card.getByLabel("Quanto você devia nela?");
  await owed.fill("30000");
  await expect(owed).not.toHaveAccessibleDescription(/Valor negativo/);
  await card.getByRole("group", { name: "A conta começou:" }).getByRole("button", { name: "Com crédito a meu favor" }).click();
  await expect(owed.locator("..")).toHaveAttribute("data-tone", "negative");
  await expect(owed).toHaveAccessibleDescription(/Valor negativo: você começa com crédito a seu favor/);
  await page.keyboard.press("Escape");

  // Create dialog.
  // Dark only (T11): the negative tone is a data-tone hook, the same in both themes.
  for (const scheme of ["dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await goTo(page, "Contas");
    await page.getByRole("button", { name: "Nova conta" }).first().click();
    const create = page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });
    await create.getByLabel("Nome", { exact: true }).fill(`Nova ${scheme}`);
    const value = create.getByLabel(/Quanto tem nela hoje/);
    await value.fill("125000");
    const field = value.locator("..");
    await expect(field).not.toHaveAttribute("data-tone", "negative");
    await create.getByRole("group", { name: "A conta começou:" }).getByRole("button", { name: "No vermelho" }).click();
    await expect(field).toHaveAttribute("data-tone", "negative");
    await expect(field).toContainText("−R$");
    await expect(value).toHaveAccessibleDescription(/Valor negativo/);
    await page.keyboard.press("Escape");
    await expect(create).toBeHidden();
  }
  expect(errors).toEqual([]);
});
