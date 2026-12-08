import { expect, test, type Page } from "@playwright/test";
import { openLedger } from "./helpers";

type Hook = {
  remote?: "none" | "same" | "different" | "other-ledger";
  localChanges?: number;
  syncedHere?: boolean;
  plain?: boolean;
  bothForms?: boolean;
  remoteName?: string;
};

const PASS = "frase de teste 123";

async function setMock(page: Page, hook: Hook) {
  await page.evaluate(
    (h) => (globalThis as unknown as { __mockSync: { set(h: unknown): void } }).__mockSync.set(h),
    hook,
  );
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
}

const toast = (page: Page, text: string | RegExp) => page.getByRole("status").filter({ hasText: text });
const stateChip = (page: Page) => page.getByTestId("sync-state");
const card = (page: Page) => page.getByTestId("sync-passphrase-card");

async function openSyncScreen(page: Page) {
  await openLedger(page);
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();
}

async function configure(page: Page) {
  await openSyncScreen(page);
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/sync/pessoal"));
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();
  await expect(stateChip(page)).toHaveText("Ainda não enviado");
}

/** First send without a password, through "Enviar sem senha…" and its confirmation. */
async function sendPlain(page: Page) {
  await configure(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await page
    .getByRole("dialog", { name: "Defina a senha do perfil" })
    .getByRole("button", { name: "Enviar sem senha…" })
    .click();
  await page
    .getByRole("dialog", { name: "Enviar o perfil sem criptografia?" })
    .getByRole("button", { name: "Enviar sem criptografia" })
    .click();
  await expect(stateChip(page)).toHaveText("Sincronizado");
}

/** First send with a password: leaves the perfil synced and encrypted. */
async function sendWithPassword(page: Page) {
  await configure(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Defina a senha do perfil" });
  await dialog.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await dialog.getByLabel("Repita a senha do perfil").fill(PASS);
  await dialog.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(stateChip(page)).toHaveText("Sincronizado");
}

test("sending without a password asks first, can go back to the password, and ends unencrypted and in sync", async ({
  page,
}) => {
  await configure(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const form = page.getByRole("dialog", { name: "Defina a senha do perfil" });
  await form.getByRole("button", { name: "Enviar sem senha…" }).click();

  const confirm = page.getByRole("dialog", { name: "Enviar o perfil sem criptografia?" });
  await expect(confirm).toContainText("A cópia na pasta vai ficar legível para quem tiver acesso a ela");
  // The dangerous button never has the initial focus.
  await expect(confirm.getByRole("button", { name: "Definir uma senha" })).toBeFocused();

  await confirm.getByRole("button", { name: "Definir uma senha" }).click();
  await expect(confirm).toBeHidden();
  await expect(form).toBeVisible();

  await form.getByRole("button", { name: "Enviar sem senha…" }).click();
  await confirm.getByRole("button", { name: "Fechar" }).click();
  await expect(confirm).toBeHidden();
  await expect(stateChip(page)).toHaveText("Ainda não enviado");

  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await page
    .getByRole("dialog", { name: "Defina a senha do perfil" })
    .getByRole("button", { name: "Enviar sem senha…" })
    .click();
  await confirm.getByRole("button", { name: "Enviar sem criptografia" }).click();
  await expect(toast(page, "Perfil enviado para a pasta")).toBeVisible();
  await expect(stateChip(page)).toHaveText("Sincronizado");
  await expect(page.getByTestId("sync-plain-badge")).toHaveText("Sem criptografia");
  await expect(card(page)).toContainText("A cópia na pasta não é criptografada. Defina uma senha para protegê-la.");
  await expect(card(page).getByRole("button", { name: "Trocar senha do perfil…" })).toHaveCount(0);
  await expect(card(page).getByRole("button", { name: "Remover senha do perfil…" })).toHaveCount(0);

  // Later sends keep the plain form and ask for nothing.
  await setMock(page, { localChanges: 2 });
  await expect(stateChip(page)).toHaveText("Alterações não enviadas");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(stateChip(page)).toHaveText("Sincronizado");
  await expect(page.getByTestId("sync-plain-badge")).toBeVisible();
});

test("defining a password on a plain copy encrypts it and the badge goes away", async ({ page }) => {
  await sendPlain(page);
  await card(page).getByRole("button", { name: "Definir senha do perfil…" }).click();
  const dialog = page.getByRole("dialog", { name: "Definir a senha do perfil" });
  await expect(dialog).toContainText("De 8 a 256 caracteres.");
  await dialog.getByLabel("Senha do perfil", { exact: true }).fill(PASS);
  await dialog.getByLabel("Repita a senha do perfil").fill("outra frase qualquer");
  await dialog.getByRole("button", { name: "Definir e enviar" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("As duas senhas não são iguais.");

  await dialog.getByLabel("Repita a senha do perfil").fill(PASS);
  await dialog.getByRole("button", { name: "Definir e enviar" }).click();
  await expect(toast(page, "Senha definida. A cópia na pasta agora é criptografada.")).toBeVisible();
  await expect(page.getByTestId("sync-plain-badge")).toHaveCount(0);
  await expect(card(page)).toContainText("Este computador guarda a senha do perfil");
  await expect(card(page).getByRole("button", { name: "Remover senha do perfil…" })).toBeVisible();
});

test("removing the password checks the current one, rewrites the copy unencrypted and the perfil has no password", async ({
  page,
}) => {
  await sendWithPassword(page);
  await card(page).getByRole("button", { name: "Remover senha do perfil…" }).click();
  const dialog = page.getByRole("dialog", { name: "Remover a senha do perfil?" });
  await expect(dialog).toContainText("O perfil vai abrir sem pedir senha");
  await expect(dialog.getByRole("button", { name: "Remover e enviar" })).toBeDisabled();

  await dialog.getByLabel("Senha atual").fill("não é essa senha");
  await dialog.getByRole("button", { name: "Remover e enviar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Essa não é a senha da cópia que está na pasta");

  await dialog.getByLabel("Senha atual").fill(PASS);
  await dialog.getByRole("button", { name: "Remover e enviar" }).click();
  await expect(dialog).toBeHidden();
  await expect(toast(page, "Senha removida. A cópia na pasta agora não é criptografada.")).toBeVisible();
  await expect(page.getByTestId("sync-plain-badge")).toHaveText("Sem criptografia");
  await expect(card(page).getByRole("button", { name: "Definir senha do perfil…" })).toBeVisible();
  await expect(card(page).getByRole("button", { name: "Remover senha do perfil…" })).toHaveCount(0);
});

/** The other computer removed the password: the folder copy is plain and different, this ledger has a password. */
async function removedElsewhere(page: Page) {
  await sendWithPassword(page);
  await setMock(page, { remote: "different", plain: true, localChanges: 0, remoteName: "Pessoal (sem senha)" });
  await expect(stateChip(page)).toHaveText("Versão diferente na pasta");
  await page.getByRole("button", { name: "Receber", exact: true }).click();
}

test("receiving a copy whose password was removed elsewhere asks first: refusing changes nothing", async ({ page }) => {
  await removedElsewhere(page);
  const dialog = page.getByRole("dialog", { name: "A senha do perfil foi removida em outro computador?" });
  await expect(dialog).toContainText("A cópia na pasta não é mais criptografada.");
  await expect(dialog.getByRole("button", { name: "Recusar" })).toBeFocused();
  await dialog.getByRole("button", { name: "Recusar" }).click();
  await expect(dialog).toBeHidden();
  await expect(stateChip(page)).toHaveText("Versão diferente na pasta");
  await expect(toast(page, "Perfil recebido da pasta")).toHaveCount(0);
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

test("accepting the removal receives the copy and the perfil stops having a password", async ({ page }) => {
  await removedElsewhere(page);
  const dialog = page.getByRole("dialog", { name: "A senha do perfil foi removida em outro computador?" });
  await dialog.getByRole("button", { name: "Aceitar e receber" }).click();
  await expect(toast(page, "Perfil recebido da pasta")).toBeVisible();
  await expect(stateChip(page)).toHaveText("Sincronizado");
  await expect(page.getByTestId("sync-plain-badge")).toHaveText("Sem criptografia");
  await expect(card(page).getByRole("button", { name: "Remover senha do perfil…" })).toHaveCount(0);
  await expect(card(page).getByRole("button", { name: "Definir senha do perfil…" })).toBeVisible();
});

test("both forms in the folder: the chip says so and sending and receiving are disabled", async ({ page }) => {
  await sendWithPassword(page);
  await setMock(page, { bothForms: true, localChanges: 1 });
  await expect(stateChip(page)).toHaveText("Duas cópias na pasta");
  await expect(page.getByText("A pasta tem as duas formas do arquivo deste perfil")).toBeVisible();
  await expect(page.getByRole("button", { name: "Enviar", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Receber", exact: true })).toBeDisabled();
  await expect(card(page).getByRole("button", { name: "Trocar senha do perfil…" })).toBeDisabled();
  await expect(card(page).getByRole("button", { name: "Remover senha do perfil…" })).toBeDisabled();
});

test("choosing the folder's version when its password was removed elsewhere asks first, then receives", async ({
  page,
}) => {
  await sendWithPassword(page);
  await setMock(page, { remote: "different", plain: true, localChanges: 3, remoteName: "Pessoal (sem senha)" });
  await expect(stateChip(page)).toHaveText("Mudou nos dois lados");
  await page.getByRole("button", { name: "Receber", exact: true }).click();
  await page.getByRole("button", { name: "Usar a da pasta" }).click();
  const choose = page.getByRole("dialog", { name: "Usar a versão da pasta?" });
  await choose.getByRole("button", { name: "Usar a da pasta" }).click();

  const removed = page.getByRole("dialog", { name: "A senha do perfil foi removida em outro computador?" });
  await removed.getByRole("button", { name: "Recusar" }).click();
  await expect(removed).toBeHidden();
  await expect(page.getByRole("heading", { name: "Mudou nos dois lados", level: 1 })).toBeVisible();

  await page.getByRole("button", { name: "Usar a da pasta" }).first().click();
  await choose.getByRole("button", { name: "Usar a da pasta" }).click();
  await removed.getByRole("button", { name: "Aceitar e receber" }).click();
  await expect(toast(page, "Perfil recebido da pasta")).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toContainText("Pessoal (sem senha)");
  await expect(stateChip(page)).toHaveText("Sincronizado");
  await expect(card(page).getByRole("button", { name: "Remover senha do perfil…" })).toHaveCount(0);
});
