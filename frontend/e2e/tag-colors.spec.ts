import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger } from "./helpers";

// UX1-S2: a tag tree has the same color on every surface. The ranking decides the order of the
// bars, never their color: the biggest spending is the third tree created, yet its bar keeps the
// slot of its chip.

async function newTag(page: Page, name: string, parent?: string) {
  if (parent) await page.getByRole("button", { name: `Adicionar uma subtag em ${parent}` }).click();
  else await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill(name);
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

async function spend(page: Page, digits: string, description: string, tag: string) {
  await goTo(page, "Início");
  await page.getByRole("button", { name: /^Gastei/ }).click();
  const dialog = page.getByRole("dialog");
  await page.getByLabel("Quanto").fill(digits);
  await page.getByLabel("Descrição").fill(description);
  await dialog.getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("option", { name: tag, exact: true }).click();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(dialog).toBeHidden();
}

/** The slot (1 to 8) a chip carries, from its class. */
async function chipSlot(page: Page, name: string): Promise<number> {
  const chip = page.locator(`.fp-chip[title="${name}"]`).first();
  const cls = (await chip.getAttribute("class")) ?? "";
  return Number(/fp-chip--t(\d)/.exec(cls)![1]);
}

/** The resolved color of a token, as the browser paints it. */
const tokenColor = (page: Page, slot: number) =>
  page.evaluate((n) => {
    const probe = document.createElement("span");
    probe.style.color = `var(--tag-${n})`;
    document.body.append(probe);
    const color = getComputedStyle(probe).color;
    probe.remove();
    return color;
  }, slot);

const fillOf = (page: Page, scope: string, name: string) =>
  page
    .locator(scope)
    .locator('[aria-label^="' + name + ':"]')
    .locator(".fill")
    .evaluate((el) => getComputedStyle(el).backgroundColor);

test.beforeEach(async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank", "100000");
  await goTo(page, "Tags");
  await newTag(page, "Casa");
  await newTag(page, "Lazer");
  await newTag(page, "Viagem");
  await newTag(page, "Mercado", "Casa");
  await newTag(page, "Contas", "Casa");
  await spend(page, "9000", "Hotel", "Viagem");
  await spend(page, "5000", "Cinema", "Lazer");
  await spend(page, "3000", "Feira", "Mercado");
  await spend(page, "1000", "Luz", "Contas");
});

test("a root bar in Relatórios has the color of the same tag's chip, whatever its rank", async ({ page }) => {
  await goTo(page, "Tags");
  const slots = { Viagem: await chipSlot(page, "Viagem"), Lazer: await chipSlot(page, "Lazer"), Casa: await chipSlot(page, "Casa") };
  await goTo(page, "Relatórios");
  await expect(page.getByTestId("spending")).toBeVisible();
  const list = 'ul[aria-label^="Para onde"]';
  await expect(page.locator(list).getByRole("button").first()).toContainText("Viagem"); // ranked first, created last
  for (const [name, slot] of Object.entries(slots)) expect(await fillOf(page, list, name)).toBe(await tokenColor(page, slot));
});

test("the Início card uses the tag's slot color too", async ({ page }) => {
  await goTo(page, "Tags");
  const slots = { Viagem: await chipSlot(page, "Viagem"), Casa: await chipSlot(page, "Casa") };
  await goTo(page, "Início");
  const card = '[data-testid="home-card-spending"]';
  await expect(page.locator(card).locator('[aria-label^="Viagem:"]')).toBeVisible();
  for (const [name, slot] of Object.entries(slots)) expect(await fillOf(page, card, name)).toBe(await tokenColor(page, slot));
});

test("inside a tree the children are tones of its slot, the first being the slot color", async ({ page }) => {
  await goTo(page, "Tags");
  const slot = await chipSlot(page, "Casa");
  await goTo(page, "Relatórios");
  await page.getByRole("button", { name: /^Casa:/ }).click();
  const list = 'ul[aria-label^="Dentro de"]';
  const first = await fillOf(page, list, "Mercado");
  const second = await fillOf(page, list, "Contas");
  expect(first).toBe(await tokenColor(page, slot));
  expect(second).not.toBe(first);
});

// The chart tooltip has one surface: LayerChart's own container must not paint a dark frame
// around our card (seen in the real window on 12/11/2026).
test("the chart tooltip has no dark frame around its card", async ({ page }) => {
  await goTo(page, "Relatórios");
  const frame = page.locator(".fp-chart").last();
  await frame.focus();
  await page.keyboard.press("ArrowRight");
  const card = page.locator(".lc-tooltip-content").first();
  await expect(card).toBeVisible();
  const style = await page.evaluate(() => {
    const el = document.querySelector(".lc-tooltip-content")!.parentElement!;
    const s = getComputedStyle(el);
    return { bg: s.backgroundColor, shadow: s.boxShadow, padding: s.padding };
  });
  expect(style.bg).toBe("rgba(0, 0, 0, 0)");
  expect(style.shadow).toBe("none");
  expect(style.padding).toBe("0px");
});
