import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

const seed = {
  accounts: [
    { name: "Nubank", opening: 500000 },
    { name: "Poupança", opening: 100000 },
    { name: "Visa", kind: "credit_card", closingDay: 10, dueDay: 17 },
  ],
  tags: [{ name: "Alimentação" }, { name: "Mercado", parent: "Alimentação" }, { name: "Lazer" }],
  entries: [
    { amount: 38000, description: "Mercado do bairro", account: "Nubank", tags: ["Mercado"], date: "2026-11-01" },
    { amount: 8500, description: "Restaurante", account: "Visa", tags: ["Alimentação"], date: "2026-11-03" },
    { amount: 4800, description: "Cinema", account: "Visa", tags: ["Lazer"], date: "2026-11-04" },
    { amount: 2000, description: "Padaria em outubro", account: "Nubank", tags: ["Alimentação"], date: "2026-10-20" },
    {
      kind: "transfer" as const,
      amount: 10000,
      description: "Guardar",
      account: "Nubank",
      to: "Poupança",
      date: "2026-11-05",
    },
  ],
};

test("Contas opens every account's entries, transfers apart from the total", async ({ page }) => {
  await openLedger(page, seed);
  await goTo(page, "Contas");
  await page.getByRole("button", { name: "Todos os lançamentos" }).click();
  await expect(page.getByRole("heading", { name: "Todos os lançamentos" })).toBeVisible();

  const rows = page.getByTestId("entries-row");
  await expect(rows.filter({ hasText: "Restaurante" })).toContainText("Visa");
  await expect(rows.filter({ hasText: "Guardar" })).toContainText("Nubank → Poupança");
  // Openings and the transfer move money between real accounts; only spending counts.
  await expect(page.getByTestId("entries-sum")).toContainText("533,00");
});

test("a report link lists the tag's spending of every account in its period", async ({ page }) => {
  await openLedger(page, seed);
  // Alimentação is the first tag the seed creates (id 1); its child Mercado counts too.
  await page.evaluate(() => (window.location.hash = "/lancamentos?tag=1&de=2026-11-01&ate=2026-11-30"));
  await expect(page.getByRole("heading", { name: "Todos os lançamentos" })).toBeVisible();
  const rows = page.getByTestId("entries-row");
  await expect(rows).toHaveCount(2);
  await expect(rows.filter({ hasText: "Mercado do bairro" })).toContainText("Nubank");
  await expect(rows.filter({ hasText: "Restaurante" })).toContainText("Visa");
  await expect(page.getByTestId("entries-sum")).toContainText("465,00");
  await expect(page.getByTestId("entries-filters")).toContainText("Alimentação");
  await page
    .getByTestId("entries-filters")
    .getByRole("button", { name: /Limpar filtros/ })
    .click();
  await expect(rows).toHaveCount(7);
});
