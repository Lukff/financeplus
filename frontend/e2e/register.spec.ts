import { expect, test } from "@playwright/test";
import { goTo, openLedger, openRegister, pickFromRowMenu, registerRow, openFilters } from "./helpers";

test("an expense shows in the register with the running balance, newest first", async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    entries: [
      { amount: 5000, description: "Almoço" },
      { amount: 1250, description: "Café" },
    ],
  });

  await openRegister(page, "Nubank");
  const rows = page.getByRole("row");
  // header + saldo inicial + 2 entries; newest (Café) first
  await expect(rows.nth(1)).toContainText("Café");
  await expect(rows.nth(1)).toContainText("−12,50");
  await expect(rows.nth(1)).toContainText("937,50");
  await expect(rows.nth(2)).toContainText("Almoço");
  await expect(rows.nth(2)).toContainText("−50,00");
  await expect(rows.nth(2)).toContainText("950,00");
  await expect(rows.nth(3)).toContainText("1.000,00");
  await expect(page.getByText("3 lançamentos")).toBeVisible();
  await expect(page.getByTestId("register-balance")).toContainText("R$ 937,50");
});

test("filters narrow the list by text and by amount", async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    entries: [
      { amount: 5000, description: "Almoço" },
      { amount: 1250, description: "Café" },
    ],
  });
  await openRegister(page, "Nubank");

  await page.getByLabel("Buscar").fill("almo");
  await expect(registerRow(page, "Almoço")).toBeVisible();
  await expect(registerRow(page, "Café")).toHaveCount(0);
  await expect(page.getByText("1 lançamento", { exact: true })).toBeVisible();

  await page.getByLabel("Buscar").fill("nada disso");
  await expect(page.getByText("Nada encontrado")).toBeVisible();
  await page.getByRole("button", { name: "Limpar filtros" }).first().click();
  await expect(registerRow(page, "Café")).toBeVisible();

  await openFilters(page);
  await page.getByLabel("Valor mínimo").fill("2000");
  await expect(registerRow(page, "Almoço")).toBeVisible();
  await expect(registerRow(page, "Café")).toHaveCount(0);
});

test("edit changes the entry and the balance; delete asks first and moves it back", async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    entries: [{ amount: 5000, description: "Almoço" }],
  });
  await openRegister(page, "Nubank");

  await page.getByRole("button", { name: "Editar o lançamento Almoço" }).click();
  const dialog = page.getByRole("dialog", { name: "Editar lançamento" });
  await expect(dialog).toBeVisible();
  await expect(page.getByLabel("Quanto")).toHaveValue("50,00");
  await expect(page.getByLabel("Descrição")).toHaveValue("Almoço");
  await expect(page.getByLabel("Saiu de")).toContainText("Nubank");
  await page.getByLabel("Quanto").fill("7000");
  await page.getByLabel("Descrição").fill("Almoço longo");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog).toBeHidden();

  await expect(registerRow(page, "Almoço longo")).toContainText("−70,00");
  await expect(registerRow(page, "Almoço longo")).toContainText("930,00");

  await pickFromRowMenu(page, page, "Almoço longo", "Excluir o lançamento Almoço longo");
  await expect(page.getByRole("dialog", { name: /Excluir o lançamento/ })).toBeVisible();
  await page.getByRole("button", { name: "Cancelar" }).click();
  await expect(registerRow(page, "Almoço longo")).toBeVisible();

  await pickFromRowMenu(page, page, "Almoço longo", "Excluir o lançamento Almoço longo");
  await page.getByRole("dialog").getByRole("button", { name: "Excluir" }).click();
  await expect(registerRow(page, "Almoço longo")).toHaveCount(0);
  await expect(page.getByTestId("register-balance")).toContainText("R$ 1.000,00");
});

test("a new entry from the register starts with its account", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }, { name: "Inter" }] });
  await openRegister(page, "Inter");

  await page.locator("header").getByRole("button", { name: "Novo lançamento" }).click();
  await expect(page.getByLabel("Saiu de")).toContainText("Inter");
  await page.getByLabel("Quanto").fill("300");
  await page.getByLabel("Descrição").fill("Bala");
  await page.getByRole("button", { name: /^Salvar/ }).click();

  await expect(registerRow(page, "Bala")).toContainText("−3,00");
  await goTo(page, "Contas");
  await expect(page.locator("li.fp-acc").filter({ hasText: "Inter" })).toContainText("−R$ 3,00");
});

test("an empty register invites the first entry", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Inter" }] });
  await openRegister(page, "Inter");
  await expect(page.getByText("Nenhum lançamento nesta conta")).toBeVisible();
});

test("a register with 10,000 entries renders a window of rows and loads more on scroll", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await page.evaluate(async () => {
    const { AccountService, EntryService } = (window as unknown as { __mocks: typeof import("../src/mocks/services") })
      .__mocks;
    const accounts = await AccountService.List();
    const bank = accounts.find((a: { name: string }) => a.name === "Nubank");
    for (let i = 0; i < 10_000; i++) {
      const day = String((i % 28) + 1).padStart(2, "0");
      await EntryService.Create({
        kind: "expense",
        amount: 100,
        fromId: bank.id,
        toId: 0,
        date: `2025-01-${day}`,
        time: "",
        description: `Compra ${i}`,
        notes: "",
      });
    }
  });
  await openRegister(page, "Nubank");
  await expect(page.getByText("10.001 lançamentos")).toBeVisible();
  expect(await page.getByRole("row").count()).toBeLessThan(80);

  await page
    .getByRole("rowgroup", { name: /Lançamentos de Nubank/ })
    .evaluate((el) => (el.scrollTop = el.scrollHeight));
  // The oldest entry (rows only exist once their page was fetched) is "Compra 0", 01/01/2025.
  await expect(page.getByRole("cell", { name: "Compra 0", exact: true })).toBeVisible();
  expect(await page.getByRole("row").count()).toBeLessThan(80);
});

test("a link with a period opens the register already filtered by it", async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    entries: [
      { amount: 5000, description: "Almoço", date: "2026-03-10" },
      { amount: 1250, description: "Café", date: "2026-04-10" },
    ],
  });
  await openRegister(page, "Nubank");
  const id = await page.evaluate(() => window.location.hash.match(/contas\/(\d+)/)![1]);
  await page.evaluate((acc) => (window.location.hash = `/contas/${acc}?de=2026-04-01&ate=2026-04-30`), id);
  await expect(page.getByLabel("De", { exact: true })).toHaveValue("01/04/2026");
  await expect(page.getByText("Café")).toBeVisible();
  await expect(page.getByText("Almoço")).toHaveCount(0);
});
