import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger, openRegister, registerRow } from "./helpers";

/** The card of a tag group on the Tags screen. */
const groupCard = (page: Page, name: string) => page.getByRole("region", { name });

async function newTag(page: Page, group: string, name: string) {
  await groupCard(page, group).getByRole("button", { name: /Nova tag/ }).click();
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

/** Opens the quick entry as an expense with the amount and description filled in. */
async function startExpense(page: Page, digits: string, description: string) {
  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
}

async function save(page: Page) {
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function pickCategory(page: Page, name: string) {
  await page.getByRole("button", { name: "Categoria", exact: true }).click();
  await page.getByRole("option", { name, exact: true }).click();
}

test("categories and subcategories are created, applied to entries, shown and filtered with descendants", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");

  await goTo(page, "Tags");
  await newTag(page, "Categorias", "Casa");
  await newSubtag(page, "Casa", "Mercado");
  await newTag(page, "Categorias", "Lazer");
  // New top-level categories take the next free color slot; the child inherits its parent's.
  await expect(page.locator(".fp-chip--t1", { hasText: "Casa" })).toBeVisible();
  await expect(page.locator(".fp-chip--t2", { hasText: "Lazer" })).toBeVisible();
  await expect(page.locator(".fp-chip--t1", { hasText: "Mercado" })).toBeVisible();

  // An expense in the subcategory, one in the parent, one with a category created on the fly, one without.
  await startExpense(page, "5000", "Feira");
  await pickCategory(page, "Mercado");
  await save(page);
  await startExpense(page, "90000", "Aluguel");
  await pickCategory(page, "Casa");
  await save(page);
  await startExpense(page, "2500", "Cinema");
  await page.getByRole("button", { name: "Categoria", exact: true }).click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill("Passeios");
  await page.getByRole("option", { name: "Criar “Passeios”" }).click();
  await save(page);
  await startExpense(page, "1000", "Balinha");
  await save(page);

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Feira")).toContainText(/Casa\s*›\s*Mercado/);
  await expect(registerRow(page, "Aluguel")).toContainText("Casa");
  await expect(registerRow(page, "Cinema")).toContainText("Passeios");
  await expect(registerRow(page, "Balinha")).toContainText("Sem categoria");
  await expect(registerRow(page, "Feira")).not.toContainText("Sem categoria");
  await expect(page.locator(".fp-chip--empty")).toHaveCount(1);

  // The tag filter includes descendants and combines with the account.
  await page.getByRole("button", { name: "Tag", exact: true }).click();
  await page.getByRole("option", { name: "Casa", exact: true }).click();
  await expect(registerRow(page, "Feira")).toBeVisible();
  await expect(registerRow(page, "Aluguel")).toBeVisible();
  await expect(registerRow(page, "Cinema")).toHaveCount(0);
  await expect(registerRow(page, "Balinha")).toHaveCount(0);
  await expect(page.getByText("2 lançamentos", { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "Tag", exact: true }).click();
  await page.getByRole("option", { name: "Mercado", exact: true }).click();
  await expect(registerRow(page, "Feira")).toBeVisible();
  await expect(registerRow(page, "Aluguel")).toHaveCount(0);

  // Only the entries without a category.
  await page.getByRole("button", { name: "Limpar filtros" }).first().click();
  await page.getByLabel("Só sem categoria").check();
  await expect(registerRow(page, "Balinha")).toBeVisible();
  await expect(registerRow(page, "Feira")).toHaveCount(0);
  await expect(page.getByText("1 lançamento", { exact: true })).toBeVisible();
});

test("an entry opens for edit with its tags and keeps them when saved", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await newTag(page, "Categorias", "Casa");
  await page.getByRole("button", { name: "Novo grupo" }).click();
  await page.getByLabel("Nome do grupo").fill("Viagem");
  await page.getByRole("button", { name: "Criar grupo" }).click();
  await newTag(page, "Viagem", "Praia");

  await startExpense(page, "5000", "Pousada");
  await pickCategory(page, "Casa");
  await page.getByText("Mais detalhes").click();
  await page.getByRole("button", { name: "Outras tags", exact: true }).click();
  await page.getByRole("option", { name: "Praia", exact: true }).click();
  await page.keyboard.press("Escape"); // closes the list, not the dialog
  await expect(page.getByRole("dialog", { name: "Novo lançamento" })).toBeVisible();
  await save(page);

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Pousada")).toContainText("Casa");
  await expect(registerRow(page, "Pousada")).toContainText("Praia");

  await page.getByRole("button", { name: "Editar o lançamento Pousada" }).click();
  const dialog = page.getByRole("dialog", { name: "Editar lançamento" });
  await expect(dialog.locator(".fp-chip", { hasText: "Casa" })).toBeVisible();
  await expect(dialog.locator(".fp-chip", { hasText: "Praia" })).toBeVisible();
  await dialog.getByLabel("Quanto").fill("6000");
  await save(page);
  await expect(registerRow(page, "Pousada")).toContainText("Casa");
  await expect(registerRow(page, "Pousada")).toContainText("Praia");

  // Removing the category on edit clears it.
  await page.getByRole("button", { name: "Editar o lançamento Pousada" }).click();
  await page.getByRole("button", { name: "Tirar a tag Casa" }).click();
  await save(page);
  await expect(registerRow(page, "Pousada")).toContainText("Sem categoria");
  await expect(registerRow(page, "Pousada")).toContainText("Praia");

  // A transfer takes no tags: the fields disappear.
  await page.keyboard.press("t");
  await expect(page.getByRole("button", { name: "Categoria", exact: true })).toHaveCount(0);
});

test("turning a group exclusive is refused while entries have several of its tags", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await page.getByRole("button", { name: "Novo grupo" }).click();
  await page.getByLabel("Nome do grupo").fill("Viagem");
  await page.getByRole("button", { name: "Criar grupo" }).click();
  await newTag(page, "Viagem", "Ida");
  await newTag(page, "Viagem", "Volta");

  await startExpense(page, "30000", "Passagens");
  await page.getByText("Mais detalhes").click();
  await page.getByRole("button", { name: "Outras tags", exact: true }).click();
  await page.getByRole("option", { name: "Ida", exact: true }).click();
  await page.getByRole("option", { name: "Volta", exact: true }).click();
  await page.keyboard.press("Escape");
  await save(page);

  await goTo(page, "Tags");
  const toggle = page.getByRole("switch", { name: "Só uma tag por lançamento no grupo Viagem" });
  await toggle.click();
  await expect(groupCard(page, "Viagem").getByRole("alert")).toContainText("ainda há lançamentos com mais de uma tag dele (1)");
  await expect(toggle).not.toBeChecked();

  // The category group is always exclusive.
  await expect(page.getByRole("switch", { name: "Só uma tag por lançamento no grupo Categorias" })).toBeChecked();
});

