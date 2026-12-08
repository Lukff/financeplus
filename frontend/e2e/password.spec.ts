import { expect, test, type Page } from "@playwright/test";
import { openLedger, switchLedger as openPicker } from "./helpers";

// The mock data lives in the page, so these tests never reload between steps.

const PW = "senha-forte";

async function switchLedger(page: Page, name = "Pessoal") {
  await expect(
    page.getByRole("navigation", { name: "Navegação principal" }).getByRole("button", { name: `Perfil ${name}` }),
  ).toBeVisible();
  await openPicker(page);
  await expect(page.getByRole("heading", { name: "Qual perfil vamos abrir?" })).toBeVisible();
}

async function lockPessoal(page: Page, password = PW) {
  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  const dialog = page.getByRole("dialog", { name: /Proteger o perfil “Pessoal” com senha/ });
  await expect(dialog).toContainText("não é criptografado");
  await expect(dialog).toContainText("Não existe recuperação de senha");
  await dialog.getByLabel("Nova senha", { exact: true }).fill(password);
  await dialog.getByLabel("Repita a nova senha").fill(password);
  await dialog.getByRole("button", { name: "Definir senha" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

test("setting a password locks the ledger and opening it asks for the password", async ({ page }) => {
  await openLedger(page);
  await switchLedger(page);

  // Validation happens before anything is sent.
  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  let dialog = page.getByRole("dialog", { name: /Proteger o perfil/ });
  await dialog.getByLabel("Nova senha", { exact: true }).fill("123");
  await dialog.getByLabel("Repita a nova senha").fill("123");
  await dialog.getByRole("button", { name: "Definir senha" }).click();
  await expect(dialog).toContainText("pelo menos 8 caracteres");
  await dialog.getByLabel("Nova senha", { exact: true }).fill(PW);
  await dialog.getByLabel("Repita a nova senha").fill("outra-senha");
  await dialog.getByRole("button", { name: "Definir senha" }).click();
  await expect(dialog).toContainText("As senhas não são iguais");
  await dialog.getByLabel("Repita a nova senha").fill(PW);
  await dialog.getByRole("button", { name: "Definir senha" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("Senha definida no perfil “Pessoal”")).toBeVisible();

  // The lock icon shows on that ledger only.
  const rowPessoal = page.locator("li.fp-card").filter({ hasText: "Pessoal" });
  const rowFamilia = page.locator("li.fp-card").filter({ hasText: "Família" });
  await expect(rowPessoal.getByRole("img", { name: "Protegido por senha" })).toBeVisible();
  await expect(rowFamilia.getByRole("img", { name: "Protegido por senha" })).toHaveCount(0);

  // Another ledger opens without being asked.
  await page.getByRole("button", { name: "Abrir o perfil Família" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
  await switchLedger(page, "Família");

  // Opening the locked ledger asks for the password.
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  dialog = page.getByRole("dialog", { name: "Senha do perfil “Pessoal”" });
  const field = dialog.getByLabel("Senha", { exact: true });
  await expect(field).toBeFocused();
  await expect(field).toHaveAttribute("type", "password");
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toHaveCount(0);

  // Show / hide.
  await field.fill("abc");
  await dialog.getByRole("button", { name: "Mostrar senha" }).click();
  await expect(field).toHaveAttribute("type", "text");
  await dialog.getByRole("button", { name: "Ocultar senha" }).click();
  await expect(field).toHaveAttribute("type", "password");

  // Wrong password: one generic message, the field is emptied and focused again.
  await field.fill("senha-errada");
  await field.press("Enter");
  await expect(dialog.getByRole("alert")).toHaveText("Senha incorreta.");
  await expect(field).toHaveValue("");
  await expect(field).toBeFocused();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toHaveCount(0);

  // Right password, with Enter.
  await field.fill(PW);
  await field.press("Enter");
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
});

test("changing the password needs the current one and replaces it", async ({ page }) => {
  await openLedger(page);
  await switchLedger(page);
  await lockPessoal(page);

  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  const manage = page.getByRole("dialog", { name: "Senha do perfil “Pessoal”" });
  await expect(manage).toContainText("não é criptografado");
  await manage.getByRole("button", { name: "Trocar senha" }).click();

  const dialog = page.getByRole("dialog", { name: /Trocar a senha do perfil/ });
  await dialog.getByLabel("Senha atual").fill("senha-errada");
  await dialog.getByLabel("Nova senha", { exact: true }).fill("nova-senha-1");
  await dialog.getByLabel("Repita a nova senha").fill("nova-senha-1");
  await dialog.getByRole("button", { name: "Trocar senha" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Senha incorreta.");

  await dialog.getByLabel("Senha atual").fill(PW);
  await dialog.getByRole("button", { name: "Trocar senha" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("Senha do perfil “Pessoal” trocada")).toBeVisible();

  // The old password no longer opens it; the new one does.
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  const unlock = page.getByRole("dialog", { name: "Senha do perfil “Pessoal”" });
  const field = unlock.getByLabel("Senha", { exact: true });
  await field.fill(PW);
  await field.press("Enter");
  await expect(unlock.getByRole("alert")).toHaveText("Senha incorreta.");
  await field.fill("nova-senha-1");
  await field.press("Enter");
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
});

test("removing the password needs the current one and unlocks the ledger", async ({ page }) => {
  await openLedger(page);
  await switchLedger(page);
  await lockPessoal(page);

  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  await page
    .getByRole("dialog", { name: "Senha do perfil “Pessoal”" })
    .getByRole("button", { name: "Remover senha" })
    .click();

  const dialog = page.getByRole("dialog", { name: /Remover a senha do perfil/ });
  await dialog.getByLabel("Senha atual").fill("senha-errada");
  await dialog.getByRole("button", { name: "Remover senha" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Senha incorreta.");
  await dialog.getByLabel("Senha atual").fill(PW);
  await dialog.getByLabel("Senha atual").press("Enter");
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("Senha do perfil “Pessoal” removida")).toBeVisible();

  const row = page.locator("li.fp-card").filter({ hasText: "Pessoal" });
  await expect(row.getByRole("img", { name: "Protegido por senha" })).toHaveCount(0);

  // Opens straight away, with no question.
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
});

test("a new ledger can be protected with a password when it is created", async ({ page }) => {
  await openLedger(page);
  await switchLedger(page);
  await page.getByRole("button", { name: "Novo perfil" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Como vai se chamar o novo perfil?" });
  await dialog.getByLabel("Nome do perfil").fill("Viagem");
  await dialog.getByLabel("Proteger com senha").check();
  await expect(dialog.getByRole("button", { name: "Criar perfil" })).toBeDisabled();
  await dialog.getByLabel("Nova senha", { exact: true }).fill("1234567");
  await dialog.getByLabel("Repita a nova senha").fill("1234567");
  await dialog.getByRole("button", { name: "Criar perfil" }).click();
  await expect(dialog).toContainText("pelo menos 8 caracteres");
  await dialog.getByLabel("Nova senha", { exact: true }).fill(PW);
  await dialog.getByLabel("Repita a nova senha").fill(PW);
  await dialog.getByRole("button", { name: "Criar perfil" }).click();

  // It opens at once, and from then on asks for the password.
  await switchLedger(page, "Viagem");
  const row = page.locator("li.fp-card").filter({ hasText: "Viagem" });
  await expect(row.getByRole("img", { name: "Protegido por senha" })).toBeVisible();
  await page.getByRole("button", { name: "Abrir o perfil Viagem" }).click();
  await expect(page.getByRole("dialog", { name: "Senha do perfil “Viagem”" })).toBeVisible();
});

test("this computer can stop asking for the password, which needs the current one", async ({ page }) => {
  await openLedger(page);
  await switchLedger(page);
  await lockPessoal(page);

  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  const manage = page.getByRole("dialog", { name: "Senha do perfil “Pessoal”" });
  const ask = manage.getByRole("switch", { name: "Pedir a senha para abrir neste computador" });
  await expect(ask).toBeChecked();
  await ask.click();

  const off = page.getByRole("dialog", { name: /Parar de pedir a senha do perfil “Pessoal”/ });
  await off.getByLabel("Senha atual").fill("senha-errada");
  await off.getByRole("button", { name: "Parar de pedir" }).click();
  await expect(off.getByRole("alert")).toHaveText("Senha incorreta.");
  await off.getByLabel("Senha atual").fill(PW);
  await off.getByRole("button", { name: "Parar de pedir" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("O perfil “Pessoal” vai abrir sem pedir a senha neste computador")).toBeVisible();

  // No lock here, but the ledger still has its password: the menu manages it and can ask again.
  const row = page.locator("li.fp-card").filter({ hasText: "Pessoal" });
  await expect(row.getByRole("img", { name: "Protegido por senha" })).toHaveCount(0);
  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  await expect(manage.getByRole("switch", { name: "Pedir a senha para abrir neste computador" })).not.toBeChecked();
  await manage.getByRole("switch", { name: "Pedir a senha para abrir neste computador" }).click();
  await expect(page.getByText("O perfil “Pessoal” vai pedir a senha para abrir neste computador")).toBeVisible();
  await expect(row.getByRole("img", { name: "Protegido por senha" })).toBeVisible();
});

test("a password missing from this computer's keyring opens the ledger and says to set it again", async ({ page }) => {
  await openLedger(page);
  await switchLedger(page);
  await lockPessoal(page);
  await page.evaluate(() => {
    (globalThis as { __mockKeyringCleared?: string[] }).__mockKeyringCleared = ["Pessoal"];
  });
  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await page
    .getByRole("dialog", { name: "Senha do perfil “Pessoal”" })
    .getByLabel("Senha", { exact: true })
    .fill("qualquer-coisa");
  await page
    .getByRole("dialog", { name: "Senha do perfil “Pessoal”" })
    .getByLabel("Senha", { exact: true })
    .press("Enter");
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
  await expect(page.getByText("não está mais guardada neste computador")).toBeVisible();
});

test("a perfil that already synced refuses the picker's change and remove and points to the Sync screen", async ({
  page,
}) => {
  await openLedger(page);
  // The first send gives the perfil its password (the one that also protects the folder copy).
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/sync/pessoal"));
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const send = page.getByRole("dialog", { name: "Defina a senha do perfil" });
  await send.getByLabel("Senha do perfil", { exact: true }).fill(PW);
  await send.getByLabel("Repita a senha do perfil").fill(PW);
  await send.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await switchLedger(page);
  const row = page.locator("li.fp-card").filter({ hasText: "Pessoal" });
  await expect(row.getByRole("img", { name: "Protegido por senha" })).toBeVisible();

  const refused = "Este perfil sincroniza: defina, troque ou remova a senha na tela Sincronização, com ele aberto.";

  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  await page
    .getByRole("dialog", { name: "Senha do perfil “Pessoal”" })
    .getByRole("button", { name: "Trocar senha" })
    .click();
  let dialog = page.getByRole("dialog", { name: /Trocar a senha do perfil/ });
  await dialog.getByLabel("Senha atual").fill(PW);
  await dialog.getByLabel("Nova senha", { exact: true }).fill("nova-senha-1");
  await dialog.getByLabel("Repita a nova senha").fill("nova-senha-1");
  await dialog.getByRole("button", { name: "Trocar senha" }).click();
  await expect(dialog.getByRole("alert")).toHaveText(refused);
  await dialog.getByRole("button", { name: "Cancelar" }).click();

  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  await page
    .getByRole("dialog", { name: "Senha do perfil “Pessoal”" })
    .getByRole("button", { name: "Remover senha" })
    .click();
  dialog = page.getByRole("dialog", { name: /Remover a senha do perfil/ });
  await dialog.getByLabel("Senha atual").fill(PW);
  await dialog.getByRole("button", { name: "Remover senha" }).click();
  await expect(dialog.getByRole("alert")).toHaveText(refused);
});

test("a computer without a keyring does not offer to protect a ledger and asks at each sync", async ({ page }) => {
  await page.addInitScript(() => ((globalThis as { __mockNoKeyring?: boolean }).__mockNoKeyring = true));
  await openLedger(page);
  await switchLedger(page);

  await page.getByRole("button", { name: "Novo perfil" }).first().click();
  let dialog = page.getByRole("dialog", { name: "Novo perfil" });
  await expect(dialog.getByLabel("Proteger com senha")).toBeDisabled();
  await expect(dialog.getByTestId("ledger-no-keyring")).toContainText("não tem um cofre de senhas");
  await dialog.getByRole("button", { name: "Cancelar" }).click();

  await page.getByRole("button", { name: "Mais ações: Pessoal", exact: true }).click();
  await page.getByRole("menuitem", { name: "Senha do perfil Pessoal" }).click();
  dialog = page.getByRole("dialog", { name: /Proteger o perfil/ });
  await expect(dialog.getByTestId("ledger-no-keyring")).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Definir senha" })).toBeDisabled();
  await dialog.getByRole("button", { name: "Cancelar" }).click();

  await page.getByRole("button", { name: "Abrir o perfil Pessoal" }).click();
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/sync/pessoal"));
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();
  await expect(page.getByTestId("sync-passphrase-card")).toContainText("pedida a cada envio ou recebimento");
});
