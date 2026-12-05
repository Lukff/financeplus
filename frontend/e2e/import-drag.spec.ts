import { expect, test, type Page } from "@playwright/test";
import { fileURLToPath } from "node:url";
import { ACCOUNT, createChecking, goTo, openLedger, samplePath } from "./helpers";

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

test.beforeEach(async ({ page }) => {
  await openLedger(page);
  // The app's window does not use the runtime's file drop; the mock build has no Go side to say so.
  await page.evaluate(() => {
    const host = window as unknown as { _wails?: { flags?: Record<string, unknown> } };
    host._wails ??= {};
    host._wails.flags = { ...host._wails.flags, enableFileDrop: false };
  });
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
