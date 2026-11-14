import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, openRegister, registerRow, openFilters, clickRowAction, pickFromRowMenu } from "./helpers";

/** The list of tags on the Tags screen. */
const tagList = (page: Page) => page.getByRole("region", { name: "Tags", exact: true });

async function newTag(page: Page, name: string) {
  await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function newSubtag(page: Page, parent: string, name: string) {
  await pickFromRowMenu(page, page, parent, `Adicionar uma subtag em ${parent}`);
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

/** Opens the tags field of the quick entry. */
async function openTags(page: Page) {
  await page.getByRole("button", { name: "Tags", exact: true }).click();
}

/** Picks tags in the open list, one after the other (the list stays open). */
async function pickTags(page: Page, ...names: string[]) {
  for (const name of names) await page.getByRole("option", { name, exact: true }).click();
}

test("tags and subtags are created, applied to entries, shown and filtered with descendants", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });

  await goTo(page, "Tags");
  // The Tags screen has no groups or categories.
  await expect(page.getByRole("heading", { name: "Nenhuma tag ainda" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Novo grupo" })).toHaveCount(0);
  await expect(page.getByText(/categoria/i)).toHaveCount(0);
  await newTag(page, "Casa");
  await expect(tagList(page)).toContainText("Casa");
  await expect(page.getByRole("switch")).toHaveCount(0);
  await newSubtag(page, "Casa", "Mercado");
  await newTag(page, "Lazer");
  // New top-level tags take the next free color slot; the child inherits its parent's.
  await expect(page.locator(".fp-chip--t1", { hasText: "Casa" })).toBeVisible();
  await expect(page.locator(".fp-chip--t2", { hasText: "Lazer" })).toBeVisible();
  await expect(page.locator(".fp-chip--t1", { hasText: "Mercado" })).toBeVisible();

  // An expense in the subtag, one in the parent, one with a tag created on the fly, one without.
  await startExpense(page, "5000", "Feira");
  await openTags(page);
  await pickTags(page, "Mercado");
  await page.keyboard.press("Escape");
  await save(page);
  await startExpense(page, "90000", "Aluguel");
  await openTags(page);
  await pickTags(page, "Casa");
  await page.keyboard.press("Escape");
  await save(page);
  await startExpense(page, "2500", "Cinema");
  await openTags(page);
  await page.getByRole("combobox", { name: "Procurar tag" }).fill("Passeios");
  await page.getByRole("option", { name: "Criar “Passeios”" }).click();
  await page.keyboard.press("Escape");
  await save(page);
  await startExpense(page, "1000", "Balinha");
  await save(page);

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Feira")).toContainText(/Casa\s*›\s*Mercado/);
  await expect(registerRow(page, "Aluguel")).toContainText("Casa");
  await expect(registerRow(page, "Cinema")).toContainText("Passeios");
  await expect(registerRow(page, "Balinha")).toContainText("Sem tags");
  await expect(registerRow(page, "Feira")).not.toContainText("Sem tags");
  await expect(page.locator(".fp-chip--empty")).toHaveCount(1);

  // The tag filter includes descendants and combines with the account.
  await openFilters(page);
  await page.getByRole("button", { name: "Tag", exact: true }).click();
  await page.getByRole("option", { name: "Casa", exact: true }).click();
  await expect(registerRow(page, "Feira")).toBeVisible();
  await expect(registerRow(page, "Aluguel")).toBeVisible();
  await expect(registerRow(page, "Cinema")).toHaveCount(0);
  await expect(registerRow(page, "Balinha")).toHaveCount(0);
  await expect(page.getByText("2 lançamentos", { exact: true })).toBeVisible();

  await openFilters(page);
  await page.getByRole("button", { name: "Tag", exact: true }).click();
  await page.getByRole("option", { name: "Mercado", exact: true }).click();
  await expect(registerRow(page, "Feira")).toBeVisible();
  await expect(registerRow(page, "Aluguel")).toHaveCount(0);

  // Only the entries without tags.
  await page.getByRole("button", { name: "Limpar filtros" }).first().click();
  await openFilters(page);
  await page.getByRole("switch", { name: "Só sem tags" }).check();
  await expect(registerRow(page, "Balinha")).toBeVisible();
  await expect(registerRow(page, "Feira")).toHaveCount(0);
  await expect(page.getByText("1 lançamento", { exact: true })).toBeVisible();
  await page.keyboard.press("Escape"); // closes the "Filtros" panel over the list

  // Editing an entry: one Tags field, tags are created on the fly and combine as separate trees.
  await page.getByRole("button", { name: "Editar o lançamento Balinha" }).click();
  const dialog = page.getByRole("dialog", { name: "Editar lançamento" });
  await expect(dialog.getByRole("button", { name: "Categoria", exact: true })).toHaveCount(0);
  await expect(dialog.getByRole("button", { name: "Outras tags", exact: true })).toHaveCount(0);
  const tags = dialog.getByRole("button", { name: "Tags", exact: true });
  await tags.click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill("Viagem");
  await page.getByRole("option", { name: "Criar “Viagem”" }).click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill("Fim de semana");
  await page.getByRole("option", { name: "Criar “Fim de semana”" }).click();
  await page.keyboard.press("Escape");
  // Each created tag is a tree of its own, so a third one combines too.
  await tags.click();
  await page.getByRole("combobox", { name: "Procurar tag" }).fill("Compras");
  await page.getByRole("option", { name: "Criar “Compras”" }).click();
  await page.keyboard.press("Escape");
  await dialog.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await page.getByRole("button", { name: "Limpar filtros" }).first().click();
  const edited = registerRow(page, "Balinha");
  await expect(edited).toContainText("Compras"); // the first of the three, in alphabetical order
  await expect(edited.getByTestId("tags-more")).toHaveText("+2");
  await expect(edited.getByTestId("tags-more")).toHaveAttribute("title", /Fim de semana/);
  await expect(edited.getByTestId("tags-more")).toHaveAttribute("title", /Viagem/);
});

test("a second tag of a tree already chosen is blocked in the picker, tags of other trees combine", async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    tags: [{ name: "Casa" }, { name: "Mercado", parent: "Casa" }, { name: "Aluguel", parent: "Casa" }, { name: "Viagem" }, { name: "Trabalho" }],
  });

  await startExpense(page, "5000", "Pousada");
  await openTags(page);
  await pickTags(page, "Mercado");

  // The rest of the Casa tree (parent and sibling) is blocked, with a hint; other trees are not.
  const casa = page.getByRole("option", { name: /^Casa/ });
  const aluguel = page.getByRole("option", { name: /^Aluguel/ });
  await expect(casa).toHaveAttribute("aria-disabled", "true");
  await expect(aluguel).toHaveAttribute("aria-disabled", "true");
  await expect(aluguel).toContainText("mesma árvore de Mercado");
  await expect(page.getByRole("option", { name: "Viagem", exact: true })).not.toHaveAttribute("aria-disabled", "true");

  await aluguel.click({ force: true }); // aria-disabled: Playwright would wait for it to be enabled
  await expect(page.getByTestId("tag-picker-notice")).toContainText("Só uma tag por árvore: já tem “Casa > Mercado”");
  await expect(page.getByRole("dialog", { name: "Novo lançamento" }).locator(".fp-chip", { hasText: "Aluguel" })).toHaveCount(0);

  // Tags of different trees combine.
  await pickTags(page, "Viagem", "Trabalho");
  await page.keyboard.press("Escape");
  const dialog = page.getByRole("dialog", { name: "Novo lançamento" });
  for (const name of ["Mercado", "Viagem", "Trabalho"]) await expect(dialog.locator(".fp-chip", { hasText: name })).toBeVisible();
  await save(page);

  // A transaction with several tags shows the first one and "+N"; the full list is in the tooltip.
  await openRegister(page, "Nubank");
  const row = registerRow(page, "Pousada");
  await expect(row).toContainText(/Casa\s*›\s*Mercado/);
  const more = row.getByTestId("tags-more");
  await expect(more).toHaveText("+2");
  await expect(more).toHaveAttribute("title", /Viagem/);
  await expect(more).toHaveAttribute("title", /Trabalho/);
  await expect(row).not.toContainText("Sem tags");

  // Taking the tag off frees its tree again.
  await page.getByRole("button", { name: "Editar o lançamento Pousada" }).click();
  await page.getByRole("button", { name: "Tirar a tag Mercado" }).click();
  await openTags(page);
  await pickTags(page, "Aluguel");
  await page.keyboard.press("Escape");
  await save(page);
  await expect(registerRow(page, "Pousada")).toContainText(/Casa\s*›\s*Aluguel/);
  await expect(registerRow(page, "Pousada")).not.toContainText("Mercado");
});

