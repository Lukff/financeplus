import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, openRegister, registerRow, openFilters } from "./helpers";

const dialog = (page: Page) => page.getByRole("dialog");

/** Opens the quick entry as an expense with the amount and description, ready for the payee. */
async function startExpense(page: Page, digits: string, description: string) {
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await dialog(page).getByText("Mais detalhes").click();
}

async function save(page: Page) {
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog(page)).toBeHidden();
}

/** An expense whose payee is typed; creates it on the fly when it does not exist yet. */
async function spendTo(page: Page, digits: string, description: string, payee: string) {
  await startExpense(page, digits, description);
  const field = dialog(page).getByRole("combobox", { name: "Favorecido" });
  await field.fill(payee);
  await save(page);
}

async function newPayee(page: Page, name: string) {
  await page.getByRole("button", { name: "Novo favorecido" }).first().click();
  await page.getByLabel("Nome do favorecido").fill(name);
  await page.getByRole("button", { name: "Criar favorecido" }).click();
  await expect(dialog(page)).toBeHidden();
}

/** The row of a payee on the Payees screen. */
const payeeRow = (page: Page, name: string) => page.getByRole("row").filter({ hasText: name });

test("a payee is created on the fly, reused by a differently written name, and shown in the register", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });

  await startExpense(page, "4200", "Almoço");
  const field = dialog(page).getByRole("combobox", { name: "Favorecido" });
  await field.fill("Restaurante Sabor");
  await expect(page.getByRole("option", { name: "Criar “Restaurante Sabor”" })).toBeVisible();
  await page.getByRole("option", { name: "Criar “Restaurante Sabor”" }).click();
  await expect(field).toHaveValue("Restaurante Sabor");
  await save(page);

  // The same payee typed without accent or case is offered, not created again.
  await startExpense(page, "3000", "Jantar");
  await dialog(page).getByRole("combobox", { name: "Favorecido" }).fill("RESTAURANTE");
  await expect(page.getByRole("option", { name: "Restaurante Sabor" })).toBeVisible();
  await expect(page.getByRole("option", { name: /^Criar/ })).toHaveCount(1); // only "RESTAURANTE" as a new name
  await page.getByRole("option", { name: "Restaurante Sabor" }).click();
  await save(page);

  await spendTo(page, "800", "Pão", "Padaria");

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Almoço")).toContainText("Restaurante Sabor");
  await expect(registerRow(page, "Jantar")).toContainText("Restaurante Sabor");
  await expect(registerRow(page, "Pão")).toContainText("Padaria");

  await goTo(page, "Favorecidos");
  await expect(page.getByRole("tab", { name: "Favorecidos", selected: true })).toBeVisible(); // the register rows match the payee name too
  await expect(payeeRow(page, "Restaurante Sabor")).toContainText("2 lançamentos");
  await expect(payeeRow(page, "Padaria")).toContainText("1 lançamento");
  await expect(page.getByRole("row")).toHaveCount(3); // header + 2 payees: nothing was duplicated
});

