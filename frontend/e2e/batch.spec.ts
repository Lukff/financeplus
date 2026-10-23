import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger, openRegister, reconcileAll, registerRow } from "./helpers";

const dialog = (page: Page) => page.getByRole("dialog");
const bar = (page: Page) => page.getByRole("region", { name: "Seleção de lançamentos" });

async function spend(page: Page, digits: string, description: string) {
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog(page)).toBeHidden();
}

async function newTag(page: Page, name: string) {
  await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(dialog(page)).toBeHidden();
}

/** Nubank with R$ 1.000,00 and five expenses, newest first: Padaria, Uber, Mercado, Café, Almoço. */
async function setup(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await newTag(page, "Casa");
  await newTag(page, "Lazer");
  await spend(page, "5000", "Almoço");
  await spend(page, "1250", "Café");
  await spend(page, "20000", "Mercado");
  await spend(page, "3000", "Uber");
  await spend(page, "800", "Padaria");
  await openRegister(page, "Nubank");
  await expect(page.getByText("6 lançamentos")).toBeVisible();
}

const check = (page: Page, description: string) => page.getByRole("checkbox", { name: `Selecionar o lançamento ${description}` });

test("click, shift-click range and ctrl-click select rows and keep a live total", async ({ page }) => {
  await setup(page);
  await expect(bar(page)).toBeHidden();

  await check(page, "Padaria").click();
  await expect(bar(page)).toContainText("1 selecionado");
  await expect(page.getByTestId("batch-total")).toContainText("−R$ 8,00");

  await check(page, "Mercado").click({ modifiers: ["Shift"] });
  await expect(page.getByTestId("batch-count")).toHaveText("3 selecionados");
  await expect(page.getByTestId("batch-total")).toContainText("−R$ 238,00");
  await expect(registerRow(page, "Uber")).toHaveAttribute("aria-selected", "true");

  // Once something is selected a plain click on a row toggles it instead of opening the details.
  await registerRow(page, "Uber").click();
  await expect(page.getByTestId("batch-count")).toHaveText("2 selecionados");
  await expect(page.getByTestId("batch-total")).toContainText("−R$ 208,00");
  await expect(dialog(page)).toBeHidden();

  await registerRow(page, "Café").click({ modifiers: ["Control"] });
  await expect(page.getByTestId("batch-total")).toContainText("−R$ 220,50");

  await bar(page).getByRole("button", { name: "Limpar seleção" }).click();
  await expect(bar(page)).toBeHidden();
  // With nothing selected a click opens the details again.
  await registerRow(page, "Uber").click();
  await expect(dialog(page)).toBeVisible();
});

test("select all filtered covers rows that are not loaded, and filters clear the selection", async ({ page }) => {
  await setup(page);
  await bar(page).waitFor({ state: "hidden" });

  await page.getByRole("checkbox", { name: "Selecionar todos os lançamentos filtrados" }).click();
  await expect(page.getByTestId("batch-count")).toHaveText("6 selecionados");
  // 1.000,00 opening − 8 − 30 − 200 − 12,50 − 50
  await expect(page.getByTestId("batch-total")).toContainText("R$ 699,50");
  await expect(bar(page).getByRole("button", { name: /Selecionar todos os/ })).toHaveCount(0);

  await check(page, "Padaria").click();
  await expect(page.getByTestId("batch-count")).toHaveText("5 selecionados");
  await expect(page.getByTestId("batch-total")).toContainText("R$ 707,50");
  await bar(page).getByRole("button", { name: "Selecionar todos os 6" }).click();
  await expect(page.getByTestId("batch-count")).toHaveText("6 selecionados");

  // Changing a filter drops the selection.
  await page.getByLabel("Buscar").fill("uber");
  await expect(bar(page)).toBeHidden();
  await expect(registerRow(page, "Uber")).toBeVisible();

  // Only the filtered rows are selected by "select all".
  await page.getByRole("checkbox", { name: "Selecionar todos os lançamentos filtrados" }).click();
  await expect(page.getByTestId("batch-count")).toHaveText("1 selecionado");
  await expect(page.getByTestId("batch-total")).toContainText("−R$ 30,00");
});

