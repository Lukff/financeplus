import { expect, test, type Page } from "@playwright/test";
import { ACCOUNT, createChecking, goTo, openLedger, openRegister, sample } from "./helpers";

// UX1-S15: Importar left the sidebar. Four doors lead to it: the Contas list, an account's register,
// Início, and a file dropped on the window. The queue count is the same everywhere it is shown.

const nav = (page: Page) => page.getByRole("navigation", { name: "Navegação principal" });
const importer = (page: Page) => page.getByRole("heading", { level: 1, name: "Importar extrato" });

async function dataTransferOf(page: Page, name: string, content: Buffer) {
  const b64 = content.toString("base64");
  return page.evaluateHandle(
    ({ name, b64 }) => {
      const dt = new DataTransfer();
      dt.items.add(new File([Uint8Array.from(atob(b64), (c) => c.charCodeAt(0))], name));
      return dt;
    },
    { name, b64 },
  );
}

/** Dispatches a drop of a file on a screen (it bubbles to the window), like dragging it from the file manager. */
async function dropOnWindow(page: Page, name: string, content: Buffer) {
  await page.locator("main").dispatchEvent("drop", { dataTransfer: await dataTransferOf(page, name, content) });
}

/** Drops the sample on the importer's own zone. */
async function dropOnFlow(page: Page) {
  await page.locator(".flow").dispatchEvent("drop", { dataTransfer: await dataTransferOf(page, ACCOUNT, sample(ACCOUNT)) });
  await expect(page.getByTestId("file-name")).toHaveText(ACCOUNT);
}

/** Imports the sample into the account with nothing tagged, so the whole file waits for review. */
async function importUntagged(page: Page, account: string) {
  await openRegister(page, account);
  await page.getByRole("button", { name: "Importar extrato" }).click();
  await dropOnFlow(page);
  await page.getByRole("button", { name: "Revisar lançamentos" }).click();
  await page.getByRole("button", { name: /^Importar \d+ lançamentos?$/ }).click();
  await expect(page.getByRole("heading", { name: `Extrato de ${account}` })).toBeVisible();
}

test.beforeEach(async ({ page }) => {
  await openLedger(page);
});

