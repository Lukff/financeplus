import { expect, test, type Page } from "@playwright/test";
import { ACCOUNT, createChecking, goTo, openLedger, openRegister, registerRow, review } from "./helpers";

// Creating a tag inside a tree from the shared tag field (no trip to the Tags screen), on the mock
// bindings: from an import review line, from a transaction edited in the register, and by keyboard.

async function newTag(page: Page, name: string, parent?: string) {
  if (parent) await page.getByRole("button", { name: `Adicionar uma subtag em ${parent}` }).click();
  else await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

/** Casa > Mercado, Casa > Aluguel and the unrelated Lazer, made on the Tags screen. */
async function seedTags(page: Page) {
  await goTo(page, "Tags");
  await newTag(page, "Casa");
  await newTag(page, "Mercado", "Casa");
  await newTag(page, "Aluguel", "Casa");
  await newTag(page, "Lazer");
}

const search = (page: Page) => page.locator(".fp-popover input");
const importRows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });

test("import review: a subtag is created inside a tree from a line and selected on it", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await seedTags(page);

  await review(page, ACCOUNT, "Nubank");
  const row = importRows(page).filter({ hasText: "EXEMPLO PEDAGIO" }).nth(0);
  await row.getByRole("button", { name: /^Mudar as tags de/ }).click();
  await row.getByRole("button", { name: "Tags", exact: true }).click();
  await search(page).fill("Padaria");

  // A new name offers both a top-level tag and one inside a tree; nothing is created yet.
  await expect(page.getByRole("option", { name: "Criar “Padaria”", exact: false })).toContainText("tag principal");
  await page.getByRole("option", { name: /^Criar dentro de uma tag/ }).click();
  await expect(page.getByTestId("tag-picker-parent-title")).toHaveText("Criar “Padaria” dentro de qual tag?");
  await search(page).fill("mercado");
  // The parent shows with its path, so two tags with the same name cannot be mistaken.
  const parent = page.getByRole("option", { name: /^Mercado/ });
  await expect(parent).toContainText("Casa");
  await parent.click();

  await expect(row.locator(".fp-chip", { hasText: "Padaria" })).toBeVisible();
  await row.getByRole("button", { name: "Pronto" }).click();

  // The tag is real: the Tags screen shows it under Mercado, with the color of the tree.
  await goTo(page, "Tags");
  await expect(page.getByRole("region", { name: "Tags", exact: true }).getByText("Padaria")).toBeVisible();
});

test("a transaction in an account: the new subtag replaces the chosen tag of the tree after confirmation", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await seedTags(page);

  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("5000");
  await page.getByLabel("Descrição").fill("Feira");
  await page.getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("option", { name: "Aluguel", exact: true }).click();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Feira")).toContainText("Aluguel");
  await page.getByRole("button", { name: "Editar o lançamento Feira" }).click();
  const dialog = page.getByRole("dialog", { name: "Editar lançamento" });
  await dialog.getByRole("button", { name: "Tags", exact: true }).click();
  await search(page).fill("Padaria");
  await page.getByRole("option", { name: /^Criar dentro de uma tag/ }).click();
  await search(page).fill("Mercado");
  await page.getByRole("option", { name: /^Mercado/ }).click();

  // Aluguel is in the same tree: nothing happens until the swap is confirmed, and the text says so.
  const confirm = page.getByTestId("tag-picker-confirm");
  await expect(confirm).toContainText("Criar “Casa > Mercado > Padaria”");
  await expect(page.getByTestId("tag-picker-swap")).toContainText("Só cabe uma tag por árvore e você já escolheu “Casa > Aluguel”");
  await expect(dialog.locator(".fp-chip", { hasText: "Aluguel" })).toBeVisible();
  await expect(dialog.locator(".fp-chip", { hasText: "Padaria" })).toHaveCount(0);

  // "Voltar" changes nothing; the confirmation does.
  await confirm.getByRole("button", { name: "Voltar" }).click();
  await expect(dialog.locator(".fp-chip", { hasText: "Aluguel" })).toBeVisible();
  await page.getByRole("option", { name: /^Mercado/ }).click();
  await page.getByRole("button", { name: "Trocar e criar" }).click();
  await expect(page.getByTestId("tag-picker-notice")).toContainText("“Casa > Aluguel” saiu");
  await expect(dialog.locator(".fp-chip", { hasText: "Padaria" })).toBeVisible();
  await expect(dialog.locator(".fp-chip", { hasText: "Aluguel" })).toHaveCount(0);

  await page.keyboard.press("Escape");
  await dialog.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog).toBeHidden();
  await expect(registerRow(page, "Feira")).toContainText(/Casa\s*[>›]\s*Mercado\s*›\s*Padaria/);
  await expect(registerRow(page, "Feira")).not.toContainText("Aluguel");
});

