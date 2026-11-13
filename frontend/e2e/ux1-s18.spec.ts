import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// UX1-S18 (decided 12/11/2026): the merged "Próximas contas" card, the sync status at the sidebar
// foot, the expandable charts and the content width toggle.

const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

async function newSchedule(page: Page, name: string, digits: string, day: string, unknown = false) {
  await goTo(page, "Agendados");
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const form = page.getByRole("dialog", { name: "Novo agendamento" });
  await form.getByLabel("Nome", { exact: true }).fill(name);
  await form.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  if (unknown) await form.getByRole("button", { name: "ainda não sei" }).click();
  else await form.getByLabel("Valor", { exact: true }).fill(digits);
  await form.getByLabel("Dia do mês").fill(day);
  await form.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

test("Próximas contas merges overdue, scheduled and unknown amounts, and the old block is gone", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 1000000 }] });
  await newSchedule(page, "Aluguel", "150000", "10");
  await newSchedule(page, "Luz", "", "12", true);
  await goTo(page, "Início");

  const card = page.getByTestId("home-card-upcoming");
  await expect(page.getByTestId("home-scheduled")).toHaveCount(0);
  await expect(card.getByTestId("home-overdue")).toHaveCount(0);
  await expect(card.getByText("A seguir")).toHaveCount(0);
  await expect(card.getByTestId("home-upcoming-row").first()).toContainText("Aluguel");
  await expect(card.getByTestId("home-upcoming-row").filter({ hasText: "Luz" })).toContainText("valor a definir");

  // A month later nothing was realized: overdue entries come first, with the badge and a count.
  await page.evaluate(() => {
    (window as unknown as { __mockToday: string }).__mockToday = "2026-05-12";
  });
  await goTo(page, "Contas");
  await goTo(page, "Início");
  await expect(card.getByTestId("home-overdue")).toContainText("contas atrasadas");
  const rows = card.getByTestId("home-upcoming-row");
  await expect(rows.first()).toHaveAttribute("data-overdue", "true");
  await expect(rows.first().getByTestId("home-overdue-badge")).toHaveText("Atrasada");
  expect(await rows.count()).toBeLessThanOrEqual(5);
  // The overdue block has its own "Resolver" link, and the label "A seguir" only shows when it has company.
  await expect(card.getByTestId("home-overdue-block").getByRole("link", { name: "Resolver" })).toHaveAttribute("href", "#/agendados");
  await expect(card.getByTestId("home-overdue-block").getByTestId("home-upcoming-row")).not.toHaveCount(0);
  await expect(card.getByRole("link", { name: "Ver todos" })).toHaveAttribute("href", "#/agendados");
});

test("the sync state is a dot on the ledger avatar, the foot has only Organizar and Configurações, and the toggle sits in the top row", async ({ page }) => {
  await openLedger(page);
  await page.evaluate(() => (window.location.hash = "/sincronizacao"));
  await page.evaluate((f) => ((globalThis as { __mockPickedFolder?: string }).__mockPickedFolder = f), "/sync/pessoal");
  await page.getByRole("button", { name: "Escolher a pasta…" }).click();

  const nav = page.getByRole("navigation", { name: "Navegação principal" });
  const livro = nav.getByRole("button", { name: /^Livro / });
  const dot = page.getByTestId("ledger-dot");
  await expect(livro).toHaveAccessibleName("Livro Pessoal · ainda não enviado");
  await expect(dot).toBeVisible();
  await expect(dot).toHaveAttribute("data-tone", "warning");
  // The old chip and its Enviar link are gone from the foot.
  await expect(page.getByTestId("sync-chip")).toHaveCount(0);
  await expect(page.getByTestId("sync-send")).toHaveCount(0);

  const box = async (el: ReturnType<Page["locator"]>) => (await el.boundingBox())!;
  const toggle = nav.getByRole("button", { name: "Recolher barra lateral" });
  // Full form: the toggle is at the right of the ledger row, not at the bottom.
  expect(Math.abs((await box(toggle)).y + (await box(toggle)).height / 2 - ((await box(livro)).y + (await box(livro)).height / 2))).toBeLessThan(12);
  expect((await box(toggle)).x).toBeGreaterThan((await box(livro)).x + (await box(livro)).width - 4);
  expect((await box(toggle)).y).toBeLessThan((await box(nav.getByRole("link", { name: "Início" }))).y);

  // Rail: the avatar keeps its dot and the expand toggle sits right below it.
  await page.keyboard.press("Control+b");
  await expect(dot).toBeVisible();
  const expand = nav.getByRole("button", { name: "Expandir barra lateral" });
  expect((await box(expand)).y).toBeGreaterThan((await box(livro)).y);
  expect((await box(expand)).y).toBeLessThan((await box(nav.getByRole("link", { name: "Início" }))).y);
  await livro.click();
  await expect(page.getByTestId("ledger-send-now")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("menu")).toHaveCount(0);
});

test("a chart expands into a large dialog with its table, Esc closes and focus returns", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 1000000 }] });
  await goTo(page, "Início");
  const card = page.getByTestId("home-card-networth");
  const expand = card.getByRole("button", { name: "Expandir gráfico" });
  await expect(expand).toBeVisible();
  await expand.focus();
  await page.keyboard.press("Enter");

  const dialog = page.getByRole("dialog", { name: "Patrimônio" });
  await expect(dialog).toBeVisible();
  await expect(dialog.locator(".lc-root-container").first()).toBeAttached();
  await expect(dialog.getByRole("table", { name: "Patrimônio" })).toBeVisible();
  const width = (await dialog.boundingBox())!.width;
  expect(width).toBeGreaterThan(900);

  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(expand).toBeFocused();
});

test("the content width toggles from Configurações and from Ctrl+Shift+L, and is kept in the ledger", async ({ page }) => {
  await page.setViewportSize({ width: 2200, height: 900 });
  await openLedger(page);
  await page.getByRole("link", { name: "Configurações" }).click();
  const pageWidth = () => page.locator(".fp-page").evaluate((el) => el.getBoundingClientRect().width);
  const centered = await pageWidth();
  expect(centered).toBeLessThan(1500);

  const group = page.getByRole("group", { name: "Largura do conteúdo" });
  await group.getByRole("button", { name: "Largura total" }).click();
  await expect(group.getByRole("button", { name: "Largura total" })).toHaveAttribute("aria-pressed", "true");
  expect(await pageWidth()).toBeGreaterThan(centered + 300);

  // The shortcut flips it back and is listed in the shortcuts dialog.
  await page.keyboard.press("Control+Shift+L");
  await expect(group.getByRole("button", { name: "Centralizado" })).toHaveAttribute("aria-pressed", "true");
  expect(await pageWidth()).toBe(centered);
  await page.keyboard.press("Control+Shift+L");
  await expect(group.getByRole("button", { name: "Largura total" })).toHaveAttribute("aria-pressed", "true");

  // Kept in the ledger: after a reload the picker has the default, and opening the ledger brings it back.
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-width", "centered");
  await page.getByRole("button", { name: "Abrir o livro Pessoal" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-width", "full");

  await page.keyboard.press("?");
  await expect(page.getByRole("dialog").getByText("Alternar a largura do conteúdo")).toBeVisible();
});
