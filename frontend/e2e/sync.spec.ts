import { expect, test, type Page } from "@playwright/test";
import { openLedger } from "./helpers";

type Hook = {
  remote?: "none" | "same" | "different" | "other-ledger";
  folderGone?: boolean;
  localChanges?: number;
  syncedHere?: boolean;
};

async function openSyncScreen(page: Page) {
  await openLedger(page);
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();
}

/** Picks `folder` in the (mocked) native dialog and presses "Escolher a pasta…" or "Trocar a pasta…". */
async function pick(page: Page, folder: string, button: string | RegExp = "Escolher a pasta…") {
  await page.evaluate((f) => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = f), folder);
  await page.getByRole("button", { name: button }).click();
}

async function setMock(page: Page, hook: Hook) {
  await page.evaluate((h) => (globalThis as unknown as { __mockSync: { set(h: unknown): void } }).__mockSync.set(h), hook);
}

const chip = (page: Page) => page.getByTestId("sync-chip");

test("sync is off by default and has no chip", async ({ page }) => {
  await openSyncScreen(page);
  await expect(page.getByTestId("sync-off")).toBeVisible();
  await expect(page.getByText(/Nada acontece até você apertar Receber ou Enviar/)).toBeVisible();
  await expect(chip(page)).toHaveCount(0);
});

test("configuring a folder turns sync on and shows the chip in the sidebar", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await expect(page.getByRole("status").filter({ hasText: "Sincronização ligada" })).toBeVisible();
  await expect(page.getByTestId("sync-state")).toHaveText("Ainda não enviado");
  await expect(page.getByTestId("sync-folder")).toHaveText("/sync/pessoal");
  await expect(page.getByTestId("sync-last")).toHaveText("Ainda não sincronizado neste computador");
  await expect(chip(page)).toHaveText("Ainda não enviado");

  // The chip opens the screen from anywhere.
  await page.getByRole("link", { name: "Início" }).click();
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeHidden();
  await chip(page).click();
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();

  // "Perguntar ao fechar" is on by default and can be turned off.
  const ask = page.getByRole("checkbox", { name: /Perguntar ao fechar/ });
  await expect(ask).toBeChecked();
  await ask.uncheck();
  await expect(ask).not.toBeChecked();
});

test("cancelling the folder dialog changes nothing", async ({ page }) => {
  await openSyncScreen(page);
  await page.evaluate(() => delete (globalThis as { __mockPickedFolder?: string }).__mockPickedFolder);
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();
  await expect(page.getByTestId("sync-off")).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
});

const refusals: [string, RegExp][] = [
  ["/sync/inexistente", /Não foi possível abrir essa pasta.*Nada foi alterado neste computador/],
  ["/sync/somente-leitura", /Não foi possível gravar nessa pasta/],
  ["/dados/sync", /dentro da pasta onde este computador guarda os livros/],
  ["/sync/outro-livro", /já é a pasta de sincronização do livro “Família”/],
  ["/sync/arquivo-de-outro", /já guarda a cópia de outro livro/],
  ["/sync/varios", /cópias de mais de um livro/],
];

for (const [folder, message] of refusals) {
  test(`refuses ${folder} and keeps sync off`, async ({ page }) => {
    await openSyncScreen(page);
    await pick(page, folder);
    await expect(page.getByRole("alert")).toContainText(message);
    await expect(page.getByTestId("sync-off")).toBeVisible();
    await expect(chip(page)).toHaveCount(0);
  });
}

test("a folder that already holds this livro's file is accepted as changed on both sides", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/meu");
  await expect(page.getByTestId("sync-state")).toHaveText("Mudou nos dois lados");
  await expect(page.getByTestId("sync-remote-modified")).toBeVisible();
  await expect(page.getByText(/o que decide é o conteúdo do arquivo, não a data/)).toBeVisible();
});