test("a typed path creates the missing names, a parent that exists is reused", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await seedTags(page);

  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("1000");
  await page.getByLabel("Descrição").fill("Ração");
  await page.getByRole("button", { name: "Tags", exact: true }).click();

  // Under an existing parent: one name to create.
  await search(page).fill("casa>Pets");
  const one = page.getByRole("option", { name: /^Criar “Casa > Pets”/ });
  await expect(one).toContainText("dentro de Casa");
  await expect(page.getByRole("option", { name: /^Criar dentro de uma tag/ })).toHaveCount(0);
  await one.click();
  await expect(page.getByRole("dialog", { name: "Novo lançamento" }).locator(".fp-chip", { hasText: "Pets" })).toBeVisible();

  // Missing segments are created too, and the line says how many.
  await search(page).fill("Estudos > Cursos");
  await expect(page.getByRole("option", { name: /^Criar “Estudos > Cursos”/ })).toContainText("cria 2 tags novas");
  // A path that already exists offers nothing to create.
  await search(page).fill("Casa > Mercado");
  await expect(page.getByRole("option", { name: /^Criar/ })).toHaveCount(0);
  // An unfinished path offers nothing either.
  await search(page).fill("Casa > ");
  await expect(page.getByRole("option", { name: /^Criar/ })).toHaveCount(0);
});

test("a top-level tag is still created from the same field", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await seedTags(page);

  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("1000");
  await page.getByLabel("Descrição").fill("Cinema");
  await page.getByRole("button", { name: "Tags", exact: true }).click();
  await search(page).fill("Passeios");
  await page.getByRole("option", { name: "Criar “Passeios”" }).click();
  await expect(page.getByRole("dialog", { name: "Novo lançamento" }).locator(".fp-chip", { hasText: "Passeios" })).toBeVisible();

  // The name of an existing top-level tag is not offered again, but it can still be a subtag elsewhere.
  await search(page).fill("lazer");
  await expect(page.getByRole("option", { name: /^Criar “lazer”/ })).toHaveCount(0);
  await expect(page.getByRole("option", { name: /^Criar dentro de uma tag/ })).toBeVisible();
});

test("keyboard only: type, choose the parent, confirm the swap and go back with Esc", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await seedTags(page);

  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("2000");
  await page.getByLabel("Descrição").fill("Compras");
  const opener = page.getByRole("button", { name: "Tags", exact: true });
  await opener.focus();
  await page.keyboard.press("Enter");
  await search(page).fill("Aluguel");
  await page.keyboard.press("Enter"); // picks the existing tag
  await expect(page.getByRole("dialog", { name: "Novo lançamento" }).locator(".fp-chip", { hasText: "Aluguel" })).toBeVisible();

  await search(page).fill("Hortifruti");
  await page.keyboard.press("ArrowDown"); // from the top-level line to the "inside" line
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("tag-picker-parent-title")).toBeVisible();

  // Esc goes back to the list with the typed name, not out of the dialog.
  await page.keyboard.press("Escape");
  await expect(search(page)).toHaveValue("Hortifruti");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await search(page).fill("mercado");
  await page.keyboard.press("Enter");

  // The confirmation holds the focus: Esc goes back, Enter on the button confirms.
  await expect(page.getByTestId("tag-picker-confirm")).toBeVisible();
  await expect(page.getByRole("button", { name: "Trocar e criar" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(search(page)).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("button", { name: "Trocar e criar" })).toBeFocused();
  await page.keyboard.press("Enter");

  const dialog = page.getByRole("dialog", { name: "Novo lançamento" });
  await expect(dialog.locator(".fp-chip", { hasText: "Hortifruti" })).toBeVisible();
  await expect(dialog.locator(".fp-chip", { hasText: "Aluguel" })).toHaveCount(0);
  await expect(search(page)).toBeFocused();
});
