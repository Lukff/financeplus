import { expect, test, type Page } from "@playwright/test";
import { openLedger } from "./helpers";

const PASS = "frase de teste 123";
const NOTE = "O perfil continua abrindo sem senha neste computador.";
// What the dialogs promise where there is a vault, and must not promise here.
const PROMISE = /passa a ser|também muda/;

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => ((globalThis as { __mockNoKeyring?: boolean }).__mockNoKeyring = true));
});

async function configure(page: Page) {
  await openLedger(page);
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/sync/pessoal"));
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();
  await expect(page.getByTestId("sync-state")).toHaveText("Ainda não enviado");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
}

async function expectHonest(page: Page, title: string) {
  const dialog = page.getByRole("dialog", { name: title });
  await expect(dialog).toContainText(NOTE);
  await expect(dialog).not.toContainText(PROMISE);
  return dialog;
}

test("without a vault, setting and changing the password never promise to keep it here", async ({ page }) => {
  await configure(page);
  let dialog = await expectHonest(page, "Defina a senha do perfil");
  await dialog.getByRole("button", { name: "Enviar sem senha…" }).click();
  await page
    .getByRole("dialog", { name: "Enviar o perfil sem criptografia?" })
    .getByRole("button", { name: "Enviar sem criptografia" })
    .click();
  await expect(page.getByTestId("sync-state")).toHaveText("Sincronizado");

  const card = page.getByTestId("sync-passphrase-card");
  await card.getByRole("button", { name: "Definir senha do perfil…" }).click();
  dialog = await expectHonest(page, "Definir a senha do perfil");
  await dialog.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await dialog.getByLabel("Repita a senha").fill(PASS);
  await dialog.getByRole("button", { name: "Definir e enviar" }).click();
  await expect(dialog).toBeHidden();
  await expect(card.getByRole("button", { name: "Remover senha do perfil…" })).toHaveCount(0);

  await card.getByRole("button", { name: "Trocar senha do perfil…" }).click();
  await expectHonest(page, "Trocar a senha do perfil");
});

test("without a vault, a first send from the closing question says the password is not kept", async ({ page }) => {
  await openLedger(page);
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/sync/pessoal"));
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();
  await expect(page.getByTestId("sync-state")).toHaveText("Ainda não enviado");
  await page.evaluate(() => window.dispatchEvent(new Event("mock:app-closing")));
  await expect(
    page.getByRole("dialog", { name: "Enviar as alterações deste perfil para a pasta antes de fechar?" }),
  ).toContainText(NOTE);
});

test("without a vault, adding from a folder never promises to keep the password here", async ({ page }) => {
  await page.goto("/");
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/nuvem/perfil"));
  await page.getByRole("button", { name: "Outras formas de adicionar um perfil" }).click();
  await page.getByRole("menuitem", { name: "Adicionar de uma pasta de sincronização" }).click();
  const dialog = await expectHonest(page, "Adicionar o perfil da pasta");
  await expect(dialog).not.toContainText("a senha dele aqui");
});
