import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger } from "./helpers";

// UX1-S2: a tag tree has the same color on every surface. The ranking decides the order of the
// bars, never their color: the biggest spending is the third tree created, yet its bar keeps the
// slot of its chip.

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
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    tags: [{ name: "Casa" }, { name: "Lazer" }, { name: "Viagem" }, { name: "Mercado", parent: "Casa" }, { name: "Contas", parent: "Casa" }],
    entries: [
      { amount: 9000, description: "Hotel", tags: ["Viagem"] },
      { amount: 5000, description: "Cinema", tags: ["Lazer"] },
      { amount: 3000, description: "Feira", tags: ["Mercado"] },
      { amount: 1000, description: "Luz", tags: ["Contas"] },
    ],
  });
});

test("a tag has one color on its chip, its bar in Relatórios and its Início card, whatever its rank; children are tones of the slot", async ({ page }) => {
  await goTo(page, "Tags");
  const slots = { Viagem: await chipSlot(page, "Viagem"), Lazer: await chipSlot(page, "Lazer"), Casa: await chipSlot(page, "Casa") };

  // A root bar in Relatórios has the color of the same tag's chip, whatever its rank.
  await goTo(page, "Relatórios");
  await expect(page.getByTestId("spending")).toBeVisible();
  const list = 'ul[aria-label^="Para onde"]';
  await expect(page.locator(list).getByRole("button").first()).toContainText("Viagem"); // ranked first, created last
  for (const [name, slot] of Object.entries(slots)) expect(await fillOf(page, list, name)).toBe(await tokenColor(page, slot));

  // Inside a tree the children are tones of its slot, the first being the slot color.
  await page.getByRole("button", { name: /^Casa:/ }).click();
  const inside = 'ul[aria-label^="Dentro de"]';
  const first = await fillOf(page, inside, "Mercado");
  const second = await fillOf(page, inside, "Contas");
  expect(first).toBe(await tokenColor(page, slots.Casa));
  expect(second).not.toBe(first);

  // The Início card uses the tag's slot color too.
  await goTo(page, "Início");
  const card = '[data-testid="home-card-spending"]';
  await expect(page.locator(card).locator('[aria-label^="Viagem:"]')).toBeVisible();
  for (const name of ["Viagem", "Casa"] as const) expect(await fillOf(page, card, name)).toBe(await tokenColor(page, slots[name]));
});
