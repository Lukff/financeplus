import { expect, test, type Page } from "@playwright/test";
import { openLedger } from "./helpers";

type Hook = {
  remoteFault?: "" | "incomplete" | "schema_too_new" | "mismatch" | "corrupt";
  remoteName?: string;
  remotePasswordChanged?: boolean;
  passphrase?: string;
  remoteVersion?: number;
  keyring?: boolean;
  remembered?: string;
  remoteModifiedAt?: string;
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
  await page.evaluate(
    (h) => (globalThis as unknown as { __mockSync: { set(h: unknown): void } }).__mockSync.set(h),
    hook,
  );
}

/** The attention dot on the ledger avatar. */
const chip = (page: Page) => page.getByTestId("ledger-dot");
const ledgerButton = (page: Page) =>
  page.getByRole("navigation", { name: "Navegação principal" }).getByRole("button", { name: /^Livro / });

/** Sync off or in sync: no dot and a plain name. Otherwise a dot and the state in the avatar's name. */
async function expectState(page: Page, text: string | null, name = "Pessoal") {
  if (text === null || text === "Sincronizado") {
    await expect(chip(page)).toHaveCount(0);
    await expect(ledgerButton(page)).toHaveAccessibleName(`Livro ${name}`);
  } else {
    await expect(chip(page)).toBeVisible();
    await expect(ledgerButton(page)).toHaveAccessibleName(
      `Livro ${name} · ${text.charAt(0).toLowerCase()}${text.slice(1)}`,
    );
  }
}