test("door 1: Contas has the button with I; the importer's back arrow returns and Contas stays marked", async ({ page }) => {
  await createChecking(page, "Nubank");
  await goTo(page, "Contas");
  const button = page.getByRole("button", { name: "Importar extrato" });
  await expect(button.locator("kbd")).toHaveText("I");

  await button.click();
  await expect(importer(page)).toBeVisible();
  await expect(page).toHaveURL(/#\/importar$/);
  await expect(nav(page).getByRole("link", { name: "Contas" })).toHaveAttribute("aria-current", "page");
  await expect(page.getByRole("tab")).toHaveText(["Importar", "A revisar", "Histórico"]);
  await expect(page.getByLabel("Em qual conta entra?")).toHaveCount(0); // no file yet: the importer behaves as before

  await page.getByRole("button", { name: "Voltar para Contas" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Contas" })).toBeVisible();

  await page.keyboard.press("i");
  await expect(importer(page)).toBeVisible();
});

test("door 2: the register's button opens the importer with that account chosen", async ({ page }) => {
  await createChecking(page, "Nubank");
  await createChecking(page, "Reserva");
  await openRegister(page, "Reserva");
  await page.getByRole("button", { name: "Importar extrato" }).click();
  await expect(page).toHaveURL(/#\/importar\?conta=\d+$/);
  await expect(page.getByRole("button", { name: "Voltar para Contas" })).toBeVisible();

  await dropOnFlow(page);
  await expect(page.getByLabel("Em qual conta entra?").locator("option:checked")).toHaveText("Reserva");
  await expect(page.getByRole("button", { name: "Revisar lançamentos" })).toBeEnabled();
});

test("door 3: Início invites an empty livro to import and shows the queue strip only with a queue", async ({ page }) => {
  await createChecking(page, "Nubank");
  await goTo(page, "Início");
  await expect(page.getByTestId("home-start")).toContainText("Comece trazendo o extrato do seu banco");
  await expect(page.getByTestId("home-queue-strip")).toHaveCount(0);

  await page.getByRole("button", { name: "Prefiro lançar à mão" }).click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");

  await page.getByTestId("home-start").getByRole("button", { name: "Importar extrato" }).click();
  await expect(importer(page)).toBeVisible();
  await page.getByRole("button", { name: "Voltar para Início" }).click();
  await expect(page.getByTestId("home-start")).toBeVisible();

  await importUntagged(page, "Nubank");
  await goTo(page, "Início");
  await expect(page.getByTestId("home-start")).toHaveCount(0);
  await expect(page.getByTestId("home-queue-strip")).toContainText(/\d+ lançamentos estão esperando tags/);
  await page.getByTestId("home-queue-strip").getByRole("link", { name: "Revisar agora" }).click();
  await expect(page).toHaveURL(/#\/importar\?aba=revisar$/);
});

test("the queue count agrees between the account row, the sidebar, the Início strip and the A revisar tab", async ({ page }) => {
  await createChecking(page, "Nubank");
  await createChecking(page, "Reserva");
  await importUntagged(page, "Nubank");

  await goTo(page, "Contas");
  const row = page.locator("li.fp-acc").filter({ hasText: "Nubank" }).getByText(/\d+ a revisar/);
  const n = Number((await row.innerText()).match(/\d+/)![0]);
  expect(n).toBeGreaterThan(0);
  await expect(page.locator("li.fp-acc").filter({ hasText: "Reserva" }).getByText(/a revisar/)).toHaveCount(0);
  await expect(nav(page).getByRole("link", { name: "Contas" }).locator(".fp-count")).toHaveText(String(n));

  await goTo(page, "Início");
  await expect(page.getByTestId("home-queue-strip")).toContainText(`${n} lançamentos estão esperando tags`);

  await goTo(page, "Contas");
  await row.click();
  await expect(page.getByRole("tab", { name: `A revisar (${n})` })).toHaveAttribute("aria-selected", "true");
  await expect(nav(page).getByRole("link", { name: "Contas" })).toHaveAttribute("aria-current", "page");
});

test("door 4: a file dropped on any screen asks for the account and opens the importer with it", async ({ page }) => {
  await createChecking(page, "Nubank");
  await createChecking(page, "Reserva");
  await goTo(page, "Planejar");

  await dropOnWindow(page, ACCOUNT, sample(ACCOUNT));
  const overlay = page.getByTestId("drop-overlay");
  await expect(overlay).toContainText("Solte para importar");
  await expect(page.getByTestId("drop-file-name")).toHaveText(ACCOUNT);
  await overlay.getByLabel("Em qual conta?").selectOption({ label: "Reserva" });
  await overlay.getByRole("button", { name: "Continuar" }).click();

  await expect(importer(page)).toBeVisible();
  await expect(page.getByTestId("file-name")).toHaveText(ACCOUNT);
  await expect(page.getByLabel("Em qual conta entra?").locator("option:checked")).toHaveText("Reserva");
  await expect(page.getByRole("button", { name: "Voltar para Planejar" })).toBeVisible();
});

test("door 4: Esc cancels the drop, and a file drop is never left to the webview", async ({ page }) => {
  await createChecking(page, "Nubank");
  await dropOnWindow(page, ACCOUNT, sample(ACCOUNT));
  await expect(page.getByTestId("drop-overlay")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("drop-overlay")).toHaveCount(0);

  // On the importer, outside its zone, nothing uses the drop but the webview must not open the file either.
  await goTo(page, "Importar");
  const prevented = await page.evaluate(() => {
    const dt = new DataTransfer();
    dt.items.add(new File(["x"], "a.ofx"));
    const event = new DragEvent("drop", { dataTransfer: dt, bubbles: true, cancelable: true });
    document.querySelector("h1")!.dispatchEvent(event);
    return event.defaultPrevented;
  });
  expect(prevented).toBe(true);
  await expect(page.getByTestId("drop-overlay")).toHaveCount(0);
});

test("at 1440x900 the amount shares the name's line on a row with a queue badge", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await createChecking(page, "Nubank", "10000");
  await importUntagged(page, "Nubank");
  await goTo(page, "Contas");
  const row = page.locator("li.fp-acc").filter({ hasText: "Nubank" });
  await expect(row.getByTestId(/account-queue-/)).toBeVisible();
  const mid = async (loc: ReturnType<typeof row.locator>) => {
    const b = (await loc.boundingBox())!;
    return b.y + b.height / 2;
  };
  const name = await mid(row.getByRole("link", { name: /^Abrir/ }));
  expect(Math.abs((await mid(row.locator(".amount"))) - name)).toBeLessThan(4);
  expect(Math.abs((await mid(row.getByRole("button", { name: "Mais ações: Nubank", exact: true }))) - name)).toBeLessThan(4);
  expect((await row.boundingBox())!.height).toBeLessThan(50);
});
