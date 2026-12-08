import { expect, test, type Page } from "@playwright/test";
import { openLedger } from "./helpers";

const NOTICE = "Há uma versão nova: 9.9.0.";

async function latestIs(page: Page, state: "newer" | "offline") {
  await page.addInitScript((s) => ((globalThis as { __mockUpdate?: string }).__mockUpdate = s), state);
}

const opened = (page: Page) =>
  page.evaluate(() => (globalThis as { __mockOpenedReleases?: string[] }).__mockOpenedReleases ?? []);

async function openSettings(page: Page) {
  await openLedger(page);
  await page.evaluate(() => (window.location.hash = "/configuracoes?aba=computador"));
  return page.getByTestId("settings-about");
}

test("a newer version is announced when the app opens and leads to its page", async ({ page }) => {
  await latestIs(page, "newer");
  await page.goto("/");
  const notice = page.getByRole("status").filter({ hasText: NOTICE });
  await expect(notice).toBeVisible();
  await notice.getByRole("button", { name: "Ver versão" }).click();
  await expect(notice).toBeHidden();
  expect(await opened(page)).toEqual(["9.9.0"]);
});

for (const state of ["offline", undefined] as const) {
  test(`opening says nothing when ${state ?? "up to date"}`, async ({ page }) => {
    if (state) await latestIs(page, state);
    await openLedger(page);
    await expect(page.getByRole("status").filter({ hasText: /vers[ãa]o|verificar/ })).toHaveCount(0);
    await expect(page.getByRole("alert")).toHaveCount(0);
  });
}

test("asking in Configurações says up to date", async ({ page }) => {
  const about = await openSettings(page);
  await about.getByRole("button", { name: "Verificar se há versão nova" }).click();
  await expect(about.getByTestId("update-result")).toHaveText("Você está na versão mais recente.");
  await expect(about.getByRole("button", { name: "Abrir a página da versão" })).toHaveCount(0);
});

test("asking in Configurações offers the page of a newer version", async ({ page }) => {
  await latestIs(page, "newer");
  const about = await openSettings(page);
  await about.getByRole("button", { name: "Verificar se há versão nova" }).click();
  await expect(about.getByTestId("update-result")).toHaveText(NOTICE);
  await about.getByRole("button", { name: "Abrir a página da versão" }).click();
  expect(await opened(page)).toEqual(["9.9.0"]);
});

test("asking offline explains it without a raw error", async ({ page }) => {
  await latestIs(page, "offline");
  const about = await openSettings(page);
  await about.getByRole("button", { name: "Verificar se há versão nova" }).click();
  await expect(about.getByTestId("update-result")).toHaveText(
    "Não foi possível verificar. Confira a conexão com a internet e tente de novo.",
  );
  await expect(about.getByTestId("update-result")).toHaveClass(/fp-hint--error/);
});

test("the check on opening is on by default and stays off once turned off", async ({ page }) => {
  await latestIs(page, "newer");
  const about = await openSettings(page);
  const toggle = about.getByRole("switch", { name: "Verificar ao abrir o app" });
  await expect(toggle).toBeChecked();
  await toggle.uncheck();
  await page.reload();
  await expect(page.getByRole("button", { name: "Abrir o perfil Pessoal" })).toBeVisible();
  await expect(page.getByText(NOTICE)).toHaveCount(0);
});