test("the payee shows in the details panel and can be changed or cleared there and in the edit form", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await spendTo(page, "4200", "Almoço", "Restaurante Sabor");
  await openRegister(page, "Nubank");

  await registerRow(page, "Almoço").click();
  await expect(page.getByTestId("txd-payee")).toHaveText("Restaurante Sabor");
  await page.getByRole("button", { name: "Editar partes" }).click();
  const field = dialog(page).getByRole("combobox", { name: "Favorecido" });
  await expect(field).toHaveValue("Restaurante Sabor");
  await field.fill("Cantina Nova");
  await page.getByRole("option", { name: "Criar “Cantina Nova”" }).click();
  await page.getByRole("button", { name: "Salvar alterações" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(registerRow(page, "Almoço")).toContainText("Cantina Nova");

  // The simple edit form clears it.
  await page.getByRole("button", { name: "Editar o lançamento Almoço" }).click();
  const edit = dialog(page).getByRole("combobox", { name: "Favorecido" });
  await expect(edit).toHaveValue("Cantina Nova");
  await edit.fill("");
  await save(page);
  await expect(registerRow(page, "Almoço")).not.toContainText("Cantina Nova");
});

test("the register filters by payee and its text filter ignores case and accents", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await spendTo(page, "4200", "ALMOÇO executivo", "Restaurante Sabor");
  await spendTo(page, "800", "Pão", "Padaria");
  await spendTo(page, "1500", "Lanche", "Padaria");
  await openRegister(page, "Nubank");

  await openFilters(page);
  const filter = page.getByRole("combobox", { name: "Favorecido" });
  await filter.fill("padar");
  await page.getByRole("option", { name: "Padaria" }).click();
  await expect(registerRow(page, "Pão")).toBeVisible();
  await expect(registerRow(page, "Lanche")).toBeVisible();
  await expect(registerRow(page, "ALMOÇO")).toHaveCount(0);
  await expect(page.getByText("2 lançamentos", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "Limpar filtros" }).first().click();
  await expect(registerRow(page, "ALMOÇO")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Tirar o filtro Favorecido/ })).toHaveCount(0);
  await openFilters(page);
  await expect(filter).toHaveValue("");

  await page.getByLabel("Buscar").fill("almoco");
  await expect(registerRow(page, "ALMOÇO")).toBeVisible();
  await expect(registerRow(page, "Pão")).toHaveCount(0);
  await page.getByLabel("Buscar").fill("PAO");
  await expect(registerRow(page, "Pão")).toBeVisible();
  await expect(registerRow(page, "ALMOÇO")).toHaveCount(0);
});

test("two payees are merged after a confirmation that shows the counts", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await spendTo(page, "800", "Pão", "Padaria");
  await spendTo(page, "900", "Bolo", "Padaria");
  await spendTo(page, "1500", "Lanche", "Padaria Central");
  await goTo(page, "Favorecidos");

  await page.getByRole("button", { name: "Unir o favorecido Padaria com outro" }).click();
  const merge = dialog(page);
  await expect(merge.getByRole("button", { name: "Unir", exact: true })).toBeDisabled();
  await merge.getByLabel("Unir com").selectOption({ label: "Padaria Central" });
  await expect(page.getByTestId("merge-summary")).toContainText("2 lançamentos");
  await expect(page.getByTestId("merge-summary")).toContainText("“Padaria Central” ficará com 3 lançamentos");
  await merge.getByRole("button", { name: "Unir", exact: true }).click();
  await expect(merge).toBeHidden();

  await expect(payeeRow(page, "Padaria Central")).toContainText("3 lançamentos");
  await expect(page.getByRole("row")).toHaveCount(2); // header + the survivor
  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Pão")).toContainText("Padaria Central");
  await expect(registerRow(page, "Bolo")).toContainText("Padaria Central");
});

test("rename refuses a taken name; delete is refused while in use and works once unused", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await spendTo(page, "800", "Pão", "Padaria");
  await goTo(page, "Favorecidos");
  await newPayee(page, "Sem uso");
  await newPayee(page, "Mercado");

  // A name that only differs by case and accent is taken.
  await page.getByRole("button", { name: "Renomear o favorecido Sem uso" }).click();
  await page.getByLabel("Nome do favorecido").fill("PADARIA");
  await page.getByRole("button", { name: "Salvar" }).click();
  await expect(dialog(page).getByText("Já existe um favorecido com esse nome.")).toBeVisible();
  await page.getByLabel("Nome do favorecido").fill("Feira  Livre");
  await page.getByRole("button", { name: "Salvar" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(payeeRow(page, "Feira Livre")).toBeVisible();

  // In use: the dialog explains and nothing is removed.
  await page.getByRole("button", { name: "Excluir o favorecido Padaria" }).click();
  await expect(dialog(page)).toContainText("está em 1 lançamento, então não dá para excluí-lo");
  await expect(dialog(page).getByRole("button", { name: "Excluir", exact: true })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toBeHidden();
  await expect(payeeRow(page, "Padaria")).toBeVisible();

  // Unused: deleted after confirming.
  await page.getByRole("button", { name: "Excluir o favorecido Mercado" }).click();
  await dialog(page).getByRole("button", { name: "Excluir", exact: true }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(payeeRow(page, "Mercado")).toHaveCount(0);
  await expect(payeeRow(page, "Padaria")).toBeVisible();
});
