import { expect, test, type Locator, type Page } from "@playwright/test";
import { ACCOUNT, createChecking, openLedger, review } from "./helpers";

// A rule created from a correction in the import review reaches the other lines of the same
// review that still carry only an automatic proposal (M2-S8 follow-up), on the mock bindings.

const rows = (page: Page) => page.getByRole("row").filter({ has: page.getByRole("checkbox") });
const rowOf = (page: Page, text: string | RegExp) => rows(page).filter({ hasText: text });
const TOLL = "EXEMPLO PEDAGIO";

async function pickTag(page: Page, row: Locator, category: string, opts: { create?: boolean } = {}) {
  await row.getByRole("button", { name: /^Mudar as tags de/ }).click();
  await row.getByRole("button", { name: "Tags", exact: true }).click();
  await page.locator(".fp-popover input").fill(category);
  if (opts.create) await page.getByRole("option", { name: `Criar “${category}”` }).click();
  else await page.getByRole("option", { name: category, exact: true }).click();
  const done = row.getByRole("button", { name: "Pronto" });
  if (await done.isVisible()) await done.click();
}

async function createRuleFrom(page: Page, row: Locator) {
  await row.getByTestId("rule-offer").getByRole("button", { name: "Criar regra" }).click();
  const dialog = page.getByRole("dialog", { name: "Nova regra" });
  await dialog.getByRole("button", { name: "Criar regra" }).click();
  await expect(dialog).toBeHidden();
}

test("a rule made from a corrected line tags the other matching lines, not the ones the user edited", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await review(page, ACCOUNT, "Nubank");
  const tolls = rowOf(page, TOLL);
  await expect(tolls).toHaveCount(3);

  // The user already chose another tag for the third toll.
  await pickTag(page, tolls.nth(2), "Presentes", { create: true });
  // Then corrects the first one and creates a rule from it.
  await pickTag(page, tolls.nth(0), "Transporte", { create: true });
  await expect(tolls.nth(1).getByTestId("tags-none")).toBeVisible();
  await createRuleFrom(page, tolls.nth(0));

  // The second toll got the rule's tag, marked with its origin; the first keeps what the user set.
  await expect(tolls.nth(1).getByTestId("tags")).toContainText("Transporte");
  await expect(tolls.nth(1).getByTestId("tags-origin")).toContainText("Regra:");
  await expect(tolls.nth(0).getByTestId("tags")).toContainText("Transporte");
  await expect(tolls.nth(0).getByTestId("tags-origin")).toHaveText("Escolhidas");
  // The line the user had edited does not change.
  await expect(tolls.nth(2).getByTestId("tags")).toContainText("Presentes");
  await expect(tolls.nth(2).getByTestId("tags")).not.toContainText("Transporte");
  // Feedback: how many other lines were updated.
  await expect(page.getByText("Regra aplicada em 1 outra linha desta importação")).toBeVisible();
  // Lines that do not match are untouched.
  await expect(rowOf(page, "ANA EXEMPLO COSTA").getByTestId("tags-none")).toBeVisible();
});

test("the count of updated lines is plural, and the offer is not repeated", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await review(page, ACCOUNT, "Nubank");
  const tolls = rowOf(page, TOLL);
  await pickTag(page, tolls.nth(0), "Transporte", { create: true });
  await createRuleFrom(page, tolls.nth(0));
  await expect(page.getByText("Regra aplicada em 2 outras linhas desta importação")).toBeVisible();
  for (const i of [1, 2]) await expect(tolls.nth(i).getByTestId("tags-origin")).toContainText("Regra:");
  await expect(page.getByTestId("rule-offer")).toHaveCount(0);
  // Tagging another toll by hand no longer offers a rule for the same description.
  await pickTag(page, tolls.nth(1), "Presentes", { create: true });
  await expect(page.getByTestId("rule-offer")).toHaveCount(0);
});

test("a rule matching no other line shows only the creation message", async ({ page }) => {
  await openLedger(page);
  await createChecking(page, "Nubank");
  await review(page, ACCOUNT, "Nubank");
  await pickTag(page, rowOf(page, "ANA EXEMPLO COSTA"), "Presentes", { create: true });
  await createRuleFrom(page, rowOf(page, "ANA EXEMPLO COSTA"));
  await expect(page.getByText("Regra criada")).toBeVisible();
  await expect(page.getByText(/Regra aplicada em/)).toHaveCount(0);
});