test("keyboard: space selects, shift+arrow extends, Esc clears, Delete asks to delete", async ({ page }) => {
  await setup(page);
  await registerRow(page, "Padaria").focus();
  await page.keyboard.press(" ");
  await expect(page.getByTestId("batch-count")).toHaveText("1 selecionado");
  await page.keyboard.press("Shift+ArrowDown");
  await page.keyboard.press("Shift+ArrowDown");
  await expect(page.getByTestId("batch-count")).toHaveText("3 selecionados");
  await expect(registerRow(page, "Mercado")).toBeFocused();
  await expect(page.getByTestId("batch-total")).toContainText("−R$ 238,00");

  await page.keyboard.press("Delete");
  await expect(dialog(page)).toContainText("Excluir 3 lançamentos?");
  await page.getByRole("button", { name: "Cancelar" }).click();
  await expect(registerRow(page, "Mercado")).toBeFocused();

  await page.keyboard.press("Escape");
  await expect(bar(page)).toBeHidden();

  await page.keyboard.press("Control+a");
  await expect(page.getByTestId("batch-count")).toHaveText("6 selecionados");
});

test("batch tagging adds tags to all selected rows and clears the selection", async ({ page }) => {
  await setup(page);
  await check(page, "Padaria").click();
  await check(page, "Mercado").click({ modifiers: ["Shift"] });
  await bar(page).getByRole("button", { name: "Editar" }).click();

  const edit = dialog(page);
  await expect(edit).toContainText("Editar 3 lançamentos");
  await expect(edit.getByRole("button", { name: "Aplicar a 3" })).toBeDisabled();
  await expect(edit).toContainText("Preencha algum campo");

  await edit.getByRole("button", { name: "Adicionar tags", exact: true }).click();
  await page.getByRole("option", { name: "Casa", exact: true }).click();
  await edit.getByLabel("Descrição").fill("Compras da semana");
  await expect(edit.getByRole("region", { name: "O que vai mudar" })).toContainText("Adicionar tags: Casa");
  await expect(edit.getByRole("region", { name: "O que vai mudar" })).toContainText("Descrição: Compras da semana");
  await edit.getByRole("button", { name: "Aplicar a 3" }).click();

  await expect(dialog(page)).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "3 lançamentos atualizados" })).toBeVisible();
  await expect(bar(page)).toBeHidden();
  const rows = registerRow(page, "Compras da semana");
  await expect(rows).toHaveCount(3);
  for (let i = 0; i < 3; i++) await expect(rows.nth(i)).toContainText("Casa");
  // The untouched rows keep their text and stay untagged; balances do not change.
  await expect(registerRow(page, "Café")).toContainText("Sem tags");
  await expect(page.getByText(/Saldo/).first()).toContainText("R$ 699,50");
});

test("batch delete shows the count and total, then removes the rows and recalculates the balance", async ({ page }) => {
  await setup(page);
  await check(page, "Padaria").click();
  await check(page, "Uber").click({ modifiers: ["Control"] });
  await bar(page).getByRole("button", { name: "Excluir" }).click();

  const confirm = dialog(page);
  await expect(confirm).toContainText("Excluir 2 lançamentos?");
  await expect(page.getByTestId("batch-delete-count")).toHaveText("2");
  await expect(page.getByTestId("batch-delete-total")).toContainText("−R$ 38,00");

  await confirm.getByRole("button", { name: "Cancelar" }).click();
  await expect(registerRow(page, "Padaria")).toBeVisible();
  await expect(bar(page)).toContainText("2 selecionados");

  await bar(page).getByRole("button", { name: "Excluir" }).click();
  await dialog(page).getByRole("button", { name: "Excluir 2" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "2 lançamentos excluídos" })).toBeVisible();
  await expect(registerRow(page, "Padaria")).toHaveCount(0);
  await expect(registerRow(page, "Uber")).toHaveCount(0);
  await expect(page.getByText("4 lançamentos")).toBeVisible();
  await expect(page.getByText(/Saldo/).first()).toContainText("R$ 737,50");
  await expect(bar(page)).toBeHidden();
});