test("deleting a tag in use asks to remove it from the entries; the color can be changed", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await newTag(page, "Categorias", "Lazer");
  await newTag(page, "Categorias", "Casa");
  await newSubtag(page, "Casa", "Mercado");

  await startExpense(page, "2500", "Cinema");
  await pickCategory(page, "Lazer");
  await save(page);

  await goTo(page, "Tags");
  await expect(groupCard(page, "Categorias")).toContainText("1 lançamento");

  // Changing the color of a top-level category.
  await page.getByRole("button", { name: "Editar a tag Lazer" }).click();
  await page.getByRole("radio", { name: "Cor 5" }).click();
  await page.getByRole("button", { name: "Salvar" }).click();
  await expect(page.locator(".fp-chip--t5", { hasText: "Lazer" })).toBeVisible();

  // A tag with subtags cannot be deleted.
  await page.getByRole("button", { name: "Editar a tag Casa" }).click();
  await page.getByRole("button", { name: "Excluir tag" }).click();
  await expect(page.getByRole("dialog")).toContainText("Esta tag tem subtags");
  await page.getByRole("button", { name: "Fechar" }).click();

  // A tag in use is removed from its entries on request.
  await page.getByRole("button", { name: "Editar a tag Lazer" }).click();
  await page.getByRole("button", { name: "Excluir tag" }).click();
  const dialog = page.getByRole("dialog", { name: "Excluir a tag “Lazer”?" });
  await expect(dialog).toContainText("está em 1 lançamento");
  await dialog.getByRole("button", { name: "Remover de 1 lançamento e excluir" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("button", { name: "Editar a tag Lazer" })).toHaveCount(0);

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Cinema")).toContainText("Sem categoria");
});

test("a link with the uncategorized flag opens the register already filtered", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await newTag(page, "Categorias", "Casa");
  await startExpense(page, "5000", "Feira");
  await pickCategory(page, "Casa");
  await save(page);
  await startExpense(page, "1000", "Balinha");
  await save(page);

  await openRegister(page, "Nubank");
  const hash = new URL(page.url()).hash; // #/contas/<id>
  await page.evaluate((h) => (window.location.hash = h), `${hash}?sem-categoria=1`);
  await expect(page.getByLabel("Só sem categoria")).toBeChecked();
  await expect(registerRow(page, "Balinha")).toBeVisible();
  await expect(registerRow(page, "Feira")).toHaveCount(0);
});