test("the chip follows every state", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await expect(chip(page)).toHaveText("Ainda não enviado");

  const cases: [Hook, string, string][] = [
    [{ syncedHere: true, remote: "same", localChanges: 0 }, "Sincronizado", "fp-badge--positive"],
    [{ remote: "same", localChanges: 3 }, "Alterações não enviadas", "fp-badge--accent"],
    [{ remote: "different", localChanges: 0 }, "Versão diferente na pasta", "fp-badge--info"],
    [{ remote: "different", localChanges: 2 }, "Mudou nos dois lados", "fp-badge--warning"],
    [{ remote: "none", localChanges: 0 }, "Cópia não encontrada na pasta", "fp-badge--warning"],
    [{ remote: "other-ledger" }, "Pasta de outro livro", "fp-badge--negative"],
    [{ remote: "same", folderGone: true }, "Pasta indisponível", "fp-badge--negative"],
  ];
  for (const [hook, text, badge] of cases) {
    await setMock(page, hook);
    // The status is read again when the window is focused.
    await page.evaluate(() => window.dispatchEvent(new Event("focus")));
    await expect(chip(page)).toHaveText(text);
    await expect(chip(page)).toHaveClass(new RegExp(badge));
    await expect(page.getByTestId("sync-state")).toHaveText(text);
  }

  // The count of local changes shows only when it means something.
  await setMock(page, { remote: "same", folderGone: false, localChanges: 3 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(page.getByTestId("sync-local-changes")).toHaveText("3");
});

test("disabling asks first, says the folder file stays, and removes the chip", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.getByRole("button", { name: "Desligar a sincronização" }).click();
  const dialog = page.getByRole("dialog", { name: "Desligar a sincronização de “Pessoal”?" });
  await expect(dialog).toContainText("O arquivo que está na pasta continua onde está");

  await dialog.getByRole("button", { name: "Cancelar" }).click();
  await expect(chip(page)).toBeVisible();

  await page.getByRole("button", { name: "Desligar a sincronização" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Desligar", exact: true }).click();
  await expect(page.getByTestId("sync-off")).toBeVisible();
  await expect(chip(page)).toHaveCount(0);
});

test("the chip is an icon in the collapsed sidebar and keeps its name", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.keyboard.press("Control+b");
  await expect(chip(page)).toHaveAccessibleName(/Sincronização: Ainda não enviado/);
  await expect(chip(page)).toHaveText("");
});

test("Settings has an entry to the sync screen even while sync is off", async ({ page }) => {
  await openLedger(page);
  await page.getByRole("link", { name: "Configurações" }).click();
  await page.getByTestId("settings-sync-link").click();
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();
  await expect(page.getByTestId("sync-off")).toBeVisible();
});

// ---------- M3-S2: sending ----------

const PASS = "frase de teste 123";

async function typePassphrase(page: Page, dialogName: string | RegExp, value: string, repeat?: string) {
  const dialog = page.getByRole("dialog", { name: dialogName });
  await dialog.getByLabel("Frase-senha", { exact: true }).fill(value);
  if (repeat !== undefined) await dialog.getByLabel("Repita a frase-senha").fill(repeat);
  return dialog;
}

test("first send asks twice, states the loss, rejects a mismatch and then turns the chip to Sincronizado", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();

  const dialog = page.getByRole("dialog", { name: "Criar a cópia na pasta" });
  await expect(dialog).toContainText("Sem a frase-senha, a cópia na pasta não pode ser aberta por ninguém, nem por você. O livro neste computador continua acessível.");
  await expect(dialog.getByRole("button", { name: "Enviar" })).toBeDisabled();

  await typePassphrase(page, "Criar a cópia na pasta", PASS, "outra frase qualquer");
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("As duas frases-senha não são iguais.");

  await typePassphrase(page, "Criar a cópia na pasta", "curta", "curta");
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("pelo menos 8 caracteres");

  await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Livro enviado para a pasta" })).toBeVisible();
  await expect(dialog).toBeHidden();
  await expect(chip(page)).toHaveText("Sincronizado");
  await expect(page.getByTestId("sync-last")).not.toHaveText("Ainda não sincronizado neste computador");
  await expect(page.getByRole("button", { name: "Enviar", exact: true })).toBeDisabled();
});

test("a later send asks once and checks the frase-senha", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  await page.getByRole("dialog").getByRole("button", { name: "Enviar" }).click();
  await expect(chip(page)).toHaveText("Sincronizado");

  await setMock(page, { localChanges: 2 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(chip(page)).toHaveText("Alterações não enviadas");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const dialog = await typePassphrase(page, "Enviar o livro para a pasta", "frase errada 999");
  await expect(dialog.getByLabel("Repita a frase-senha")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Essa não é a frase-senha da cópia que está na pasta. Nada foi enviado.");

  await typePassphrase(page, "Enviar o livro para a pasta", PASS);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog).toBeHidden();
  await expect(chip(page)).toHaveText("Sincronizado");
});

test("sending is refused when the folder has a version this computer has not received", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, { syncedHere: true, remote: "different", localChanges: 0 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(chip(page)).toHaveText("Versão diferente na pasta");

  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const dialog = await typePassphrase(page, "Enviar o livro para a pasta", PASS);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("A pasta tem uma versão deste livro que este computador ainda não recebeu. Receba primeiro.");
  await expect(chip(page)).toHaveText("Versão diferente na pasta");
});

test("a file that vanished from the folder is created again after a confirmation", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, { syncedHere: true, remote: "none", localChanges: 0 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(chip(page)).toHaveText("Cópia não encontrada na pasta");

  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Criar a cópia na pasta" });
  await expect(dialog).toContainText("Enviar vai criar uma nova cópia");
  await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog).toBeHidden();
  await expect(chip(page)).toHaveText("Sincronizado");
});

test("Enviar is unavailable while sync is off or in step", async ({ page }) => {
  await openSyncScreen(page);
  await expect(page.getByRole("button", { name: "Enviar", exact: true })).toHaveCount(0);
});
