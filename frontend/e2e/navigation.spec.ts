import { expect, test } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// UX1-S14: Planejar and Organizar are two sidebar items with flat tabs; the old paths redirect.

const hash = (page: import("@playwright/test").Page) => page.evaluate(() => window.location.hash);
const open = (page: import("@playwright/test").Page, to: string) => page.evaluate((h) => (window.location.hash = h), to);

test.beforeEach(async ({ page }) => {
  await openLedger(page);
});

test("the sidebar has seven destinations, with Organizar and Configurações at the foot", async ({ page }) => {
  const names = await page.getByRole("navigation", { name: "Navegação principal" }).getByRole("link").allInnerTexts();
  expect(names.map((n) => n.replace(/\s*\d+$/, "").trim())).toEqual(["Início", "Contas", "Importar", "Planejar", "Relatórios", "Organizar", "Configurações"]);
});

test("Planejar has the tabs Contas fixas, Orçamento and Sugestões, each with its own address", async ({ page }) => {
  await goTo(page, "Planejar");
  await expect(page.getByRole("heading", { level: 1, name: "Planejar" })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Contas fixas", selected: true })).toBeVisible();
  expect(await hash(page)).toBe("#/planejar");

  await page.getByRole("tab", { name: "Orçamento" }).click();
  expect(await hash(page)).toBe("#/planejar?aba=orcamento");
  await expect(page.getByTestId("budget-month")).toBeVisible();

  await page.getByRole("tab", { name: /^Sugestões/ }).click();
  expect(await hash(page)).toBe("#/planejar?aba=sugestoes");

  await page.goBack();
  await expect(page.getByRole("tab", { name: "Orçamento", selected: true })).toBeVisible();
  await page.goBack();
  await expect(page.getByRole("tab", { name: "Contas fixas", selected: true })).toBeVisible();

  await page.getByRole("tab", { name: "Contas fixas" }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("tab", { name: "Orçamento", selected: true })).toBeFocused();
});

test("Organizar has the tabs Tags, Favorecidos and Regras, each with its own address", async ({ page }) => {
  await goTo(page, "Organizar");
  await expect(page.getByRole("heading", { level: 1, name: "Organizar" })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Tags", selected: true })).toBeVisible();
  expect(await hash(page)).toBe("#/organizar");

  await page.getByRole("tab", { name: "Favorecidos" }).click();
  expect(await hash(page)).toBe("#/organizar?aba=favorecidos");
  await page.getByRole("tab", { name: "Regras" }).click();
  expect(await hash(page)).toBe("#/organizar?aba=regras");
  await expect(page.getByText("Nenhuma regra ainda")).toBeVisible();

  await page.goBack();
  await expect(page.getByRole("tab", { name: "Favorecidos", selected: true })).toBeVisible();
});

test("the old paths redirect to the new tab and keep the query", async ({ page }) => {
  await open(page, "/agendados");
  await expect.poll(() => hash(page)).toBe("#/planejar");
  await open(page, "/agendados?aba=sugestoes");
  await expect.poll(() => hash(page)).toBe("#/planejar?aba=sugestoes");
  await open(page, "/orcamentos?mes=2026-03");
  await expect.poll(() => hash(page)).toBe("#/planejar?aba=orcamento&mes=2026-03");
  await expect(page.getByTestId("budget-month")).toContainText(/março/i);
  await open(page, "/tags");
  await expect.poll(() => hash(page)).toBe("#/organizar");
  await open(page, "/favorecidos");
  await expect.poll(() => hash(page)).toBe("#/organizar?aba=favorecidos");
  await open(page, "/importar?aba=regras");
  await expect.poll(() => hash(page)).toBe("#/organizar?aba=regras");
  await expect(page.getByRole("tab", { name: "Regras", selected: true })).toBeVisible();
});

test("the import review keeps a link to Regras", async ({ page }) => {
  await open(page, "/importar?aba=revisar");
  await page.getByRole("link", { name: "Regras", exact: true }).click();
  await expect.poll(() => hash(page)).toBe("#/organizar?aba=regras");
});

test("Ctrl+1 to Ctrl+7 follow the sidebar order", async ({ page }) => {
  const expected = ["#/inicio", "#/contas", "#/importar", "#/planejar", "#/relatorios", "#/organizar", "#/configuracoes"];
  for (const [i, path] of expected.entries()) {
    await page.keyboard.press(`Control+${i + 1}`);
    await expect.poll(() => hash(page).then((h) => h.split("?")[0])).toBe(path);
  }
});

test("the shortcuts dialog lists the seven screens", async ({ page }) => {
  await page.keyboard.press("?");
  const dialog = page.getByRole("dialog", { name: "Atalhos do teclado" });
  for (const screen of ["Início", "Contas", "Importar", "Planejar", "Relatórios", "Organizar", "Configurações"]) {
    await expect(dialog.getByText(`Ir para ${screen}`, { exact: true })).toBeVisible();
  }
});

test("the collapsed rail keeps the seven destinations", async ({ page }) => {
  await page.keyboard.press("Control+b");
  const nav = page.getByRole("navigation", { name: "Navegação principal" });
  await expect(nav.getByRole("link")).toHaveCount(7);
  await nav.getByRole("link", { name: "Organizar" }).click();
  await expect(page.getByRole("heading", { level: 1, name: "Organizar" })).toBeVisible();
});
