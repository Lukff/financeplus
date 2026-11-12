import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger } from "./helpers";

// The mock backend reads "today" from window.__mockToday: the dates are the same every day.
const TODAY = "2026-04-20";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

async function spendOn(page: Page, digits: string, description: string, date: string) {
  await goTo(page, "Início");
  await page.getByRole("button", { name: /^Gastei/ }).click();
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await page.getByRole("button", { name: "Outra data" }).click();
  await page.getByLabel("Escolha a data").fill(date);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function setup(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "1000000");
  for (const date of ["2026-01-12", "2026-02-12", "2026-03-12", "2026-04-12"]) await spendOn(page, "3990", "Streaming Exemplo", date);
  // Something that does not repeat.
  await spendOn(page, "1500", "Café", "2026-03-20");
  await goTo(page, "Agendados");
  await page.getByRole("tab", { name: /^Sugestões/ }).click();
}

test("a charge that repeats every month is suggested, with how many times it happened", async ({ page }) => {
  await setup(page);
  const rows = page.getByTestId("suggestion-row");
  await expect(rows).toHaveCount(1);
  const row = rows.first();
  await expect(row).toContainText("Streaming Exemplo");
  await expect(row).toContainText("todo dia 12");
  await expect(row).toContainText("4 ocorrências");
  await expect(row).toContainText("Próxima prevista: 12/05/2026");
  await expect(row).toContainText("R$ 39,90");
  await expect(page.getByRole("tab", { name: "Sugestões (1)" })).toBeVisible();
});

test("an ignored suggestion goes to the ignored list and can be brought back", async ({ page }) => {
  await setup(page);
  await page.getByRole("button", { name: "Ignorar a sugestão Streaming Exemplo" }).click();
  await expect(page.getByText("Sugestão ignorada.")).toBeVisible();
  await expect(page.getByTestId("suggestion-row")).toHaveCount(0);
  await expect(page.getByText("Não achei nada que se repita e ainda não esteja agendado.")).toBeVisible();
  await expect(page.getByTestId("dismissed")).toContainText("Streaming Exemplo");

  await page.getByRole("button", { name: "Trazer de volta a sugestão Streaming Exemplo" }).click();
  await expect(page.getByTestId("suggestion-row")).toHaveCount(1);
});

test("creating the schedule from a suggestion fills the form and links the old charges", async ({ page }) => {
  await setup(page);
  await page.getByRole("button", { name: "Criar agendamento: Streaming Exemplo" }).click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await expect(dialog.getByLabel("Nome", { exact: true })).toHaveValue("Streaming Exemplo");
  await expect(dialog.getByLabel("Valor", { exact: true })).toHaveValue("39,90");
  await expect(dialog.getByTestId("sched-preview").getByRole("listitem").first()).toContainText("ter 12/05");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("Agendamento criado. 4 lançamentos antigos foram ligados a ele.")).toBeVisible();

  // The suggestion is gone and nothing in the register changed.
  await expect(page.getByTestId("suggestion-row")).toHaveCount(0);
  await page.getByRole("tab", { name: "Contas fixas" }).click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Streaming Exemplo" })).toContainText("todo dia 12");
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: "Streaming Exemplo" })).toHaveCount(4);
});
