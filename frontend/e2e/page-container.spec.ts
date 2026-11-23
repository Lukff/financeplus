import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, openRegister } from "./helpers";

// One page container: every screen's title starts at the same x and y across window widths.

const ROUTES = ["Início", "Contas", "Importar", "Planejar", "Relatórios", "Organizar", "Configurações"];
// 1024 and 2560 bracket the widths in between: the title position is one CSS container.
const WIDTHS = [1024, 2560];

let lastTitle = "";

async function titleBox(page: Page) {
  const read = () =>
    page
      .locator("main h1")
      .first()
      .evaluate((el) => {
        // Inner screens place a back link in the page head above the title, not inside h1.
        const r = (el.closest("header") ?? el).getBoundingClientRect();
        return { x: r.left, y: r.top };
      })
      .catch(() => ({ x: 0, y: 0 }));
  // The screen swaps on navigation: wait for a title that is attached and laid out.
  let box = { x: 0, y: 0 };
  await expect
    .poll(async () => {
      // Still the previous screen's title: the navigation has not swapped the screen yet.
      if (
        (await page
          .locator("main h1")
          .first()
          .textContent()
          .catch(() => "")) === lastTitle
      )
        return false;
      const a = await read();
      const b = await read();
      box = b;
      return a.x > 0 && a.x === b.x && a.y === b.y;
    })
    .toBe(true);
  lastTitle = (await page.locator("main h1").first().textContent()) ?? "";
  return box;
}

for (const width of WIDTHS) {
  test(`every screen's title starts in the same place at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });

    const seen: Record<string, { x: number; y: number }> = {};
    for (const name of ROUTES) {
      await goTo(page, name);
      seen[name] = await titleBox(page);
    }
    await openRegister(page, "Nubank");
    seen["Extrato"] = await titleBox(page);

    const first = seen[ROUTES[0]];
    for (const [name, box] of Object.entries(seen)) {
      expect(Math.abs(box.x - first.x), `${name} x`).toBeLessThanOrEqual(1);
      expect(Math.abs(box.y - first.y), `${name} y`).toBeLessThanOrEqual(1);
    }
  });
}

test("the page is centered in the main area and keeps a readable line length on a 2560px window", async ({ page }) => {
  await page.setViewportSize({ width: 2560, height: 1000 });
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });
  const margins = await page.locator(".fp-page").evaluate((el) => {
    const main = el.closest("main")!.getBoundingClientRect();
    const r = el.getBoundingClientRect();
    return { left: r.left - main.left, right: main.right - r.right };
  });
  expect(Math.abs(margins.left - margins.right)).toBeLessThanOrEqual(1);

  // The work screens (here the register) keep a readable line length too.
  await openRegister(page, "Nubank");
  const width = await page.locator(".fp-page").evaluate((el) => el.getBoundingClientRect().width);
  expect(width).toBeLessThanOrEqual(1280);
});

test('the "Hora" column appears only when some listed entry has a time', async ({ page }) => {
  await page.setViewportSize({ width: 1600, height: 900 });
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }] });

  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("5000");
  await page.getByLabel("Descrição").fill("Almoço");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await openRegister(page, "Nubank");
  await expect(page.getByRole("row").filter({ hasText: "Almoço" })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Hora", exact: true })).toHaveCount(0);

  await page.keyboard.press("g");
  await page.getByLabel("Quanto").fill("1250");
  await page.getByLabel("Descrição").fill("Café");
  await page.getByText("Mais detalhes").click();
  await page.getByLabel("Hora (opcional)").fill("09:30");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByRole("columnheader", { name: "Hora", exact: true })).toHaveCount(1);
});
