import { expect, test, type Page } from "@playwright/test";
import { openLedger } from "./helpers";

// The shared chart components (M5-S1) on the dev page (#/dev/componentes): they render in the
// current theme and forced dark, expose the same data as a table, and answer to the keyboard.

async function openCharts(page: Page) {
  await openLedger(page);
  await page.evaluate(() => {
    window.location.hash = "/dev/componentes";
  });
  const panel = page.getByTestId("charts-current");
  await expect(panel).toBeVisible();
  return panel;
}

test("every chart renders in the current theme and in dark", async ({ page }) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(String(e)));
  const current = await openCharts(page);
  const dark = page.getByTestId("charts-dark");

  for (const panel of [current, dark]) {
    // LayerChart draws SVG: bars (col chart + stacked), the line/area and the stepped line.
    await expect(panel.locator(".lc-bars-bar").first()).toBeAttached();
    await expect(panel.locator("path.lc-spline-path, .lc-area-line").first()).toBeAttached();
    expect(await panel.locator(".lc-root-container").count()).toBeGreaterThanOrEqual(4);
    await expect(panel.getByRole("heading", { name: "Gastos por tag", exact: true })).toBeVisible();
    // The text legend names the series.
    await expect(panel.getByRole("list", { name: "Legenda" }).first()).toContainText("Recebi");
    // Empty and loading states.
    await expect(panel.getByText("Nada para mostrar neste período")).toBeVisible();
    await expect(panel.getByRole("status").first()).toBeAttached();
  }

  // The dark panel really uses the dark tokens (--bg of the dark theme).
  const bg = await page.evaluate(() => getComputedStyle(document.querySelector('[data-testid="charts-dark"]')!).backgroundColor);
  expect(bg).toBe("rgb(22, 19, 30)");
  expect(errors).toEqual([]);
});

test("a chart card toggles to the same data as a table and back", async ({ page }) => {
  const panel = await openCharts(page);
  const card = panel.locator("section.card").filter({ has: page.getByRole("heading", { name: "Recebi e gastei" }) });

  await expect(card.locator(".lc-bars-bar").first()).toBeAttached();
  await card.getByRole("button", { name: "Ver como tabela" }).click();

  const table = card.getByRole("table", { name: "Recebi e gastei" });
  await expect(table).toBeVisible();
  await expect(card.locator(".lc-bars-bar")).toHaveCount(0);
  await expect(table.getByRole("columnheader")).toHaveText(["Mês", "Recebi", "Gastei"]);
  await expect(table.getByRole("row")).toHaveCount(7); // header + 6 months
  await expect(table.getByRole("row", { name: /^mai/ })).toContainText("R$ 5.200,00");

  await card.getByRole("button", { name: "Ver como gráfico" }).click();
  await expect(card.locator(".lc-bars-bar").first()).toBeAttached();
  await expect(table).toBeHidden();
});

test("the stacked chart table adds a total and the ranked list a share", async ({ page }) => {
  const panel = await openCharts(page);

  const stacked = panel.locator("section.card").filter({ has: page.getByRole("heading", { name: "Gastos por tag, mês a mês" }) });
  await stacked.getByRole("button", { name: "Ver como tabela" }).click();
  await expect(stacked.getByRole("columnheader").last()).toHaveText("Total");

  const ranked = panel.locator("section.card").filter({ has: page.getByRole("heading", { name: "Gastos por tag", exact: true }) });
  await ranked.getByRole("button", { name: "Ver como tabela" }).click();
  await expect(ranked.getByRole("columnheader")).toHaveText(["Item", "Valor", "Parte do total"]);
  await expect(ranked.getByRole("row", { name: /^Mercado/ })).toContainText("45,4%");
});

test("the keyboard reaches rows and categories and picks them", async ({ page }) => {
  const panel = await openCharts(page);

  // Ranked list: rows are buttons; the arrows move between them; Enter picks.
  const first = panel.getByRole("button", { name: /^Mercado: R\$ 9\.380,00/ });
  await first.focus();
  await page.keyboard.press("ArrowDown");
  await expect(panel.getByRole("button", { name: /^Lazer:/ })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(panel.getByText("Escolhido: leisure").first()).toBeVisible();

  // Columns: one Tab stop; the arrows walk the months and announce them; Enter picks the month.
  const chart = panel.getByRole("group", { name: /^Recebi e gastei\./ });
  await chart.focus();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await expect(chart.locator("p[aria-live]")).toHaveText("jun: Recebi R$ 5.200,00, Gastei R$ 4.680,00");
  await page.keyboard.press("Enter");
  await expect(panel.getByText("Escolhido: 2026-06").first()).toBeVisible();
});

// The chart tooltip has one surface: LayerChart's own container must not paint a dark frame
// around our card (seen in the real window on 12/11/2026). Moved here from tag-colors.spec.ts (T11):
// the dev page has deterministic data, and the test waits for the bars, then retries the focus and
// the key (the frame ignores keys until LayerChart has measured its container).
test("the chart tooltip has no dark frame around its card", async ({ page }) => {
  const panel = await openCharts(page);
  const frame = panel.getByRole("group", { name: /^Recebi e gastei\./ });
  await expect(frame.locator(".lc-bars-bar").first()).toBeAttached();
  // LayerChart may mount the tooltip outside the frame: look on the page, where only the focused chart shows one.
  const card = page.locator(".lc-tooltip-content");
  await expect(async () => {
    await frame.focus();
    await page.keyboard.press("ArrowRight");
    await expect(card).toBeVisible({ timeout: 500 });
  }).toPass();
  const surface = card.locator("xpath=..");
  await expect(surface).toHaveCSS("background-color", "rgba(0, 0, 0, 0)");
  await expect(surface).toHaveCSS("box-shadow", "none");
  await expect(surface).toHaveCSS("padding", "0px");
});
