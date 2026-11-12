import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger, openRegister, reconcileAll, registerRow } from "./helpers";

async function newTag(page: Page, name: string) {
  await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function newSubtag(page: Page, parent: string, name: string) {
  await page.getByRole("button", { name: `Adicionar uma subtag em ${parent}` }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function spend(page: Page, digits: string, description: string) {
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

const panel = (page: Page, name: string | RegExp) => page.getByRole("dialog", { name });
const part = (page: Page, n: number) => page.getByRole("group", { name: `Parte ${n}`, exact: true });

async function pickTag(page: Page, n: number, name: string) {
  await part(page, n).getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("option", { name, exact: true }).click();
  await page.keyboard.press("Escape");
}

/** A ledger with Nubank (R$ 1.000,00), two tags with a subtag each and a R$ 300,00 expense. */
async function setup(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await newTag(page, "Comida");
  await newSubtag(page, "Comida", "Mercado");
  await newTag(page, "Casa");
  await newSubtag(page, "Casa", "Limpeza");
  await spend(page, "30000", "Compras do mês");
  await openRegister(page, "Nubank");
}

async function openDetails(page: Page, description: string) {
  await page.getByRole("button", { name: `Ver os detalhes do lançamento ${description}` }).click();
}

test("divides a R$ 300 expense into R$ 250 groceries and R$ 50 cleaning with a live remaining indicator", async ({ page }) => {
  await setup(page);
  await openDetails(page, "Compras do mês");

  // The details list every part with its side and amount.
  const details = panel(page, "Compras do mês");
  await expect(details.getByText("Partes do lançamento")).toBeVisible();
  await expect(details.getByTestId("split-view")).toHaveCount(2);
  await expect(details.getByTestId("split-view").filter({ hasText: "Débito" })).toContainText("300,00");
  await expect(details.getByTestId("split-view").filter({ hasText: "Crédito" })).toContainText("Nubank");

  await details.getByRole("button", { name: "Dividir este gasto" }).click();
  const editor = panel(page, "Dividir o gasto");
  const remaining = editor.getByTestId("remaining");
  const save = editor.getByRole("button", { name: "Salvar alterações" });
  await expect(part(page, 3)).toBeVisible();
  await expect(remaining).toContainText("Fechado");

  // Lowering the first part leaves R$ 50 open: the indicator says so and saving is blocked.
  await part(page, 1).getByLabel("Valor").fill("25000");
  await expect(remaining).toContainText("Falta R$ 50,00 de débito para fechar");
  await expect(save).toBeDisabled();
  await pickTag(page, 1, "Mercado");

  await part(page, 2).getByLabel("Valor").fill("2000");
  await expect(remaining).toContainText("Falta R$ 30,00 de débito para fechar");
  await expect(save).toBeDisabled();
  await part(page, 2).getByLabel("Valor").fill("5000");
  await expect(remaining).toContainText("Fechado");
  await expect(save).toBeEnabled();
  await pickTag(page, 2, "Limpeza");
  await save.click();
  await expect(editor).toBeHidden();

  // The register reloads: one line showing the tags of both parts, the balance is unchanged.
  await expect(registerRow(page, "Compras do mês")).toContainText("Limpeza");
  await expect(registerRow(page, "Compras do mês").getByTestId("tags-more")).toHaveAttribute("title", /Mercado/);
  await expect(registerRow(page, "Compras do mês")).toContainText("−300,00");
  await expect(page.getByText(/Saldo/).first()).toContainText("R$ 700,00");

  await openDetails(page, "Compras do mês");
  const after = panel(page, "Compras do mês");
  await expect(after.getByTestId("split-view")).toHaveCount(3);
  const groceries = after.getByTestId("split-view").filter({ hasText: "250,00" });
  await expect(groceries).toContainText("Mercado");
  await expect(groceries).toContainText("Débito");
  const cleaning = after.getByTestId("split-view").filter({ hasText: "50,00" }).filter({ hasText: "Limpeza" });
  await expect(cleaning).toContainText("Débito");
  await expect(after.getByText(/Total de débitos: R\$\s*300,00/)).toBeVisible();
});

test("the fill-the-rest button closes the transaction", async ({ page }) => {
  await setup(page);
  await openDetails(page, "Compras do mês");
  await panel(page, "Compras do mês").getByRole("button", { name: "Dividir este gasto" }).click();
  await part(page, 1).getByLabel("Valor").fill("18000");
  await part(page, 2).getByRole("button", { name: "Usar o que falta" }).click();
  await expect(part(page, 2).getByLabel("Valor")).toHaveValue("120,00");
  await expect(page.getByTestId("remaining")).toContainText("Fechado");
});

test("an unbalanced or incomplete transaction cannot be saved", async ({ page }) => {
  await setup(page);
  await openDetails(page, "Compras do mês");
  await panel(page, "Compras do mês").getByRole("button", { name: "Editar partes" }).click();
  const editor = panel(page, "Editar as partes");
  const save = editor.getByRole("button", { name: "Salvar alterações" });
  await expect(save).toBeEnabled();

  await part(page, 1).getByLabel("Valor").fill("29000");
  await expect(editor.getByTestId("remaining")).toContainText("Falta R$ 10,00 de débito para fechar");
  await expect(save).toBeDisabled();
  await part(page, 1).getByLabel("Valor").fill("30000");
  await expect(save).toBeEnabled();

  // Fewer than two parts and a part without amount are blocked too.
  await part(page, 2).getByRole("button", { name: "Remover a parte 2" }).click();
  await expect(editor.getByText("pelo menos duas partes")).toBeVisible();
  await expect(save).toBeDisabled();
  await editor.getByRole("button", { name: "Adicionar parte" }).click();
  await expect(editor.getByText("Escolha a conta de cada parte.")).toBeVisible();
  await expect(save).toBeDisabled();
});

test("a line with more than two parts opens the details panel instead of the simple form", async ({ page }) => {
  await setup(page);
  await openDetails(page, "Compras do mês");
  await panel(page, "Compras do mês").getByRole("button", { name: "Dividir este gasto" }).click();
  await part(page, 1).getByLabel("Valor").fill("25000");
  await part(page, 2).getByLabel("Valor").fill("5000");
  await panel(page, "Dividir o gasto").getByRole("button", { name: "Salvar alterações" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await page.getByRole("button", { name: "Editar as partes do lançamento Compras do mês" }).click();
  await expect(panel(page, "Editar as partes")).toBeVisible();
  await expect(part(page, 3)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toBeHidden();

  // Clicking the row opens the details too.
  await registerRow(page, "Compras do mês").getByText("Compras do mês").click();
  await expect(panel(page, "Compras do mês").getByTestId("split-view")).toHaveCount(3);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toBeHidden();
});

test("a simple line keeps the quick entry form and also offers the details", async ({ page }) => {
  await setup(page);
  await page.getByRole("button", { name: "Editar o lançamento Compras do mês" }).click();
  await expect(page.getByRole("dialog", { name: "Editar lançamento" })).toBeVisible();
  await page.keyboard.press("Escape"); // an edit with a description counts as dirty
  await page.getByRole("button", { name: "Descartar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await registerRow(page, "Compras do mês").focus();
  await page.keyboard.press("Enter");
  await expect(panel(page, "Compras do mês")).toBeVisible();
});

test("changing reconciled parts asks for confirmation first", async ({ page }) => {
  await setup(page);
  await reconcileAll(page, "70000"); // R$ 1.000,00 minus R$ 300,00, through the real flow
  await openDetails(page, "Compras do mês");
  await expect(panel(page, "Compras do mês").getByText("Conciliado").first()).toBeVisible();
  // The reconcile flow marks the register account's split (the Nubank side), so that is the part to change.
  await panel(page, "Compras do mês").getByRole("button", { name: "Editar partes" }).click();
  const editor = panel(page, "Editar as partes");
  await part(page, 1).getByLabel("Valor").fill("20000");
  await part(page, 2).getByLabel("Valor").fill("20000");
  await editor.getByRole("button", { name: "Salvar alterações" }).click();

  const confirm = page.getByRole("dialog", { name: "Alterar partes já conciliadas?" });
  await expect(confirm).toBeVisible();
  await confirm.getByRole("button", { name: "Cancelar" }).click();
  await expect(editor).toBeVisible(); // nothing was saved

  await editor.getByRole("button", { name: "Salvar alterações" }).click();
  await page.getByRole("dialog", { name: "Alterar partes já conciliadas?" }).getByRole("button", { name: "Alterar mesmo assim" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(registerRow(page, "Compras do mês")).toContainText("−200,00");
  await expect(page.getByRole("button", { name: "Marcar como compensado: Compras do mês" })).toBeVisible();
});

test("leaving the editor with changes asks before discarding", async ({ page }) => {
  await setup(page);
  await openDetails(page, "Compras do mês");
  await panel(page, "Compras do mês").getByRole("button", { name: "Editar partes" }).click();
  await part(page, 1).getByLabel("Valor").fill("1000");
  await page.keyboard.press("Escape");
  const ask = page.getByRole("dialog", { name: "Descartar as alterações?" });
  await expect(ask).toBeVisible();
  await ask.getByRole("button", { name: "Continuar editando" }).click();
  await expect(panel(page, "Editar as partes")).toBeVisible();
  await panel(page, "Editar as partes").getByRole("button", { name: "Voltar" }).click();
  await page.getByRole("dialog", { name: "Descartar as alterações?" }).getByRole("button", { name: "Descartar" }).click();
  await expect(panel(page, "Compras do mês").getByTestId("split-view").filter({ hasText: "Débito" })).toContainText("300,00");
});