test("an entry opens for edit with its tags and keeps them when saved", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await goTo(page, "Tags");
  await newTag(page, "Casa");
  await newTag(page, "Praia");

  await startExpense(page, "5000", "Pousada");
  await openTags(page);
  await pickTags(page, "Casa", "Praia");
  await page.keyboard.press("Escape"); // closes the list, not the dialog
  await expect(page.getByRole("dialog", { name: "Novo lançamento" })).toBeVisible();
  await save(page);

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Pousada")).toContainText("Casa");
  await expect(registerRow(page, "Pousada").getByTestId("tags-more")).toHaveAttribute("title", /Praia/);

  await page.getByRole("button", { name: "Editar o lançamento Pousada" }).click();
  const dialog = page.getByRole("dialog", { name: "Editar lançamento" });
  await expect(dialog.locator(".fp-chip", { hasText: "Casa" })).toBeVisible();
  await expect(dialog.locator(".fp-chip", { hasText: "Praia" })).toBeVisible();
  await dialog.getByLabel("Quanto").fill("6000");
  await save(page);
  await expect(registerRow(page, "Pousada")).toContainText("Casa");
  await expect(registerRow(page, "Pousada").getByTestId("tags-more")).toHaveAttribute("title", /Praia/);

  // Removing a tag on edit clears it; removing the last one leaves the entry without tags.
  await page.getByRole("button", { name: "Editar o lançamento Pousada" }).click();
  await page.getByRole("button", { name: "Tirar a tag Casa" }).click();
  await save(page);
  await expect(registerRow(page, "Pousada")).not.toContainText("Casa");
  await expect(registerRow(page, "Pousada")).toContainText("Praia");
  await page.getByRole("button", { name: "Editar o lançamento Pousada" }).click();
  await page.getByRole("button", { name: "Tirar a tag Praia" }).click();
  await save(page);
  await expect(registerRow(page, "Pousada")).toContainText("Sem tags");

  // A transfer takes no tags: the field disappears.
  await page.keyboard.press("t");
  await expect(page.getByRole("button", { name: "Tags", exact: true })).toHaveCount(0);
});