test("a batch that cannot apply to every row is refused as a whole, naming the rows", async ({ page }) => {
  await setup(page);
  await createChecking(page, "Carteira", "5000");
  await page.keyboard.press("t");
  await page.getByLabel("Quanto").fill("10000");
  await page.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await page.getByLabel("Foi para").selectOption({ label: "Carteira" });
  await page.getByLabel("Descrição").fill("Dinheiro vivo");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog(page)).toBeHidden();
  await openRegister(page, "Nubank");

  await check(page, "Dinheiro vivo").click();
  await check(page, "Padaria").click();
  await bar(page).getByRole("button", { name: "Editar" }).click();

  const edit = dialog(page);
  await edit.getByRole("button", { name: "Adicionar tags", exact: true }).click();
  await page.getByRole("option", { name: "Lazer", exact: true }).click();
  await edit.getByLabel("Descrição").fill("Mudou");
  await edit.getByRole("button", { name: "Aplicar a 2" }).click();

  const alert = edit.getByRole("alert");
  await expect(alert).toContainText("Nada foi alterado");
  await expect(alert).toContainText("Transferências não aceitam tags: 1");
  await expect(alert).toContainText("Dinheiro vivo");
  // All or nothing: the padaria was not renamed either.
  await edit.getByRole("button", { name: "Tirar da seleção" }).click();
  await expect(alert).toBeHidden();
  await expect(edit).toContainText("Editar 1 lançamento");
  await edit.getByRole("button", { name: /^Aplicar a 1/ }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(registerRow(page, "Mudou")).toContainText("Lazer");
  await expect(registerRow(page, "Dinheiro vivo")).toBeVisible();
  await expect(registerRow(page, "Dinheiro vivo")).not.toContainText("Lazer");
});

test("changing the other account to a different kind of account is refused and nothing changes", async ({ page }) => {
  await setup(page);
  await createChecking(page, "Carteira", "5000");
  await openRegister(page, "Nubank");

  await check(page, "Padaria").click();
  await check(page, "Uber").click({ modifiers: ["Control"] });
  await bar(page).getByRole("button", { name: "Editar" }).click();
  const edit = dialog(page);
  const wallet = (await edit.getByLabel("Outra conta").locator("option", { hasText: "Carteira" }).textContent()) ?? "";
  await edit.getByLabel("Outra conta").selectOption({ label: wallet });
  await edit.getByRole("button", { name: "Aplicar a 2" }).click();
  // Expenses cannot become a transfer through a batch.
  await expect(edit.getByRole("alert")).toContainText("tipo diferente da nova: 2");
  await expect(edit.getByRole("alert")).toContainText("Padaria");
  await expect(edit.getByRole("alert")).toContainText("Uber");
  await edit.getByRole("button", { name: "Cancelar" }).click();
  await expect(registerRow(page, "Padaria")).toBeVisible();
});

