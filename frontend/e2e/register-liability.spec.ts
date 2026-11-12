import { expect, test } from "@playwright/test";
import { createCard, createChecking, openLedger, openRegister, registerRow } from "./helpers";

// UX1-S1: a liability register (card, loan) reads from the debt's side. A purchase is money out in
// ink, a payment is neutral, and the balance is called "Devo", never "Saldo".

async function spend(page: import("@playwright/test").Page, digits: string, description: string, from: string) {
  await page.getByRole("button", { name: /^Gastei/ }).click();
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByLabel("Saiu de").selectOption({ label: from });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

test("a card register shows a purchase as money out and the balance as what is owed", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "500000");
  await createCard(page, "Visa");

  await page.getByRole("link", { name: "Início" }).click();
  await spend(page, "52000", "Geladeira", "Visa");
  await page.keyboard.press("t");
  await page.getByLabel("Quanto").fill("20000");
  await page.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await page.getByLabel("Foi para").selectOption({ label: "Visa" });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await openRegister(page, "Visa");
  await expect(page.getByTestId("register-owe-now")).toHaveText("R$ 320,00");
  await expect(page.getByText("Devo agora")).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Devo depois" })).toBeVisible();
  await expect(page.getByText("Saldo", { exact: true })).toHaveCount(0);
  await expect(page.getByRole("columnheader", { name: "Saldo" })).toHaveCount(0);

  const purchase = registerRow(page, "Geladeira").getByRole("cell", { name: /520,00/ }).first();
  await expect(purchase).toHaveText("−520,00");
  await expect(purchase).not.toHaveClass(/fp-amount--income/);
  await expect(purchase).not.toHaveClass(/fp-amount--transfer/);

  const payment = registerRow(page, "Nubank").getByRole("cell", { name: /200,00/ }).first();
  await expect(payment).toHaveText("+200,00");
  await expect(payment).toHaveClass(/fp-amount--transfer/);
  await expect(payment).not.toHaveClass(/fp-amount--income/);
});

test("a bank register keeps its Saldo and the income colour", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await openRegister(page, "Nubank");
  await expect(page.getByText("Saldo", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Devo agora")).toHaveCount(0);
  await expect(registerRow(page, "Saldo inicial").getByRole("cell", { name: /1\.000,00/ }).first()).toHaveClass(/fp-amount--income/);
});
