import { expect, test, type Page } from "@playwright/test";
import { switchLedger } from "./helpers";

const PASS = "frase de teste 123";

async function pickAndAdd(page: Page, folder: string) {
  await page.goto("/");
  await page.evaluate((f) => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = f), folder);
  await page.getByRole("button", { name: "Outras formas de adicionar um perfil" }).click();
  await page.getByRole("menuitem", { name: "Adicionar de uma pasta de sincronização" }).click();
}

const nav = (page: Page) => page.getByRole("navigation", { name: "Navegação principal" });

test("adding a perfil from a sync folder asks for the senha, adds it and opens it", async ({ page }) => {
  await pickAndAdd(page, "/nuvem/perfil");
  const dialog = page.getByRole("dialog", { name: "Adicionar o perfil da pasta" });

  await dialog.getByLabel("Senha do perfil", { exact: true }).fill("frase errada 000");
  await dialog.getByRole("button", { name: "Adicionar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Essa não é a senha da cópia que está na pasta");

  await dialog.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Adicionar" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Perfil “Perfil da pasta” adicionado." })).toBeVisible();
  await expect(nav(page)).toBeVisible();
  await expect(nav(page)).toContainText("Perfil da pasta");
});

test("an unencrypted folder copy is added without asking for any password", async ({ page }) => {
  await pickAndAdd(page, "/nuvem/sem-senha");
  await expect(page.getByRole("status").filter({ hasText: "Perfil “Perfil da pasta” adicionado." })).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(nav(page)).toContainText("Perfil da pasta");
});

test("a perfil that is already here is not added again and can be opened", async ({ page }) => {
  await pickAndAdd(page, "/nuvem/ja-aqui");
  const toast = page.getByRole("alert").filter({ hasText: "O perfil “Família” já está neste computador." });
  await expect(toast).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0); // no senha was asked
  await toast.getByRole("button", { name: "Abrir o perfil" }).click();
  await expect(nav(page)).toContainText("Família");
});

const refusals: [string, RegExp][] = [
  ["/nuvem/vazia", /Não há um perfil nesta pasta/],
  ["/nuvem/varios", /cópias de mais de um perfil/],
  ["/nuvem/dentro-dos-dados", /dentro da pasta onde este computador guarda os perfis/],
];
test("an empty folder, one with several perfis and one inside the data folder are refused before asking for anything", async ({
  page,
}) => {
  for (const [folder, message] of refusals) {
    await pickAndAdd(page, folder);
    await expect(page.getByRole("alert").filter({ hasText: message }), folder).toBeVisible();
    await expect(page.getByRole("dialog"), folder).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Abrir o perfil Pessoal" }), folder).toBeVisible();
  }
});

test("an incomplete file and a newer app version are explained in the dialog and nothing is added", async ({
  page,
}) => {
  await pickAndAdd(page, "/nuvem/incompleto");
  const dialog = page.getByRole("dialog", { name: "Adicionar o perfil da pasta" });
  await dialog.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Adicionar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("ainda não chegou inteiro");
  await dialog.getByRole("button", { name: "Cancelar" }).click();

  await page.evaluate(
    () => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/nuvem/versao-nova"),
  );
  await page.getByRole("button", { name: "Outras formas de adicionar um perfil" }).click();
  await page.getByRole("menuitem", { name: "Adicionar de uma pasta de sincronização" }).click();
  const second = page.getByRole("dialog", { name: "Adicionar o perfil da pasta" });
  await second.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await second.getByRole("button", { name: "Adicionar" }).click();
  await expect(second.getByRole("alert")).toContainText("salva por um FinancePlus mais novo");
  await second.getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByRole("button", { name: /Abrir o perfil Perfil da pasta/ })).toHaveCount(0);
});

test("cancelling the folder dialog changes nothing", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Outras formas de adicionar um perfil" }).click();
  await page.getByRole("menuitem", { name: "Adicionar de uma pasta de sincronização" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("with no perfil the only visible action is creating one; the sync folder stays in the menu", async ({ page }) => {
  await page.goto("/");
  for (const name of ["Pessoal", "Família"]) {
    await page.getByRole("button", { name: `Mais ações: ${name}` }).click();
    await page.getByRole("menuitem", { name: `Excluir o perfil ${name}` }).click();
    const dialog = page.getByRole("dialog", { name: new RegExp(name) });
    await dialog.getByLabel("Para confirmar, digite o nome do perfil").fill(name);
    await dialog.getByRole("button", { name: "Excluir perfil" }).click();
    await expect(page.getByRole("button", { name: `Abrir o perfil ${name}` })).toHaveCount(0);
  }

  await expect(page.getByRole("heading", { name: "Nenhum perfil ainda" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Novo perfil" })).toHaveCount(1);
  await expect(page.getByRole("button", { name: "Adicionar de uma pasta de sincronização" })).toHaveCount(0);

  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/nuvem/sem-senha"));
  await page.getByRole("button", { name: "Outras formas de adicionar um perfil" }).click();
  await page.getByRole("menuitem", { name: "Adicionar de uma pasta de sincronização" }).click();
  await expect(nav(page)).toContainText("Perfil da pasta");
});

test("a name already used here gets a number", async ({ page }) => {
  await pickAndAdd(page, "/nuvem/perfil");
  let dialog = page.getByRole("dialog", { name: "Adicionar o perfil da pasta" });
  await dialog.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Adicionar" }).click();
  await expect(nav(page)).toContainText("Perfil da pasta");
  await switchLedger(page);
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/nuvem/perfil"));
  await page.getByRole("button", { name: "Outras formas de adicionar um perfil" }).click();
  await page.getByRole("menuitem", { name: "Adicionar de uma pasta de sincronização" }).click();
  dialog = page.getByRole("dialog", { name: "Adicionar o perfil da pasta" });
  await dialog.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Adicionar" }).click();
  await expect(nav(page)).toContainText("Perfil da pasta (2)");
});

test("a folder with a deleted perfil's copy offers to bring it back from the sync screen", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await page.evaluate(
    () => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/sync/perfil-excluido"),
  );
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();

  const offer = page.getByRole("dialog", { name: "Essa pasta guarda um perfil que não está neste computador" });
  await offer.getByRole("button", { name: "Trazer o perfil" }).click();
  const pass = page.getByRole("dialog", { name: "Adicionar o perfil da pasta" });
  await pass.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await pass.getByRole("button", { name: "Adicionar" }).click();
  await expect(page.getByRole("status").filter({ hasText: "trazido da pasta" })).toBeVisible();
  await expect(nav(page)).toContainText("Pessoal");
  await switchLedger(page);
  await expect(page.getByRole("button", { name: /Abrir o perfil Perfil da pasta/ })).toBeVisible();
});
