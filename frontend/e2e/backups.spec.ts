import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

async function openBackups(page: import("@playwright/test").Page) {
  await openLedger(page);
  await goTo(page, "Configurações");
  await expect(page.getByRole("heading", { name: "Cópias de segurança deste livro" })).toBeVisible();
}

const item = (page: import("@playwright/test").Page, text: string | RegExp) =>
  page.getByTestId("backup-item").filter({ hasText: text });

test("the backups are listed newest first with their labels, size and details", async ({ page }) => {
  await openBackups(page);
  const items = page.getByTestId("backup-item");
  await expect(items.first()).toContainText("Antes de receber da pasta");
  for (const label of [
    "Antes de desfazer uma importação",
    "Antes de receber da pasta",
    "Versão deste computador deixada de lado",
    "Versão da pasta deixada de lado",
    "Antes de restaurar",
    "Antes de atualizar o livro",
  ]) {
    await expect(items.filter({ hasText: label }).first()).toBeVisible();
  }
  await expect(items.first()).toContainText("180 KB");
  await expect(items.first()).toContainText("42 movimentações, a última em 20/10/2026");
  await expect(item(page, "Versão da pasta deixada de lado")).toContainText("Cópia protegida por frase-senha");
  // An unreadable backup is shown as such and cannot be restored.
  const unreadable = item(page, "Antes de restaurar");
  await expect(unreadable).toContainText("não pôde ser lida");
  await expect(unreadable.getByRole("button", { name: "Restaurar" })).toHaveCount(0);
});

test("restoring asks for confirmation naming the date, keeps the current state as a copy and changes the data", async ({
  page,
}) => {
  await openBackups(page);
  await item(page, "Antes de desfazer uma importação").getByRole("button", { name: "Restaurar" }).click();
  const dialog = page.getByRole("dialog", { name: "Restaurar esta cópia?" });
  await expect(dialog).toContainText("O livro voltará a ser como estava em");
  await expect(dialog).toContainText("o estado atual deste livro é guardado como cópia de segurança");
  await dialog.getByRole("button", { name: "Restaurar" }).click();

  await expect(
    page
      .getByRole("status")
      .filter({ hasText: "Livro restaurado. O estado anterior ficou guardado como cópia de segurança." }),
  ).toBeVisible();
  await expect(
    page.getByRole("status").filter({ hasText: "vale a partir da próxima vez que o livro for aberto" }),
  ).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toContainText(
    "Pessoal (cópia de 2026-10-20)",
  );
  // The state that was replaced is now listed.
  await expect(page.getByTestId("backup-item").first()).toContainText("Antes de restaurar");
});

test("cancelling the confirmation restores nothing", async ({ page }) => {
  await openBackups(page);
  await item(page, "Antes de receber da pasta").first().getByRole("button", { name: "Restaurar" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toContainText("Pessoal");
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).not.toContainText("cópia de");
});

test("another livro's backup and a newer one are refused with the reason", async ({ page }) => {
  await openBackups(page);
  const others = page.getByTestId("backup-item").filter({ hasText: "Antes de receber da pasta" });
  // The sample list has two more before-pull backups: one of another livro, one from a newer app.
  await others.nth(1).getByRole("button", { name: "Restaurar" }).click();
  let dialog = page.getByRole("dialog", { name: "Restaurar esta cópia?" });
  await dialog.getByRole("button", { name: "Restaurar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Esta cópia é de outro livro e não pode ser restaurada aqui.");
  await dialog.getByRole("button", { name: "Cancelar" }).click();

  await others.nth(2).getByRole("button", { name: "Restaurar" }).click();
  dialog = page.getByRole("dialog", { name: "Restaurar esta cópia?" });
  await dialog.getByRole("button", { name: "Restaurar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("criado por uma versão mais nova do FinancePlus");
});

test("a backup of the folder's version needs its frase-senha", async ({ page }) => {
  await openBackups(page);
  await item(page, "Versão da pasta deixada de lado").getByRole("button", { name: "Restaurar" }).click();
  const dialog = page.getByRole("dialog", { name: "Restaurar esta cópia?" });
  await expect(dialog.getByRole("button", { name: "Restaurar" })).toBeDisabled();
  await dialog.getByLabel("Frase-senha", { exact: true }).fill("frase errada 000");
  await dialog.getByRole("button", { name: "Restaurar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Essa não é a frase-senha");
  await dialog.getByLabel("Frase-senha", { exact: true }).fill("frase de teste 123");
  await dialog.getByRole("button", { name: "Restaurar" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "Livro restaurado" })).toBeVisible();
});
