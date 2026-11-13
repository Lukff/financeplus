import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, openFilters } from "./helpers";

/** A ledger with one account and two tags, on the Relatórios screen. */
async function openReports(page: Page) {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 100000 }], tags: [{ name: "Casa" }, { name: "Lazer" }] });
  await goTo(page, "Relatórios");
  await expect(page.getByRole("heading", { name: "Relatórios", level: 1 })).toBeVisible();
}

const filters = (page: Page) => page.getByTestId("report-filters");
const tab = (page: Page, name: string) => page.getByRole("tab", { name, exact: true });
const hash = (page: Page) => new URL(page.url()).hash;

test("the shell has the four tabs; Caixa has its own controls instead of the shared filters", async ({ page }) => {
  await page.setViewportSize({ width: 1400, height: 900 });
  await openReports(page);
  await expect(page).toHaveURL(/#\/relatorios$/);
  for (const name of ["Gastos", "Comparar tags", "Patrimônio", "Caixa"]) await expect(tab(page, name)).toBeVisible();
  await expect(tab(page, "Gastos")).toHaveAttribute("aria-selected", "true");
  await expect(page.getByTestId("report-panel")).toContainText("Nenhum gasto neste período");
  await expect(filters(page).getByLabel("Período")).toHaveValue("12-meses");
  await expect(page.getByRole("button", { name: "Limpar filtros" })).toHaveCount(0);

  // The filter labels share one line and the controls share another (ui-fixes).
  const tops = await filters(page).locator(".fp-label").evaluateAll((els) =>
    els.filter((el) => (el as HTMLElement).offsetParent && !el.closest(".fp-popover") && el.getAttribute("aria-hidden") !== "true").map((el) => Math.round(el.getBoundingClientRect().top)),
  );
  expect(tops.length).toBeGreaterThan(2);
  expect(new Set(tops).size).toBe(1);
  const controls = await filters(page).locator(".fp-control, summary").evaluateAll((els) =>
    els.filter((el) => !el.closest(".fp-popover")).map((el) => Math.round(el.getBoundingClientRect().top)),
  );
  expect(new Set(controls).size).toBe(1);

  await tab(page, "Caixa").click();
  expect(hash(page)).toBe("#/relatorios?aba=caixa");
  await expect(tab(page, "Caixa")).toHaveAttribute("aria-selected", "true");
  // One control per decision (UX1-S12): Caixa ignores the period and has its own accounts control.
  await expect(filters(page)).toHaveCount(0);
  await expect(page.getByTestId("cashflow")).toBeVisible();
});

test("tab and filters live in the URL, survive a reload and clear in one action", async ({ page }) => {
  await openReports(page);
  await filters(page).getByLabel("Período").selectOption("este-mes");
  await filters(page).getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("option", { name: "Casa", exact: true }).click();
  await page.keyboard.press("Escape");
  await openFilters(filters(page));
  await filters(page).getByRole("switch", { name: "Incluir lançamentos sem tags" }).check();

  await expect.poll(() => hash(page)).toMatch(/^#\/relatorios\?periodo=este-mes&tags=\d+&sem-tags=1$/);
  await expect(page.getByRole("button", { name: "Limpar filtros" })).toBeVisible();
  const before = hash(page);

  // A reload drops the in-memory ledger of the mock; the filters come back from the address alone.
  await page.reload();
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await expect(tab(page, "Gastos")).toHaveAttribute("aria-selected", "true");
  await expect(filters(page).getByLabel("Período")).toHaveValue("este-mes");
  await expect(page.getByRole("button", { name: "Tirar o filtro Incluir lançamentos sem tags" })).toBeVisible();
  expect(hash(page)).toBe(before);

  await page.getByRole("button", { name: "Limpar filtros" }).click();
  expect(hash(page)).toBe("#/relatorios");
  await expect(filters(page).getByLabel("Período")).toHaveValue("12-meses");
  await expect(page.getByRole("button", { name: "Tirar o filtro Incluir lançamentos sem tags" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Limpar filtros" })).toHaveCount(0);
});

test("a custom period takes two dates and rejects a reversed range", async ({ page }) => {
  await openReports(page);
  await filters(page).getByLabel("Período").selectOption("personalizado");
  await filters(page).getByLabel("De", { exact: true }).fill("2026-01-05");
  await filters(page).getByLabel("Até", { exact: true }).fill("2026-02-10");
  expect(hash(page)).toBe("#/relatorios?periodo=personalizado&de=2026-01-05&ate=2026-02-10");

  await filters(page).getByLabel("De", { exact: true }).fill("2026-03-01");
  await expect(page.getByRole("alert")).toContainText("A data final precisa ser igual ou depois da inicial.");
  expect(hash(page)).toBe("#/relatorios?periodo=personalizado&de=2026-01-05&ate=2026-02-10");

  await filters(page).getByLabel("Período").selectOption("mes-passado");
  await expect(filters(page).getByLabel("De", { exact: true })).toHaveCount(0);
  expect(hash(page)).toBe("#/relatorios?periodo=mes-passado");
});

test("the net worth tab ignores tags: the tag filter and the switch are hidden", async ({ page }) => {
  await openReports(page);
  await expect(filters(page).getByRole("button", { name: "Tags", exact: true })).toBeVisible();
  await tab(page, "Patrimônio").click();
  await expect(filters(page).getByRole("button", { name: "Tags", exact: true })).toHaveCount(0);
  await openFilters(filters(page));
  await expect(filters(page).getByRole("switch")).toHaveCount(0);
  await expect(filters(page).getByTestId("report-accounts")).toBeVisible();
});

test("everything works from the keyboard", async ({ page }) => {
  await openReports(page);

  // Tabs: arrows move and select.
  await tab(page, "Gastos").focus();
  await page.keyboard.press("ArrowRight");
  await expect(tab(page, "Comparar tags")).toBeFocused();
  await expect(tab(page, "Comparar tags")).toHaveAttribute("aria-selected", "true");
  await page.keyboard.press("ArrowLeft");
  await expect(tab(page, "Gastos")).toBeFocused();
  expect(hash(page)).toBe("#/relatorios");

  // Period: the select changes with the arrow keys.
  await filters(page).getByLabel("Período").focus();
  await page.keyboard.press("ArrowUp");
  await expect.poll(() => hash(page)).toBe("#/relatorios?periodo=6-meses");

  // Tags: open with Enter, pick with Enter, close with Escape.
  await filters(page).getByRole("button", { name: "Tags", exact: true }).focus();
  await page.keyboard.press("Enter");
  await page.getByRole("option", { name: "Lazer", exact: true }).click();
  await page.keyboard.press("Escape");
  await expect.poll(() => hash(page)).toMatch(/tags=\d+/);

  // The "Filtros" panel: Enter opens it, Tab reaches the first account, Space picks it, Escape closes it.
  const more = filters(page).getByTestId("filter-more");
  await more.focus();
  await page.keyboard.press("Enter");
  await page.keyboard.press("Tab");
  await expect(page.getByRole("checkbox", { name: "Nubank" })).toBeFocused();
  await page.keyboard.press("Space");
  await expect.poll(() => hash(page)).toMatch(/contas=\d+/);
  await expect(page.getByRole("button", { name: "Tirar o filtro Contas: Nubank" })).toBeVisible();

  // The switch, further in the panel, toggles with Space.
  const untagged = filters(page).getByRole("switch", { name: "Incluir lançamentos sem tags" });
  await untagged.focus();
  await page.keyboard.press("Space");
  await expect(untagged).toBeChecked();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("checkbox", { name: "Nubank" })).toBeHidden();
  await expect(more).toBeFocused();

  // Clear is a button.
  await page.getByRole("button", { name: "Limpar filtros" }).focus();
  await page.keyboard.press("Enter");
  expect(hash(page)).toBe("#/relatorios");
});

// Pressing the mouse on the text of an account (a label, not the checkbox) moves the focus to nothing
// for a moment. The picker used to close itself right then, in the middle of the press, which crashed
// the renderer (STATUS_BREAKPOINT in the Edge WebView2, "Target crashed" in Chromium).
test("pressing on the text of an account picks it, keeps the picker open and does not crash the page", async ({ page }) => {
  let crashed = false;
  page.on("crash", () => (crashed = true));
  await openReports(page);
  await openFilters(filters(page));

  // A real press: the picker has to survive the mouse being down on the label.
  const label = page.locator("details label", { hasText: "Nubank" });
  const box = (await label.boundingBox())!;
  await page.mouse.move(box.x + box.width - 8, box.y + box.height / 2);
  await page.mouse.down();
  await expect(page.getByRole("checkbox", { name: "Nubank" })).toBeVisible();
  await page.mouse.up();

  await expect.poll(() => hash(page)).toMatch(/contas=\d+/);
  await expect(page.getByRole("checkbox", { name: "Nubank" })).toBeChecked();
  expect(crashed).toBe(false);

  // A press outside still closes it.
  await page.getByRole("heading", { name: "Relatórios", level: 1 }).click();
  await expect(page.getByRole("checkbox", { name: "Nubank" })).toBeHidden();
});
