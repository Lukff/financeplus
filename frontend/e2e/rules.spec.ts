import { expect, test, type Page } from "@playwright/test";
import { ACCOUNT, goTo, openLedger, openRegister, registerRow, review, pickFromRowMenu, clickRowAction } from "./helpers";

// Tagging rules (M2-S7) on the mock bindings: the Regras tab, the tags they propose in the
// import review, reordering and "Aplicar aos sem tags".

const importButton = (page: Page) => page.getByRole("button", { name: /^Importar \d+ lançamentos?$|^Importar 1 lançamento$/ });
const reviewRow = (page: Page, text: string | RegExp) => page.getByRole("row").filter({ has: page.getByRole("checkbox") }).filter({ hasText: text });
const ruleNames = (page: Page) => page.getByTestId("rules").getByTestId("rule-name");

async function openRules(page: Page) {
  await goTo(page, "Regras");
}

/** Creates a rule "the text contains `text`" that adds the tag `category` (created on the fly when new). */
async function createRule(page: Page, name: string, text: string, category: string, opts: { create?: boolean } = {}) {
  await page.getByRole("button", { name: "Nova regra" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Nova regra" });
  await dialog.getByLabel("Nome").fill(name);
  await dialog.getByLabel("Texto", { exact: true }).fill(text);
  await dialog.getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill(category);
  if (opts.create) await page.getByRole("option", { name: `Criar “${category}”` }).click();
  else await page.getByRole("option", { name: category, exact: true }).click();
  return dialog;
}

test("a rule created in the Regras tab proposes its tag in the import review", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await openRules(page);
  await expect(page.getByText("Nenhuma regra ainda")).toBeVisible();

  const dialog = await createRule(page, "Pedágio", "pedagio", "Transporte", { create: true });
  // No transaction exists yet: the live preview says so.
  await expect(dialog.getByTestId("rule-preview-count")).toHaveText("Nenhum lançamento combina.");
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(ruleNames(page)).toHaveText(["Pedágio"]);
  await expect(page.getByTestId("rules")).toContainText("o texto contém “pedagio”");

  await review(page, ACCOUNT, "Nubank");
  const tolls = reviewRow(page, "PEDAGIO");
  await expect(tolls).toHaveCount(3);
  for (const row of await tolls.all()) {
    await expect(row.getByTestId("tags")).toContainText("Transporte");
    await expect(row.getByTestId("tags-origin")).toHaveText("Regra: Pedágio");
  }
  await expect(reviewRow(page, "JOAO EXEMPLO PEREIRA").first().getByTestId("tags-none")).toHaveText("Sem tags");

  // The proposal can be changed before confirming: the first toll loses its tag.
  const first = tolls.first();
  await first.getByRole("button", { name: /^Mudar as tags de/ }).click();
  await first.getByRole("button", { name: "Tirar a tag Transporte" }).click();
  await first.getByRole("button", { name: "Pronto" }).click();
  await expect(first.getByTestId("tags-none")).toBeVisible();
  await expect(first.getByTestId("tags-origin")).toHaveText("Escolhidas");

  await importButton(page).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();
  await openRegister(page, "Nubank");
  await expect(registerRow(page, "PEDAGIO").filter({ hasText: "Transporte" })).toHaveCount(2);
});

test("rules are reordered with the buttons and the keyboard, turned off, duplicated and deleted", async ({ page }) => {
  await openLedger(page);
  await openRules(page);
  let dialog = await createRule(page, "Primeira", "alfa", "Mercado", { create: true });
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  dialog = await createRule(page, "Segunda", "beta", "Mercado");
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(ruleNames(page)).toHaveText(["Primeira", "Segunda"]);

  // Buttons.
  await pickFromRowMenu(page, page, "Primeira", "Descer a regra “Primeira”");
  await expect(ruleNames(page)).toHaveText(["Segunda", "Primeira"]);
  // The first rule has no "Subir" in its menu.
  await clickRowAction(page.getByRole("button", { name: "Mais ações: Segunda", exact: true }));
  await expect(page.getByRole("menuitem", { name: /^Subir/ })).toHaveCount(0);
  await page.keyboard.press("Escape");

  // Keyboard: Alt + arrows on the focused rule, the focus stays on it.
  const row = page.locator('[data-rule]').filter({ hasText: "Primeira" });
  await row.focus();
  await page.keyboard.press("Alt+ArrowUp");
  await expect(ruleNames(page)).toHaveText(["Primeira", "Segunda"]);
  await expect(page.locator('[data-rule]').filter({ hasText: "Primeira" })).toBeFocused();
  await expect(page.getByRole("status").filter({ hasText: "agora na posição 1" })).toBeAttached();

  // Off and on.
  await page.getByRole("switch", { name: "Regra “Segunda” ativa" }).uncheck();
  await expect(page.locator('[data-rule]').filter({ hasText: "Segunda" })).toContainText("Desativada");

  // Duplicate goes right after the original; delete asks first.
  await pickFromRowMenu(page, page, "Primeira", "Duplicar a regra “Primeira”");
  await expect(ruleNames(page)).toHaveText(["Primeira", "Primeira (cópia)", "Segunda"]);
  await pickFromRowMenu(page, page, "Primeira (cópia)", "Excluir a regra “Primeira (cópia)”");
  const confirm = page.getByRole("dialog", { name: "Excluir a regra “Primeira (cópia)”?" });
  await expect(confirm).toContainText("continuam com as tags");
  await confirm.getByRole("button", { name: "Excluir" }).click();
  await expect(ruleNames(page)).toHaveText(["Primeira", "Segunda"]);

  // Editing keeps the place.
  await page.getByRole("button", { name: "Editar a regra “Segunda”" }).click();
  const edit = page.getByRole("dialog", { name: "Editar regra" });
  await edit.getByLabel("Nome").fill("Segunda editada");
  await edit.getByRole("button", { name: "Salvar" }).click();
  await expect(ruleNames(page)).toHaveText(["Primeira", "Segunda editada"]);
});

test("Aplicar aos sem tags shows what changes and applies it at once", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await review(page, ACCOUNT, "Nubank");
  await importButton(page).click();
  await expect(page.getByRole("heading", { name: "Extrato de Nubank" })).toBeVisible();

  await openRules(page);
  const dialog = await createRule(page, "Pedágio", "PEDÁGIO", "Transporte", { create: true });
  // Accents and case do not matter: "PEDÁGIO" finds "PEDAGIO".
  await expect(dialog.getByTestId("rule-preview-count")).toHaveText("3 lançamentos combinam:");
  await expect(dialog.getByTestId("rule-preview").locator("li")).toHaveCount(3);
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await page.getByRole("button", { name: "Aplicar aos sem tags" }).click();
  const apply = page.getByRole("dialog", { name: "Aplicar as regras aos lançamentos sem tags" });
  await expect(apply.getByTestId("rules-apply-summary")).toHaveText("3 de 22 lançamentos sem tags vão mudar:");
  await expect(apply.getByTestId("rules-apply-item")).toHaveCount(3);
  await expect(apply.getByTestId("rules-apply-item").first()).toContainText("Transporte");
  await expect(apply.getByTestId("rules-apply-item").first()).toContainText("por Pedágio");
  await apply.getByRole("button", { name: "Aplicar a 3 lançamentos" }).click();
  await expect(page.getByText("3 lançamentos com tags novas")).toBeVisible();

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "PEDAGIO").filter({ hasText: "Transporte" })).toHaveCount(3);

  // Nothing is left for the rules.
  await openRules(page);
  await page.getByRole("button", { name: "Aplicar aos sem tags" }).click();
  await expect(page.getByTestId("rules-apply-none")).toBeVisible();
});

test("a rule whose tag was deleted is shown as broken and skipped", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await openRules(page);
  const dialog = await createRule(page, "Pedágio", "pedagio", "Transitória", { create: true });
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await goTo(page, "Tags");
  await clickRowAction(page.getByRole("button", { name: "Editar a tag Transitória" }));
  await page.getByRole("button", { name: "Excluir tag" }).click();
  await page.getByRole("dialog", { name: "Excluir a tag “Transitória”?" }).getByRole("button", { name: "Excluir", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await openRules(page);
  await expect(page.getByTestId("rule-broken")).toHaveText("Quebrada");
  await expect(page.getByTestId("rules")).toContainText("Algo que esta regra usa foi excluído (uma tag)");

  await review(page, ACCOUNT, "Nubank");
  await expect(reviewRow(page, "PEDAGIO").first().getByTestId("tags-none")).toBeVisible();
});