test("a reconciled line asks for an explicit confirmation before a batch delete", async ({ page }) => {
  await setup(page);
  await reconcileAll(page, "69950"); // R$ 1.000,00 minus the five expenses, through the real flow
  await check(page, "Almoço").click();
  await check(page, "Café").click();
  await bar(page).getByRole("button", { name: "Excluir" }).click();
  await dialog(page).getByRole("button", { name: "Excluir 2" }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("conciliadas");
  await expect(dialog(page).getByRole("button", { name: "Excluir 2" })).toBeDisabled();
  await dialog(page).getByLabel(/Sei que isso mexe/).check();
  await dialog(page).getByRole("button", { name: "Excluir 2" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(registerRow(page, "Almoço")).toHaveCount(0);
});

test("with 10,000 entries, select all filtered totals every row and one batch edit applies to all", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await page.evaluate(async () => {
    const { AccountService, EntryService } = await import("/src/mocks/services.ts");
    const accounts = await AccountService.List();
    const bank = accounts.find((a: { name: string }) => a.name === "Nubank");
    for (let i = 0; i < 10_000; i++) {
      const day = String((i % 28) + 1).padStart(2, "0");
      await EntryService.Create({
        kind: "expense", amount: 100, fromId: bank.id, toId: 0, date: `2025-01-${day}`, time: "", description: `Compra ${i}`, notes: "",
      });
    }
  });
  await openRegister(page, "Nubank");
  await expect(page.getByText("10.001 lançamentos")).toBeVisible();

  // A range from the newest "Compra" to the oldest one spans pages that were never loaded.
  await page.getByRole("checkbox", { name: /^Selecionar o lançamento Compra/ }).first().click();
  await page.getByRole("region", { name: /Lançamentos de Nubank/ }).evaluate((el) => (el.scrollTop = el.scrollHeight));
  await expect(page.getByRole("cell", { name: "Compra 0", exact: true })).toBeVisible();
  await page.getByRole("checkbox", { name: "Selecionar o lançamento Compra 0" }).click({ modifiers: ["Shift"] });
  await expect(page.getByTestId("batch-count")).toHaveText("10.000 selecionados");
  // 10.000 × 1,00 (the opening balance is not in the range)
  await expect(page.getByTestId("batch-total")).toContainText("−R$ 10.000,00");

  await bar(page).getByRole("button", { name: "Editar" }).click();
  await dialog(page).getByLabel("Descrição").fill("Em lote");
  await dialog(page).getByRole("button", { name: "Aplicar a 10.000" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "10.000 lançamentos atualizados" })).toBeVisible();
  await page.getByLabel("Buscar").fill("em lote");
  await expect(page.getByText("10.000 lançamentos", { exact: true })).toBeVisible();

  // Select all filtered asks the backend for every id and its total.
  await page.getByRole("checkbox", { name: "Selecionar todos os lançamentos filtrados" }).click();
  await expect(page.getByTestId("batch-count")).toHaveText("10.000 selecionados");
  await expect(page.getByTestId("batch-total")).toContainText("−R$ 10.000,00");
});

test("a tag of a tree a row already has is refused as a whole; swapping it (remove plus add) works", async ({ page }) => {
  await setup(page);
  await goTo(page, "Tags");
  await page.getByRole("button", { name: "Adicionar uma subtag em Casa" }).click();
  await page.getByLabel("Nome da tag").fill("Mercado");
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(dialog(page)).toBeHidden();
  await openRegister(page, "Nubank");

  // Padaria gets Casa first (a different tree from Lazer).
  await check(page, "Padaria").click();
  await bar(page).getByRole("button", { name: "Editar" }).click();
  await dialog(page).getByRole("button", { name: "Adicionar tags", exact: true }).click();
  await page.getByRole("option", { name: "Casa", exact: true }).click();
  await dialog(page).getByRole("button", { name: /^Aplicar a 1/ }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(registerRow(page, "Padaria")).toContainText("Casa");

  // Adding another tag of the Casa tree to Padaria and Uber is refused for Padaria, nothing changes.
  await check(page, "Padaria").click();
  await check(page, "Uber").click();
  await bar(page).getByRole("button", { name: "Editar" }).click();
  const edit = dialog(page);
  await edit.getByRole("button", { name: "Adicionar tags", exact: true }).click();
  await page.getByRole("option", { name: "Mercado", exact: true }).click();
  await edit.getByLabel("Descrição").fill("Mudou");
  await edit.getByRole("button", { name: "Aplicar a 2" }).click();
  await expect(edit.getByRole("alert")).toContainText("Lançamentos que já têm outra tag da mesma árvore");
  await expect(edit.getByRole("alert")).toContainText("Padaria");

  // Swapping: take Casa off and put Mercado on in the same edit (Uber has neither: the remove is a no-op).
  await edit.getByRole("button", { name: "Tirar tags", exact: true }).click();
  await page.getByRole("option", { name: "Casa", exact: true }).click();
  await edit.getByRole("button", { name: "Aplicar a 2" }).click();
  await expect(dialog(page)).toBeHidden();
  await expect(registerRow(page, "Mudou")).toHaveCount(2);
  for (let i = 0; i < 2; i++) await expect(registerRow(page, "Mudou").nth(i)).toContainText("Mercado");
});
