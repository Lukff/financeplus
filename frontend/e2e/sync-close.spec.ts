import { expect, test, type Page } from "@playwright/test";
import { openLedger } from "./helpers";

const PASS = "frase de teste 123";

type Mock = { set(h: unknown): void };
const setMock = (page: Page, hook: Record<string, unknown>) =>
  page.evaluate((h) => (globalThis as unknown as { __mockSync: Mock }).__mockSync.set(h), hook);

/** Turns sync on for "Pessoal" through the real screen and, if asked, makes it synced with changes. */
async function synced(page: Page, hook: Record<string, unknown> = { syncedHere: true, remote: "same", localChanges: 2, passphrase: PASS }) {
  await openLedger(page);
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/sync/pessoal"));
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();
  await expect(page.getByTestId("sync-state")).toBeVisible();
  await setMock(page, hook);
}

const switchLedger = (page: Page) => page.getByRole("button", { name: /Trocar de livro/ }).click();
const quit = (page: Page) => page.evaluate(() => window.dispatchEvent(new Event("mock:app-closing")));
const quits = (page: Page) => page.evaluate(() => (globalThis as { __mockQuits?: number }).__mockQuits ?? 0);
const dialog = (page: Page) => page.getByRole("dialog", { name: "Enviar as alterações deste livro para a pasta antes de fechar?" });

test("nothing is asked when there is nothing to send, sync is off, or the setting is off", async ({ page }) => {
  await openLedger(page); // sync off
  await switchLedger(page);
  await expect(page.getByRole("button", { name: "Abrir o livro Pessoal" })).toBeVisible();

  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await page.evaluate(() => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = "/sync/pessoal"));
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();
  await setMock(page, { syncedHere: true, remote: "same", localChanges: 0 }); // in step
  await switchLedger(page);
  await expect(dialog(page)).toHaveCount(0);

  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await setMock(page, { localChanges: 3 });
  await page.getByRole("checkbox", { name: /Perguntar ao fechar/ }).uncheck(); // setting off
  await switchLedger(page);
  await expect(dialog(page)).toHaveCount(0);
});

test("Fechar sem enviar closes without sending, Cancelar leaves everything open", async ({ page }) => {
  await synced(page);
  await switchLedger(page);
  await expect(dialog(page)).toBeVisible();
  await dialog(page).getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();

  await switchLedger(page);
  await dialog(page).getByRole("button", { name: "Fechar sem enviar" }).click();
  await expect(page.getByRole("button", { name: "Abrir o livro Pessoal" })).toBeVisible();
});

test("Enviar asks the frase-senha, sends and then closes", async ({ page }) => {
  await synced(page);
  await switchLedger(page);
  await dialog(page).getByLabel("Frase-senha", { exact: true }).fill("frase errada 000");
  await dialog(page).getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("Essa não é a frase-senha");
  // The window stays open and offers to close anyway.
  await expect(dialog(page).getByRole("button", { name: "Fechar mesmo assim" })).toBeVisible();

  await dialog(page).getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await dialog(page).getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("button", { name: "Abrir o livro Pessoal" })).toBeVisible();
  await expect(dialog(page)).toHaveCount(0);
});

test("when both sides changed, Enviar opens the choice screen and the close is cancelled", async ({ page }) => {
  await synced(page, { syncedHere: true, remote: "different", localChanges: 2, passphrase: PASS });
  await switchLedger(page);
  await dialog(page).getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Mudou nos dois lados", level: 1 })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Navegação principal" })).toBeVisible();
});

test("quitting asks the same question and quits only after the decision", async ({ page }) => {
  await synced(page);
  await quit(page);
  await expect(dialog(page)).toBeVisible();
  expect(await quits(page)).toBe(0);
  await dialog(page).getByRole("button", { name: "Cancelar" }).click();
  expect(await quits(page)).toBe(0);

  await quit(page);
  await dialog(page).getByRole("button", { name: "Fechar sem enviar" }).click();
  await expect.poll(() => quits(page)).toBe(1);
});

test("quitting with nothing to send quits at once", async ({ page }) => {
  await openLedger(page);
  await quit(page);
  await expect.poll(() => quits(page)).toBe(1);
  await expect(dialog(page)).toHaveCount(0);
});

test("a send error is shown and Fechar mesmo assim then closes", async ({ page }) => {
  await synced(page);
  await setMock(page, { folderGone: true });
  await switchLedger(page);
  await dialog(page).getByLabel("Frase-senha", { exact: true }).fill(PASS);
  await dialog(page).getByRole("button", { name: "Enviar", exact: true }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("Não foi possível abrir essa pasta");
  await dialog(page).getByRole("button", { name: "Fechar mesmo assim" }).click();
  await expect(page.getByRole("button", { name: "Abrir o livro Pessoal" })).toBeVisible();
});