test("moving a tag into a tree is refused while a transaction would get two tags of that tree", async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    tags: [{ name: "Casa" }, { name: "Viagem" }, { name: "Praia" }],
    entries: [{ amount: 5000, description: "Pousada", tags: ["Casa", "Praia"] }],
  });

  await goTo(page, "Tags");
  await clickRowAction(page.getByRole("button", { name: "Editar a tag Praia" }));
  await page.getByLabel("Dentro de").selectOption({ label: "Casa" });
  await page.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toContainText("1 lançamentos ficariam com duas tags da mesma árvore");

  // Into a tree no transaction mixes with it works.
  await page.getByLabel("Dentro de").selectOption({ label: "Viagem" });
  await page.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(tagList(page).locator("li li", { hasText: "Praia" })).toBeVisible();
});

test("deleting a tag in use asks to remove it from the entries; the color can be changed", async ({ page }) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    tags: [{ name: "Lazer" }, { name: "Casa" }, { name: "Mercado", parent: "Casa" }],
    entries: [{ amount: 2500, description: "Cinema", tags: ["Lazer"] }],
  });

  await goTo(page, "Tags");
  await expect(tagList(page)).toContainText("1 lançamento");

  // Changing the color of a top-level tag.
  await clickRowAction(page.getByRole("button", { name: "Editar a tag Lazer" }));
  await page.getByRole("radio", { name: "Cor 5" }).click();
  await page.getByRole("button", { name: "Salvar" }).click();
  await expect(page.locator(".fp-chip--t5", { hasText: "Lazer" })).toBeVisible();

  // A tag with subtags cannot be deleted.
  await clickRowAction(page.getByRole("button", { name: "Editar a tag Casa" }));
  await page.getByRole("button", { name: "Excluir tag" }).click();
  await expect(page.getByRole("dialog")).toContainText("Esta tag tem subtags");
  await page.getByRole("button", { name: "Fechar" }).click();

  // A tag in use is removed from its entries on request.
  await clickRowAction(page.getByRole("button", { name: "Editar a tag Lazer" }));
  await page.getByRole("button", { name: "Excluir tag" }).click();
  const dialog = page.getByRole("dialog", { name: "Excluir a tag “Lazer”?" });
  await expect(dialog).toContainText("está em 1 lançamento");
  await dialog.getByRole("button", { name: "Remover de 1 lançamento e excluir" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("button", { name: "Editar a tag Lazer" })).toHaveCount(0);

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Cinema")).toContainText("Sem tags");
});

test("a link with the untagged flag opens the register already filtered", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  await goTo(page, "Tags");
  await newTag(page, "Casa");
  await startExpense(page, "5000", "Feira");
  await openTags(page);
  await pickTags(page, "Casa");
  await page.keyboard.press("Escape");
  await save(page);
  await startExpense(page, "1000", "Balinha");
  await save(page);

  await openRegister(page, "Nubank");
  const hash = new URL(page.url()).hash; // #/contas/<id>
  await page.evaluate((h) => (window.location.hash = h), `${hash}?sem-tags=1`);
  await expect(page.getByRole("button", { name: "Tirar o filtro Só sem tags" })).toBeVisible();
  await expect(registerRow(page, "Balinha")).toBeVisible();
  await expect(registerRow(page, "Feira")).toHaveCount(0);
});
