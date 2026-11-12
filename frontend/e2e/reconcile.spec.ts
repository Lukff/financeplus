import { expect, test, type Page } from "@playwright/test";
import { createChecking, openLedger, openRegister, pickFromRowMenu, reconcileAll, registerRow } from "./helpers";

async function spend(page: Page, digits: string, description: string) {
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** Nubank with R$ 1.000,00, then Almoço (R$ 50,00) and Café (R$ 12,50): R$ 937,50 in all. */
async function setup(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await spend(page, "5000", "Almoço");
  await spend(page, "1250", "Café");
  await openRegister(page, "Nubank");
  await expect(page.getByText("3 lançamentos")).toBeVisible();
}

const dialog = (page: Page) => page.getByRole("dialog", { name: "Conciliar Nubank" });
const mark = (page: Page, description: string) => dialog(page).getByRole("checkbox", { name: `Marcar ${description}` });

async function startSession(page: Page, digits: string) {
  await page.getByRole("button", { name: "Conciliar", exact: true }).click();
  await dialog(page).getByLabel("Saldo final do extrato").fill(digits);
  await dialog(page).getByRole("button", { name: "Continuar" }).click();
  await expect(page.getByTestId("reconcile-summary")).toBeVisible();
}

test("the state cell and the C key toggle Compensado, and the filter finds them", async ({ page }) => {
  await setup(page);

  await page.getByRole("button", { name: "Marcar como compensado: Almoço" }).click();
  await expect(page.getByRole("button", { name: "Desmarcar como compensado: Almoço" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Marcar como compensado: Café" })).toBeVisible();

  // The keyboard: C on the focused row toggles it.
  await registerRow(page, "Café").focus();
  await page.keyboard.press("c");
  await expect(page.getByRole("button", { name: "Desmarcar como compensado: Café" })).toBeVisible();
  await registerRow(page, "Almoço").focus();
  await page.keyboard.press("c");
  await expect(page.getByRole("button", { name: "Marcar como compensado: Almoço" })).toBeVisible();

  await page.getByLabel("Situação").selectOption("cleared");
  await expect(registerRow(page, "Café")).toBeVisible();
  await expect(registerRow(page, "Almoço")).toHaveCount(0);
  await expect(page.getByText("1 lançamento", { exact: true })).toBeVisible();
  await page.getByLabel("Situação").selectOption("none");
  await expect(registerRow(page, "Almoço")).toBeVisible();
  await expect(registerRow(page, "Café")).toHaveCount(0);
});

test("a full reconciliation: the difference is live and Concluir needs zero", async ({ page }) => {
  await setup(page);
  // Cleared lines start marked in the session.
  await page.getByRole("button", { name: "Marcar como compensado: Café" }).click();

  await startSession(page, "93750");
  const finish = dialog(page).getByRole("button", { name: "Concluir conciliação" });
  await expect(page.getByTestId("reconcile-statement")).toHaveText("R$ 937,50");
  await expect(mark(page, "Café")).toBeChecked();
  await expect(mark(page, "Almoço")).not.toBeChecked();
  await expect(page.getByTestId("reconcile-marked")).toHaveText("−R$ 12,50");
  await expect(page.getByTestId("reconcile-difference")).toHaveText("R$ 950,00");
  await expect(page.getByTestId("reconcile-status")).toContainText("Faltam R$ 950,00");
  await expect(finish).toBeDisabled();

  await mark(page, "Saldo inicial").check();
  await expect(page.getByTestId("reconcile-difference")).toHaveText("−R$ 50,00");
  await expect(page.getByTestId("reconcile-status")).toContainText("Passou R$ 50,00");
  await expect(finish).toBeDisabled();

  await mark(page, "Almoço").check();
  await expect(page.getByTestId("reconcile-difference")).toHaveText("R$ 0,00");
  await expect(page.getByTestId("reconcile-status")).toContainText("Tudo certo");
  await expect(finish).toBeEnabled();
  await finish.click();

  await expect(dialog(page)).toBeHidden();
  await expect(page.getByText("Conciliação concluída")).toBeVisible();
  await expect(page.getByRole("button", { name: /^Conciliado em .*: Almoço/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Conciliado em .*: Café/ })).toBeVisible();
  await page.getByLabel("Situação").selectOption("reconciled");
  await expect(page.getByText("3 lançamentos", { exact: true })).toBeVisible();

  // A second session starts from the reconciled balance: nothing is left to mark.
  await startSession(page, "93750");
  await expect(page.getByTestId("reconcile-reconciled")).toHaveText("R$ 937,50");
  await expect(page.getByTestId("reconcile-status")).toContainText("Tudo certo");
  await expect(dialog(page).getByText("Nenhum lançamento pendente")).toBeVisible();
});

test("the statement balance can be negative, and a wrong one cannot be finished", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await spend(page, "5000", "Almoço");
  await openRegister(page, "Nubank");

  await page.getByRole("button", { name: "Conciliar", exact: true }).click();
  await dialog(page).getByLabel("Saldo final do extrato").fill("5000");
  await dialog(page).getByLabel("O saldo é negativo").check();
  await dialog(page).getByRole("button", { name: "Continuar" }).click();
  await expect(page.getByTestId("reconcile-statement")).toHaveText("−R$ 50,00");
  await mark(page, "Almoço").check();
  await expect(page.getByTestId("reconcile-difference")).toHaveText("R$ 0,00");
  await mark(page, "Almoço").uncheck();
  await expect(dialog(page).getByRole("button", { name: "Concluir conciliação" })).toBeDisabled();
  await dialog(page).getByRole("button", { name: "Voltar" }).click();
  await dialog(page).getByLabel("Saldo final do extrato").fill("4000");
  await dialog(page).getByRole("button", { name: "Continuar" }).click();
  await mark(page, "Almoço").check();
  await expect(page.getByTestId("reconcile-status")).toContainText("Faltam R$ 10,00");
  await expect(dialog(page).getByRole("button", { name: "Concluir conciliação" })).toBeDisabled();
});

test("editing or deleting a reconciled entry asks for confirmation", async ({ page }) => {
  await setup(page);
  await reconcileAll(page, "93750");

  await page.getByRole("button", { name: "Editar o lançamento Almoço" }).click();
  await page.getByLabel("Quanto").fill("7000");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  const prompt = page.getByTestId("reconciled-prompt");
  await expect(prompt).toContainText("Alterar um lançamento já conciliado?");
  await prompt.getByRole("button", { name: "Voltar ao lançamento" }).click();
  await expect(prompt).toBeHidden();
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await page.getByTestId("reconciled-prompt").getByRole("button", { name: "Alterar mesmo assim" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(registerRow(page, "Almoço")).toContainText("−70,00");
  // The changed line is no longer reconciled; the untouched ones are.
  await expect(page.getByRole("button", { name: "Marcar como compensado: Almoço" })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Conciliado em .*: Café/ })).toBeVisible();

  // Deleting a reconciled line asks twice: the usual question, then the reconciled one.
  await pickFromRowMenu(page, page, "Café", "Excluir o lançamento Café");
  await page.getByRole("dialog").getByRole("button", { name: "Excluir", exact: true }).click();
  const second = page.getByRole("dialog", { name: "Excluir um lançamento já conciliado?" });
  await expect(second).toBeVisible();
  await second.getByRole("button", { name: "Cancelar" }).click();
  await expect(registerRow(page, "Café")).toBeVisible();

  await pickFromRowMenu(page, page, "Café", "Excluir o lançamento Café");
  await page.getByRole("dialog").getByRole("button", { name: "Excluir", exact: true }).click();
  await page.getByRole("dialog", { name: "Excluir um lançamento já conciliado?" }).getByRole("button", { name: "Excluir mesmo assim" }).click();
  await expect(registerRow(page, "Café")).toHaveCount(0);
});

test("toggling a reconciled line off asks first and never happens silently", async ({ page }) => {
  await setup(page);
  await reconcileAll(page, "93750");

  await page.getByRole("button", { name: /^Conciliado em .*: Café/ }).click();
  const ask = page.getByRole("dialog", { name: "Desfazer a conciliação deste lançamento?" });
  await expect(ask).toBeVisible();
  await ask.getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByRole("button", { name: /^Conciliado em .*: Café/ })).toBeVisible();

  await page.getByRole("button", { name: /^Conciliado em .*: Café/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Desfazer conciliação" }).click();
  await expect(page.getByRole("button", { name: "Marcar como compensado: Café" })).toBeVisible();
});
