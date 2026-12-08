import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// The list lives in a dialog opened from the Settings card ("Ver e alterar atalhos").
const editor = (page: Page) => page.getByTestId("shortcut-editor");
const card = (page: Page) => page.getByTestId("settings-shortcuts");
async function openEditor(page: Page) {
  await card(page).getByRole("button", { name: "Ver e alterar atalhos" }).click();
  await expect(editor(page)).toBeVisible();
}
const row = (page: Page, id: string) => editor(page).locator(`li[data-shortcut="${id}"]`);
const quickEntry = (page: Page) => page.getByRole("dialog", { name: /Novo lançamento|Gastei|Recebi|Transferi/ });

test.beforeEach(async ({ page }) => {
  await openLedger(page);
  await goTo(page, "Configurações");
  await openEditor(page);
});

test("a recorded key replaces the default at once, everywhere it is shown", async ({ page }) => {
  await row(page, "entry.new")
    .getByRole("button", { name: /Alterar o atalho de Novo lançamento$/ })
    .click();
  await expect(row(page, "entry.new").getByText("Pressione as teclas…")).toBeVisible();
  // Recording does not run the shortcut it records.
  await page.keyboard.press("Control+Alt+n");
  await expect(quickEntry(page)).toBeHidden();
  await expect(row(page, "entry.new").locator("kbd")).toHaveText("Ctrl Alt N");
  // Closing the list, the card counts the changed key.
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeHidden();
  await expect(card(page)).toContainText("1 alterado");

  await page.keyboard.press("n");
  await expect(quickEntry(page)).toBeHidden();
  await page.keyboard.press("Control+Alt+n");
  await expect(quickEntry(page)).toBeVisible();
  await page.keyboard.press("Escape");

  // The sidebar button and the shortcuts list follow.
  await expect(
    page
      .getByRole("button", { name: /Novo lançamento/ })
      .first()
      .locator("kbd"),
  ).toHaveText("Ctrl Alt N");
  await page.locator("body").click({ position: { x: 600, y: 5 } });
  await page.keyboard.press("?");
  await expect(page.getByRole("dialog", { name: "Atalhos do teclado" }).getByText("Ctrl Alt N")).toBeVisible();
});

test("Esc cancels the recording and keeps the key", async ({ page }) => {
  await row(page, "import")
    .getByRole("button", { name: /Alterar o atalho/ })
    .click();
  await page.keyboard.press("Escape");
  await expect(row(page, "import").locator("kbd")).toHaveText("I");
  await expect(row(page, "import").getByRole("button", { name: /Alterar o atalho/ })).toBeFocused();
});

test("a key in use asks first; Trocar leaves the other shortcut without a key", async ({ page }) => {
  await row(page, "import")
    .getByRole("button", { name: /Alterar o atalho/ })
    .click();
  await page.keyboard.press("n");
  const alert = editor(page).getByRole("alert");
  await expect(alert).toContainText("N já é de “Novo lançamento”");
  await alert.getByRole("button", { name: "Trocar" }).click();
  await expect(row(page, "import").locator("kbd")).toHaveText("N");
  await expect(row(page, "entry.new")).toContainText("Sem tecla");

  // Padrão puts one back, Restaurar todos puts every key back.
  await row(page, "import")
    .getByRole("button", { name: /Voltar .* ao padrão/ })
    .click();
  await expect(row(page, "import").locator("kbd")).toHaveText("I");
  await editor(page).getByRole("button", { name: "Restaurar todos" }).click();
  await expect(row(page, "entry.new").locator("kbd")).toHaveText("N");
  await expect(editor(page).getByRole("button", { name: "Restaurar todos" })).toBeHidden();
});

test("the shortcuts list key is fixed and cannot be taken", async ({ page }) => {
  await expect(row(page, "help")).toContainText("Fixo");
  await expect(row(page, "help").getByRole("button", { name: /Alterar/ })).toHaveCount(0);
  await row(page, "import")
    .getByRole("button", { name: /Alterar o atalho/ })
    .click();
  await page.keyboard.press("Shift+?");
  await expect(editor(page).getByRole("alert")).toContainText("é da lista de atalhos");
});

test("the chosen keys are kept in the perfil", async ({ page }) => {
  await row(page, "import")
    .getByRole("button", { name: /Alterar o atalho/ })
    .click();
  await page.keyboard.press("Control+Alt+i");
  await expect(row(page, "import").locator("kbd")).toHaveText("Ctrl Alt I");
  await page.reload();
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await goTo(page, "Configurações");
  await openEditor(page);
  await expect(row(page, "import").locator("kbd")).toHaveText("Ctrl Alt I");
});
