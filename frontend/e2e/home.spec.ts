import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, openQuickEntry } from "./helpers";

async function spend(page: Page, digits: string, description: string, from?: string) {
  await openQuickEntry(page, "Gastei");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  if (from) await page.getByLabel("Saiu de").selectOption({ label: from });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

test("a ledger without accounts invites the user to create one", async ({ page }) => {
  await openLedger(page);
  await expect(page.getByRole("heading", { name: "Seu perfil ainda não tem contas" })).toBeVisible();

  await page.getByRole("button", { name: "Cadastrar conta" }).click();
  await expect(page).toHaveURL(/#\/contas$/);
  await expect(page.getByRole("heading", { name: "Contas", exact: true })).toBeVisible();
});

test("balances, net worth and the month so far follow the entries", async ({ page }) => {
  await openLedger(page, {
    accounts: [
      { name: "Nubank", opening: 100000 },
      { name: "Visa", kind: "credit_card", opening: 30000 },
    ],
  });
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

  await openQuickEntry(page, "Recebi");
  await page.getByLabel("Quanto").fill("200000");
  await page.getByLabel("Foi para").selectOption({ label: "Nubank" });
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByTestId("month-income")).toContainText("2.000,00");
  await expect(page.getByTestId("month-result")).toContainText("1.930,00");
  await expect(page.getByText("Sobrou")).toBeVisible();
  await expect(page.getByTestId("net-worth")).toContainText("2.630,00");
});

test("the queue strip counts what has no tags and leads to the review", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await goTo(page, "Início");
  const strip = page.getByTestId("home-queue-strip");
  await expect(strip).toHaveCount(0);

  await spend(page, "5000", "Feira");
  await spend(page, "1000", "Balinha");
  await expect(strip).toContainText("2 lançamentos estão esperando tags");

  await strip.getByRole("link", { name: "Revisar agora" }).click();
  await expect(page).toHaveURL(/#\/importar\?aba=revisar$/);
});
