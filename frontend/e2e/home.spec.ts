import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger, registerRow } from "./helpers";

async function createCard(page: Page, name: string, owedDigits: string) {
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Nova conta" }).first().click();
  await page.getByRole("button", { name: "Cartão de crédito" }).click();
  await page.getByLabel("Nome da conta").fill(name);
  await page.getByLabel(/Quanto você deve nela hoje/).fill(owedDigits);
  await page.getByRole("button", { name: "Criar conta" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function spend(page: Page, digits: string, description: string, from?: string) {
  await page.getByRole("button", { name: /^Gastei/ }).click();
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  if (from) await page.getByLabel("Saiu de").selectOption({ label: from });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

test("a ledger without accounts invites the user to create one", async ({ page }) => {
  await openLedger(page);
  await expect(page.getByRole("heading", { name: "Seu livro ainda não tem contas" })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Gastei/ })).toHaveCount(0);

  await page.getByRole("button", { name: "Cadastrar conta" }).click();
  await expect(page).toHaveURL(/#\/contas$/);
  await expect(page.getByRole("heading", { name: "Contas", exact: true })).toBeVisible();
});

test("balances, net worth and the month so far follow the entries", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await createCard(page, "Visa", "30000");
  await goTo(page, "Início");

  await expect(page.getByRole("link", { name: "Abrir o extrato de Nubank" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Abrir o extrato de Visa" })).toBeVisible();
  await expect(page.getByText("Tenho R$ 1.000,00")).toBeVisible();
  await expect(page.getByText("Devo R$ 300,00")).toBeVisible();
  await expect(page.getByTestId("net-worth")).toContainText("700,00");
  await expect(page.getByTestId("month-income")).toContainText("0,00");

  await spend(page, "5000", "Almoço", "Nubank");
  await spend(page, "2000", "Cinema", "Visa");

  // Assets 950,00, owed 320,00: net worth 630,00. Spent 70,00 this month.
  await expect(page.getByTestId("net-worth")).toContainText("630,00");
  await expect(page.getByTestId("month-expenses")).toContainText("70,00");
  await expect(page.getByTestId("month-income")).toContainText("0,00");
  await expect(page.getByTestId("month-result")).toContainText("70,00");
  await expect(page.getByText("Faltou")).toBeVisible();

  await page.getByRole("button", { name: /^Recebi/ }).click();
  await page.getByLabel("Quanto").fill("200000");
  await page.getByLabel("Foi para").selectOption({ label: "Nubank" });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByTestId("month-income")).toContainText("2.000,00");
  await expect(page.getByTestId("month-result")).toContainText("1.930,00");
  await expect(page.getByText("Sobrou")).toBeVisible();
  await expect(page.getByTestId("net-worth")).toContainText("2.630,00");
});

test("the uncategorized card links to the register filtered by what is missing a category", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Início");
  const card = page.getByTestId("uncategorized-card");
  await expect(card).toContainText("Tudo categorizado");

  await spend(page, "5000", "Feira");
  await spend(page, "1000", "Balinha");
  await expect(card).toContainText("2 lançamentos sem categoria");

  await card.getByRole("link", { name: /Ver 2 em Nubank/ }).click();
  await expect(page).toHaveURL(/#\/contas\/\d+\?sem-categoria=1$/);
  await expect(page.getByLabel("Só sem categoria")).toBeChecked();
  await expect(registerRow(page, "Balinha")).toBeVisible();
});
