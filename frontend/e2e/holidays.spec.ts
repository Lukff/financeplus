import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    (window as unknown as { __mockToday: string }).__mockToday = "2026-04-05";
  });
});

async function openHolidays(page: import("@playwright/test").Page) {
  await openLedger(page);
  await goTo(page, "Configurações");
  await expect(page.getByTestId("holidays")).toBeVisible();
}

test("the national holidays of the year are listed, read-only, with Carnival as a setting", async ({ page }) => {
  await openHolidays(page);
  const box = page.getByTestId("holidays");
  await expect(page.getByTestId("holidays-year")).toHaveText("2026");
  await expect(box.getByTestId("holiday-row").filter({ hasText: "Natal" })).toContainText("25/12/2026");
  await expect(box.getByTestId("holiday-row").filter({ hasText: "Sexta-feira Santa" })).toContainText("03/04/2026");
  await expect(box.getByTestId("holiday-row").filter({ hasText: "Corpus Christi" })).toContainText("04/06/2026");
  // National ones cannot be removed.
  await expect(box.getByRole("button", { name: /^Remover o feriado/ })).toHaveCount(0);

  // Carnival is a point facultative until the setting is on.
  const carnival = box.getByTestId("holiday-row").filter({ hasText: "Segunda-feira de Carnaval" });
  await expect(carnival).toContainText("ponto facultativo, não conta");
  await box.getByLabel("Tratar a segunda e a terça de Carnaval como feriado").check();
  await expect(carnival).toContainText("conta como feriado");

  await box.getByRole("button", { name: "Próximo ano" }).click();
  await expect(page.getByTestId("holidays-year")).toHaveText("2027");
  await expect(box.getByTestId("holiday-row").filter({ hasText: "Sexta-feira Santa" })).toContainText("26/03/2027");
});

test("the user adds a yearly and a one-off holiday, duplicates are refused, and they can be removed", async ({ page }) => {
  await openHolidays(page);
  const box = page.getByTestId("holidays");

  await box.getByLabel("Data", { exact: true }).fill("2026-03-19");
  await box.getByLabel("Nome", { exact: true }).fill("São José");
  await box.getByRole("button", { name: "Acrescentar" }).click();
  await expect(page.getByText("Feriado acrescentado.")).toBeVisible();
  const yearly = box.getByTestId("holiday-row").filter({ hasText: "São José" });
  await expect(yearly).toContainText("todo ano");

  // It repeats in other years.
  await box.getByRole("button", { name: "Próximo ano" }).click();
  await expect(box.getByTestId("holiday-row").filter({ hasText: "São José" })).toContainText("19/03/2027");
  await box.getByRole("button", { name: "Ano anterior" }).click();

  // The same day again is refused with a plain message.
  await box.getByLabel("Data", { exact: true }).fill("2026-03-19");
  await box.getByLabel("Nome", { exact: true }).fill("Outro nome");
  await box.getByRole("button", { name: "Acrescentar" }).click();
  await expect(box.getByRole("alert")).toContainText("Esse feriado já está na lista.");

  // A one-off holds only in its own year.
  await box.getByLabel("Data", { exact: true }).fill("2026-06-24");
  await box.getByLabel("Nome", { exact: true }).fill("Aniversário da cidade");
  await box.getByLabel("Repete todo ano nessa data").uncheck();
  await box.getByRole("button", { name: "Acrescentar" }).click();
  await expect(box.getByTestId("holiday-row").filter({ hasText: "Aniversário da cidade" })).toBeVisible();
  await box.getByRole("button", { name: "Próximo ano" }).click();
  await expect(box.getByTestId("holiday-row").filter({ hasText: "Aniversário da cidade" })).toHaveCount(0);
  await box.getByRole("button", { name: "Ano anterior" }).click();

  await box.getByRole("button", { name: "Remover o feriado Aniversário da cidade" }).click();
  await expect(box.getByTestId("holiday-row").filter({ hasText: "Aniversário da cidade" })).toHaveCount(0);
});
