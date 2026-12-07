import { expect, test, type Page } from "@playwright/test";
import { fileURLToPath } from "node:url";
import { ACCOUNT, createChecking, goTo, openLedger, sample, samplePath } from "./helpers";

// A real drag from outside the page: unlike a dispatched event, it is only dropped where the page,
// after the Wails runtime's own listeners, leaves a drop effect other than "none".

async function dragFileOnto(page: Page, selector: string, name: string) {
  const box = await page.locator(selector).boundingBox();
  if (!box) throw new Error(`nothing to drop on: ${selector}`);
  const at = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  const data = {
    items: [],
    files: [fileURLToPath(samplePath(name))],
    dragOperationsMask: 1,
  };
  const session = await page.context().newCDPSession(page);
  for (const type of ["dragEnter", "dragOver", "dragOver", "drop"] as const) {
    await session.send("Input.dispatchDragEvent", { type, ...at, data });
  }
  await session.detach();
}

// The Wails flag the shell sets when it takes file drops itself.
const setShellDrops = (page: Page, on: boolean) =>
  page.evaluate((on) => {
    const host = window as unknown as { _wails?: { flags?: Record<string, unknown> } };
    host._wails ??= {};
    host._wails.flags = { ...host._wails.flags, enableFileDrop: on };
  }, on);

test.beforeEach(async ({ page }) => {
  await openLedger(page);
  // The app's window does not use the runtime's file drop; the mock build has no Go side to say so.
  await setShellDrops(page, false);
  await createChecking(page, "Nubank");
});

test("a file dragged onto any screen can be dropped", async ({ page }) => {
  await goTo(page, "Planejar");
  await dragFileOnto(page, "main", ACCOUNT);
  await expect(page.getByTestId("drop-file-name")).toHaveText(ACCOUNT);
});

test("a file dragged onto the importer's zone can be dropped", async ({ page }) => {
  await goTo(page, "Importar");
  await dragFileOnto(page, "[data-testid=dropzone]", ACCOUNT);
  await expect(page.getByTestId("file-name")).toHaveText(ACCOUNT);
});

// Linux: the shell receives the drop, and the page only sees a list of URIs passing over.
test.describe("with the shell taking drops", () => {
  test.beforeEach(({ page }) => setShellDrops(page, true));

  const dragUris = (page: Page, selector: string) =>
    page.locator(selector).evaluate((element) => {
      const dataTransfer = new DataTransfer();
      dataTransfer.setData("text/uri-list", "file:///tmp/extrato.ofx");
      const event = new DragEvent("dragover", { dataTransfer, bubbles: true, cancelable: true });
      element.dispatchEvent(event);
      return event.defaultPrevented;
    });

  const drop = (page: Page, detail: object) =>
    page.evaluate((detail) => window.dispatchEvent(new CustomEvent("mock:file-dropped", { detail })), detail);

  const statement = () => ({ name: ACCOUNT, data: sample(ACCOUNT).toString("base64") });

  test("a drop on another screen offers the import", async ({ page }) => {
    await goTo(page, "Planejar");
    expect(await dragUris(page, "main")).toBe(true);
    await expect(page.getByTestId("drop-overlay")).toBeVisible();
    await drop(page, statement());
    await expect(page.getByTestId("drop-file-name")).toHaveText(ACCOUNT);
  });

  test("a drop on the importer reads the file", async ({ page }) => {
    await goTo(page, "Importar");
    expect(await dragUris(page, "[data-testid=dropzone]")).toBe(true);
    await drop(page, statement());
    await expect(page.getByTestId("file-name")).toHaveText(ACCOUNT);
  });

  test("a drop behind another tab of the importer is ignored", async ({ page }) => {
    await goTo(page, "Importar");
    await page.getByRole("tab", { name: "Histórico" }).click();
    await drop(page, statement());
    // The file would be read at once; give it the time to show up if it were.
    await page.waitForTimeout(500);
    await page.getByRole("tab", { name: "Importar" }).click();
    await expect(page.getByTestId("dropzone")).toBeVisible();
    await expect(page.getByTestId("file-name")).toHaveCount(0);
  });

  test("a file that cannot be read says so", async ({ page }) => {
    await goTo(page, "Planejar");
    await drop(page, { name: ACCOUNT, data: "", error: { code: "file_unreadable" } });
    await expect(page.getByTestId("drop-overlay").getByRole("alert")).toBeVisible();
    await expect(page.getByRole("button", { name: "Continuar" })).toHaveCount(0);
  });

  test("a link dragged inside the page is not a file", async ({ page }) => {
    await goTo(page, "Planejar");
    await page.evaluate(() => window.dispatchEvent(new DragEvent("dragstart")));
    expect(await dragUris(page, "main")).toBe(false);
    await expect(page.getByTestId("drop-overlay")).toHaveCount(0);
  });
});