test("sync is off by default, has no dot and offers no Enviar", async ({ page }) => {
  await openSyncScreen(page);
  await expect(page.getByTestId("sync-off")).toBeVisible();
  await page.getByTestId("help-tip").click();
  await expect(page.getByText(/Nada acontece até você apertar Receber ou Enviar/)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(chip(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Enviar", exact: true })).toHaveCount(0);
});

test("configuring a folder turns sync on and shows the dot on the ledger avatar", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await expect(page.getByRole("status").filter({ hasText: "Sincronização ligada" })).toBeVisible();
  await expect(page.getByTestId("sync-state")).toHaveText("Ainda não enviado");
  await expect(page.getByTestId("sync-folder")).toHaveText("/sync/pessoal");
  await expect(page.getByTestId("sync-last")).toHaveText("Ainda não sincronizado neste computador");
  await expectState(page, "Ainda não enviado");

  // The ledger menu opens the screen from anywhere.
  await page.getByRole("link", { name: "Início" }).click();
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeHidden();
  await ledgerButton(page).click();
  await page.getByRole("menuitem", { name: "Sincronização" }).click();
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();

  // "Perguntar ao fechar" is on by default and can be turned off.
  const ask = page.getByRole("switch", { name: /Perguntar ao fechar/ });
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

test("the dot follows every state", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await expectState(page, "Ainda não enviado");

  const cases: [Hook, string, string | null][] = [
    [{ syncedHere: true, remote: "same", localChanges: 0 }, "Sincronizado", null],
    [{ remote: "same", localChanges: 3 }, "Alterações não enviadas", "warning"],
    [{ remote: "different", localChanges: 0 }, "Versão diferente na pasta", "info"],
    [{ remote: "different", localChanges: 2 }, "Mudou nos dois lados", "warning"],
    [{ remote: "none", localChanges: 0 }, "Cópia não encontrada na pasta", "warning"],
    [{ remote: "other-ledger" }, "Pasta de outro livro", "negative"],
    [{ remote: "same", folderGone: true }, "Pasta indisponível", "negative"],
  ];
  for (const [hook, text, badge] of cases) {
    await setMock(page, hook);
    // The status is read again when the window is focused.
    await page.evaluate(() => window.dispatchEvent(new Event("focus")));
    await expectState(page, text);
    if (badge) await expect(chip(page)).toHaveAttribute("data-tone", badge);
    await expect(page.getByTestId("sync-state")).toHaveText(text);
  }

  // The count of local changes shows only when it means something.
  await setMock(page, { remote: "same", folderGone: false, localChanges: 3 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect(page.getByTestId("sync-local-changes")).toHaveText("3");
});

test("disabling asks first, says the folder file stays, and removes the dot", async ({ page }) => {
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

test("the dot stays on the avatar in the collapsed sidebar and the name keeps the state", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.keyboard.press("Control+b");
  await expect(chip(page)).toBeVisible();
  await expect(ledgerButton(page)).toHaveAccessibleName("Livro Pessoal · ainda não enviado");
});

test("Enviar agora in the ledger menu sends from the sync screen like its own button", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.getByRole("link", { name: "Início" }).click();
  await ledgerButton(page).click();
  const note = page.getByTestId("ledger-menu-note");
  await expect(note).toContainText("Mudanças só neste computador");
  await expect(note).toContainText("Envie para ver no outro computador.");
  await page.getByRole("menuitem", { name: "Enviar agora" }).click();
  // Nothing is remembered yet: the same dialog as the screen's Enviar opens.
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();
  await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  await page.getByRole("dialog").getByRole("button", { name: "Enviar" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Livro enviado para a pasta" })).toBeVisible();
  await expectState(page, "Sincronizado");

  // In sync there is no note and no Enviar agora, only the two destinations.
  await ledgerButton(page).click();
  await expect(page.getByTestId("ledger-menu-note")).toHaveCount(0);
  await expect(page.getByRole("menuitem", { name: "Enviar agora" })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(ledgerButton(page)).toBeFocused();
});

test("a state that is not about sending shows its message in the menu without Enviar agora", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, { syncedHere: true, remote: "different", localChanges: 0 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await ledgerButton(page).click();
  await expect(page.getByTestId("ledger-menu-note")).toContainText("Versão diferente na pasta");
  await expect(page.getByRole("menuitem", { name: "Enviar agora" })).toHaveCount(0);
});

test("Settings has an entry to the sync screen even while sync is off", async ({ page }) => {
  await openLedger(page);
  await page.getByRole("link", { name: "Configurações" }).click();
  await page.getByTestId("settings-sync-link").click();
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();
  await expect(page.getByTestId("sync-off")).toBeVisible();
});

// ---------- sending ----------

const PASS = "frase de teste 123";

async function typePassphrase(page: Page, dialogName: string | RegExp, value: string, repeat?: string) {
  const dialog = page.getByRole("dialog", { name: dialogName });
  await dialog.getByLabel("Frase-senha", { exact: true }).fill(value);
  if (repeat !== undefined) await dialog.getByLabel("Repita a frase-senha").fill(repeat);
  return dialog;
}

test("first send asks twice, states the loss, rejects a mismatch and then turns the chip to Sincronizado", async ({
  page,
}) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();

  const dialog = page.getByRole("dialog", { name: "Criar a cópia na pasta" });
  await expect(dialog).toContainText(
    "Sem a frase-senha, a cópia na pasta não pode ser aberta por ninguém, nem por você. O livro neste computador continua acessível.",
  );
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
  await expectState(page, "Sincronizado");
  await expect(page.getByTestId("sync-last")).not.toHaveText("Ainda não sincronizado neste computador");
  await expect(page.getByRole("button", { name: "Enviar", exact: true })).toBeDisabled();
});

test("a later send asks once and checks the frase-senha", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  await page.getByRole("dialog").getByRole("button", { name: "Enviar" }).click();
  await expectState(page, "Sincronizado");

  await setMock(page, { localChanges: 2 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expectState(page, "Alterações não enviadas");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const dialog = await typePassphrase(page, "Enviar o livro para a pasta", "frase errada 999");
  await expect(dialog.getByLabel("Repita a frase-senha")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog.getByRole("alert")).toContainText(
    "Essa não é a frase-senha da cópia que está na pasta. Nada foi enviado.",
  );

  await typePassphrase(page, "Enviar o livro para a pasta", PASS);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog).toBeHidden();
  await expectState(page, "Sincronizado");
});

test("sending is refused when the folder has a version this computer has not received", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, { syncedHere: true, remote: "different", localChanges: 0 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expectState(page, "Versão diferente na pasta");

  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const dialog = await typePassphrase(page, "Enviar o livro para a pasta", PASS);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog.getByRole("alert")).toContainText(
    "A pasta tem uma versão deste livro que este computador ainda não recebeu. Receba primeiro.",
  );
  await expectState(page, "Versão diferente na pasta");
});

test("a file that vanished from the folder is created again after a confirmation", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, { syncedHere: true, remote: "none", localChanges: 0 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expectState(page, "Cópia não encontrada na pasta");

  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: "Criar a cópia na pasta" });
  await expect(dialog).toContainText("Enviar vai criar uma nova cópia");
  await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog).toBeHidden();
  await expectState(page, "Sincronizado");
});

// ---------- receiving ----------

/** Configures sync and puts the page in "the folder has a version this computer has not received". */
async function remoteChanged(page: Page, hook: Hook = {}) {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, { syncedHere: true, remote: "different", localChanges: 0, ...hook });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expectState(page, "Versão diferente na pasta");
  await page.getByRole("button", { name: "Receber", exact: true }).click();
}

const receiveDialog = (page: Page) => page.getByRole("dialog", { name: "Receber o livro da pasta" });

test("receiving replaces the livro, shows the toast and the data on screen changes", async ({ page }) => {
  await remoteChanged(page, { remoteName: "Pessoal (do outro computador)", passphrase: PASS });
  const dialog = receiveDialog(page);
  await expect(dialog.getByLabel("Repita a frase-senha")).toHaveCount(0);
  await dialog.getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Receber" }).click();

  await expect(
    page.getByRole("status").filter({
      hasText: "Livro recebido da pasta. A versão anterior deste computador foi guardada como cópia de segurança.",
    }),
  ).toBeVisible();
  await expect(ledgerButton(page)).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toContainText(
    "Pessoal (do outro computador)",
  );
  await expectState(page, "Sincronizado", "Pessoal (do outro computador)");
  await expect(page.getByRole("button", { name: "Receber", exact: true })).toBeDisabled();
});

test("a wrong frase-senha, a newer app version, another livro, a damaged file and an incomplete one are refused; trying again works once it has arrived", async ({
  page,
}) => {
  await remoteChanged(page, { passphrase: PASS });
  const dialog = receiveDialog(page);
  await dialog.getByLabel("Frase-senha", { exact: true }).fill("não é essa frase");
  await dialog.getByRole("button", { name: "Receber" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Essa não é a frase-senha da cópia que está na pasta.");

  const cases: [Hook["remoteFault"], RegExp][] = [
    ["schema_too_new", /salva por um FinancePlus mais novo\. Atualize o app neste computador para receber/],
    ["mismatch", /O arquivo na pasta é de outro livro/],
    ["corrupt", /não pôde ser lido/],
  ];
  for (const [fault, message] of cases) {
    await setMock(page, { remoteFault: fault });
    await dialog.getByLabel("Frase-senha", { exact: true }).fill(PASS);
    await dialog.getByRole("button", { name: "Receber" }).click();
    await expect(dialog.getByRole("alert")).toContainText(message);
  }
  await expectState(page, "Versão diferente na pasta");

  // An incomplete file is explained, and nothing changed.
  await setMock(page, { remoteFault: "incomplete" });
  await dialog.getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Receber" }).click();
  await expect(dialog.getByRole("alert")).toContainText(
    "O arquivo na pasta ainda não chegou inteiro. O programa da nuvem provavelmente ainda está sincronizando.",
  );
  await expect(dialog.getByRole("alert")).toContainText("Nada foi alterado neste computador.");
  await expectState(page, "Versão diferente na pasta");

  await setMock(page, { remoteFault: "" }); // the cloud program finished
  await dialog.getByRole("button", { name: "Tentar de novo" }).click();
  await expect(dialog).toBeHidden();
  await expectState(page, "Sincronizado");
});

test("a change of the open password on the other computer is announced", async ({ page }) => {
  await remoteChanged(page, { remotePasswordChanged: true });
  const dialog = receiveDialog(page);
  await dialog.getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Receber" }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "vale a partir da próxima vez que o livro for aberto" }),
  ).toBeVisible();
});

test("receiving with local changes is refused with the reason", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, { syncedHere: true, remote: "same", localChanges: 2 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await page.getByRole("button", { name: "Receber", exact: true }).click();
  const dialog = receiveDialog(page);
  await dialog.getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Receber" }).click();
  await expect(dialog.getByRole("alert")).toContainText(
    "Este computador tem alterações que ainda não foram enviadas. Envie primeiro.",
  );
});

// ---------- both changed ----------

async function bothChanged(page: Page, hook: Hook = {}) {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, {
    syncedHere: true,
    remote: "different",
    localChanges: 3,
    passphrase: PASS,
    remoteModifiedAt: "2026-10-22T14:30:00Z",
    ...hook,
  });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expectState(page, "Mudou nos dois lados");
}

test("in both-changed, Enviar and Receber open the choice screen with only what is certain; cancelling changes nothing", async ({
  page,
}) => {
  await bothChanged(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Mudou nos dois lados", level: 1 })).toBeVisible();
  await expect(page.getByText("O FinancePlus não junta as duas versões.")).toBeVisible();
  await expect(page.getByTestId("choice-local")).toHaveText("Alterações salvas desde a última sincronização: 3");
  await expect(page.getByTestId("choice-remote-modified")).not.toBeEmpty();

  await page.getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();
  await page.getByRole("button", { name: "Receber", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Mudou nos dois lados", level: 1 })).toBeVisible();

  // Cancelling the confirmation or the screen changes nothing.
  await page.getByRole("button", { name: "Usar a da pasta" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByRole("heading", { name: "Mudou nos dois lados", level: 1 })).toBeVisible();
  await page.getByRole("button", { name: "Cancelar", exact: true }).click();
  await expectState(page, "Mudou nos dois lados");
});

test("a livro never synced with this folder says so on the choice screen", async ({ page }) => {
  await openSyncScreen(page);
  await pick(page, "/sync/meu");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByTestId("choice-local")).toHaveText(
    "Este computador ainda não sincronizou este livro com esta pasta.",
  );
});

test("Manter a minha asks for confirmation naming what is set aside, then sends", async ({ page }) => {
  await bothChanged(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await page.getByRole("button", { name: "Manter a minha" }).click();
  const dialog = page.getByRole("dialog", { name: "Manter a sua versão?" });
  await expect(dialog).toContainText("A versão que está na pasta (modificada em");
  await expect(dialog).toContainText("fica guardada nas cópias de segurança deste livro");

  await dialog.getByLabel("Frase-senha", { exact: true }).fill("frase errada 000");
  await dialog.getByRole("button", { name: "Manter a minha" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Essa não é a frase-senha");

  await dialog.getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Manter a minha" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Sua versão foi enviada" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Sincronização", level: 1 })).toBeVisible();
  await expectState(page, "Sincronizado");
});

test("Usar a da pasta asks for confirmation, receives and the data on screen changes", async ({ page }) => {
  await bothChanged(page, { remoteName: "Pessoal (da pasta)" });
  await page.getByRole("button", { name: "Receber", exact: true }).click();
  await page.getByRole("button", { name: "Usar a da pasta" }).click();
  const dialog = page.getByRole("dialog", { name: "Usar a versão da pasta?" });
  await expect(dialog).toContainText("com 3 alterações desde a última sincronização");
  await expect(dialog).toContainText("fica guardada nas cópias de segurança deste livro");
  await dialog.getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await dialog.getByRole("button", { name: "Usar a da pasta" }).click();

  await expect(
    page.getByRole("status").filter({ hasText: "A versão deste computador ficou guardada nas cópias de segurança" }),
  ).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toContainText("Pessoal (da pasta)");
  await expectState(page, "Sincronizado", "Pessoal (da pasta)");
});

test("if the folder changed while deciding, both choices are refused and the screen reads again", async ({ page }) => {
  await bothChanged(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await page.getByRole("button", { name: "Manter a minha" }).click();
  const dialog = page.getByRole("dialog", { name: "Manter a sua versão?" });
  await dialog.getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await setMock(page, { remoteVersion: 2 }); // the cloud delivered another file meanwhile
  await dialog.getByRole("button", { name: "Manter a minha" }).click();

  await expect(page.getByRole("alert").filter({ hasText: "A pasta mudou enquanto você decidia" })).toBeVisible();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("heading", { name: "Mudou nos dois lados", level: 1 })).toBeVisible();
  await expectState(page, "Mudou nos dois lados");

  // With fresh information the choice works.
  await page.getByRole("button", { name: "Usar a da pasta" }).click();
  await page.getByRole("dialog").getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await page.getByRole("dialog").getByRole("button", { name: "Usar a da pasta" }).click();
  await expectState(page, "Sincronizado");
});

// ---------- remembering and changing the frase-senha ----------

const toast = (page: Page, text: string | RegExp) => page.getByRole("status").filter({ hasText: text });

/** First send, remembering the frase-senha; leaves the livro synced. */
async function firstSendRemembering(page: Page) {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const dialog = await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  const remember = dialog.getByLabel("Lembrar neste computador");
  await expect(remember).not.toBeChecked(); // off by default
  await remember.check();
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expectState(page, "Sincronizado");
}

async function localChanges(page: Page, n = 2) {
  await setMock(page, { localChanges: n });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expectState(page, "Alterações não enviadas");
}

test("a remembered frase-senha sends and receives without a dialog, and can be forgotten", async ({ page }) => {
  await firstSendRemembering(page);
  const card = page.getByTestId("sync-passphrase-card");
  await expect(card).toContainText("Este computador lembra a frase-senha");
  await expect(card).toContainText(
    "Sem a frase-senha, a cópia na pasta não pode ser aberta por ninguém, nem por você.",
  );
  await localChanges(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(toast(page, "Livro enviado para a pasta").last()).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expectState(page, "Sincronizado");

  // Receiving also uses the remembered frase-senha.
  await setMock(page, { remote: "different", localChanges: 0 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expectState(page, "Versão diferente na pasta");
  await page.getByRole("button", { name: "Receber", exact: true }).click();
  await expect(toast(page, "Livro recebido da pasta")).toBeVisible();
  await expect(page.getByRole("dialog")).toHaveCount(0);

  // It can be forgotten, and then it is asked again.
  await page.getByRole("button", { name: "Esquecer neste computador" }).click();
  await expect(toast(page, "Este computador esqueceu a frase-senha")).toBeVisible();
  await expect(card).toContainText("Este computador não lembra a frase-senha");
  await expect(page.getByRole("button", { name: "Esquecer neste computador" })).toHaveCount(0);
  await localChanges(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Enviar o livro para a pasta" })).toBeVisible();
});

test("a frase-senha that was not remembered is asked every time, and without a password vault the option is disabled and says why", async ({
  page,
}) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await setMock(page, { keyring: false });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  const first = page.getByRole("dialog", { name: "Criar a cópia na pasta" });
  await expect(first.getByLabel("Lembrar neste computador")).toBeDisabled();
  await expect(first.getByTestId("sync-no-vault")).toHaveText(
    "Este computador não oferece um cofre de senhas; a frase-senha será pedida a cada vez.",
  );
  await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  await first.getByRole("button", { name: "Enviar" }).click();
  await expectState(page, "Sincronizado"); // sync still works
  await expect(page.getByTestId("sync-passphrase-card")).toContainText("Este computador não lembra a frase-senha");
  await localChanges(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Enviar o livro para a pasta" })).toBeVisible();
});

test("a remembered frase-senha that was changed on the other computer is asked again, and the new one replaces it", async ({
  page,
}) => {
  await firstSendRemembering(page);
  await setMock(page, { passphrase: "frase trocada no outro" });
  await localChanges(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();

  const dialog = page.getByRole("dialog", { name: "Enviar o livro para a pasta" });
  await expect(dialog.getByTestId("sync-reask")).toHaveText(
    "A frase-senha pode ter sido trocada no outro computador. Digite a frase-senha atual.",
  );
  await expect(dialog.getByLabel("Lembrar neste computador")).toBeChecked();
  await typePassphrase(page, "Enviar o livro para a pasta", "frase trocada no outro");
  await dialog.getByRole("button", { name: "Enviar" }).click();
  await expect(dialog).toBeHidden();
  await expectState(page, "Sincronizado");

  // The new one is now the remembered one: no dialog.
  await localChanges(page, 1);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expectState(page, "Sincronizado");
});

test("changing the frase-senha: checks the current one, sends, and keeps the remembered entry in step", async ({
  page,
}) => {
  await openSyncScreen(page);
  await pick(page, "/sync/pessoal");
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await typePassphrase(page, "Criar a cópia na pasta", PASS, PASS);
  await page.getByRole("dialog").getByRole("button", { name: "Enviar" }).click(); // not remembered
  await expectState(page, "Sincronizado");

  await page.getByRole("button", { name: "Trocar a frase-senha…" }).click();
  const dialog = page.getByRole("dialog", { name: "Trocar a frase-senha" });
  await expect(dialog).toContainText("Sem a frase-senha, a cópia na pasta não pode ser aberta por ninguém");
  await dialog.getByLabel("Frase-senha atual").fill("não é essa frase");
  await dialog.getByLabel("Nova frase-senha", { exact: true }).fill("uma frase nova bem longa");
  await dialog.getByLabel("Repita a nova frase-senha").fill("outra coisa qualquer");
  await dialog.getByRole("button", { name: "Trocar e enviar" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("As duas frases-senha não são iguais.");

  await dialog.getByLabel("Repita a nova frase-senha").fill("uma frase nova bem longa");
  await dialog.getByRole("button", { name: "Trocar e enviar" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Essa não é a frase-senha da cópia que está na pasta");

  await dialog.getByLabel("Frase-senha atual").fill(PASS);
  await dialog.getByLabel("Lembrar neste computador").check();
  await dialog.getByRole("button", { name: "Trocar e enviar" }).click();
  await expect(dialog).toBeHidden();
  await expect(toast(page, "Frase-senha trocada e livro enviado")).toBeVisible();
  await expect(page.getByTestId("sync-passphrase-card")).toContainText("Este computador lembra a frase-senha");

  // The new one works from now on, without a dialog.
  await localChanges(page);
  await page.getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expectState(page, "Sincronizado");
});

test("changing with a remembered frase-senha does not ask for the current one, and is not offered while the folder has another version", async ({
  page,
}) => {
  await firstSendRemembering(page);
  await page.getByRole("button", { name: "Trocar a frase-senha…" }).click();
  const dialog = page.getByRole("dialog", { name: "Trocar a frase-senha" });
  await expect(dialog.getByTestId("sync-change-using-remembered")).toBeVisible();
  await expect(dialog.getByLabel("Frase-senha atual")).toHaveCount(0);
  await dialog.getByLabel("Nova frase-senha", { exact: true }).fill("a frase que passa a valer");
  await dialog.getByLabel("Repita a nova frase-senha").fill("a frase que passa a valer");
  await dialog.getByRole("button", { name: "Trocar e enviar" }).click();
  await expect(dialog).toBeHidden();

  await setMock(page, { remote: "different", localChanges: 0 });
  await page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expectState(page, "Versão diferente na pasta");
  await expect(page.getByRole("button", { name: "Trocar a frase-senha…" })).toBeDisabled();
});
