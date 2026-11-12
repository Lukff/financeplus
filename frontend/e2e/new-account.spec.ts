import { expect, test } from "@playwright/test";
import { accountRow, goTo, openLedger } from "./helpers";

// UX1-S8: Nova conta asks three things (four for a card).

test.beforeEach(async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
});

const dialogOf = (page: import("@playwright/test").Page) =>
  page.getByRole("dialog", { name: "Qual conta vamos cadastrar?" });

test("the types are short chips whose accessible names are the full names", async ({ page }) => {
  const dialog = dialogOf(page);
  const pairs: [string, string][] = [
    ["Corrente", "Conta corrente"],
    ["Poupança", "Poupança"],
    ["Carteira", "Dinheiro ou carteira"],
    ["Cartão", "Cartão de crédito"],
    ["Investimento", "Investimento"],
    ["Empréstimo", "Empréstimo ou financiamento"],
    ["A receber", "Dinheiro a receber"],
    ["Renda", "Fonte de renda"],
  ];
  const group = dialog.getByRole("group", { name: "Que tipo de conta?" });
  await expect(group.getByRole("button")).toHaveCount(8);
  for (const [short, full] of pairs) {
    const chip = group.getByRole("button", { name: full, exact: true });
    await expect(chip).toHaveText(short);
    await expect(chip).toHaveAttribute("title", full);
  }
});

test("a bank account shows three decisions and files itself under the suggested group", async ({ page }) => {
  const dialog = dialogOf(page);
  await expect(dialog.getByLabel("Nome", { exact: true })).toBeVisible();
  await expect(dialog.getByLabel(/Quanto tem nela hoje/)).toBeVisible();
  await expect(dialog.getByLabel("Fecha dia")).toHaveCount(0);
  await expect(dialog.getByText(/Entra em O que eu tenho › Bancos/)).toBeVisible();
  await expect(dialog.getByRole("combobox", { name: "Onde entra" })).toHaveCount(0);
  await dialog.getByLabel("Nome", { exact: true }).fill("Conta sem mudar");
  await dialog.getByRole("button", { name: "Criar conta" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Conta sem mudar")).toBeVisible();
});

test("a card shows the days in one row and where it enters", async ({ page }) => {
  const dialog = dialogOf(page);
  await dialog.getByRole("button", { name: "Cartão de crédito" }).click();
  await expect(dialog.getByLabel("Fecha dia")).toBeVisible();
  await expect(dialog.getByLabel("Vence dia")).toBeVisible();
  const closing = await dialog.getByLabel("Fecha dia").boundingBox();
  const due = await dialog.getByLabel("Vence dia").boundingBox();
  expect(Math.abs(closing!.y - due!.y)).toBeLessThan(2);
  await expect(dialog.getByLabel(/Quanto deve hoje/)).toBeVisible();
  await expect(dialog.getByText(/Entra em O que eu devo › Cartões/)).toBeVisible();
});

test("mudar opens the picker and the chosen parent is used", async ({ page }) => {
  const dialog = dialogOf(page);
  await dialog.getByRole("button", { name: "mudar" }).click();
  const picker = dialog.getByRole("combobox", { name: "Onde entra" });
  await expect(picker).toBeVisible();
  await expect(dialog.getByRole("button", { name: "mudar" })).toHaveCount(0);
  const options = picker.locator("option");
  const count = await options.count();
  expect(count).toBeGreaterThan(1);
  const chosen = (await options.nth(count - 1).textContent())!.trim();
  await picker.selectOption({ index: count - 1 });
  await dialog.getByLabel("Nome", { exact: true }).fill("Conta com pai");
  await dialog.getByRole("button", { name: "Criar conta" }).click();
  await expect(dialog).toBeHidden();
  await expect(accountRow(page, "Conta com pai")).toBeVisible();
  expect(chosen.length).toBeGreaterThan(0);
});
