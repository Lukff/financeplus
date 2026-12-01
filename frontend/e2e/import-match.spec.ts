import { expect, test } from "@playwright/test";
import { ACCOUNT, goTo, openLedger, review } from "./helpers";

// A possible duplicate matched to the entry it repeats on the mock bindings with the
// synthetic Nubank account sample: its first line is a credit of 3,21 on 02/03/2026.

test("a possible duplicate matched to the entry stays a duplicate on the next import", async ({ page }) => {
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await page.keyboard.press("r");
  const entry = page.getByRole("dialog", { name: "Novo lançamento" });
  await entry.getByLabel("Quanto").fill("321");
  await entry.getByLabel("Descrição").fill("Rendimento");
  await entry.getByRole("button", { name: "Outra data" }).click();
  await entry.getByLabel("Escolha a data").fill("2026-03-03");
  await page.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  await review(page, ACCOUNT, "Nubank");
  const possible = page.locator('[data-status="possible_duplicate"]');
  await expect(possible).toHaveCount(1);
  // The line shows the entry it looks like, and the match is offered next to it.
  await expect(possible.getByTestId("match-entry")).toContainText("03/03/2026");
  await expect(possible.getByTestId("match-entry")).toContainText("Rendimento");
  const toggle = possible.getByTestId("match-toggle");
  await expect(toggle).toHaveAttribute("aria-pressed", "false");
  await expect(possible.getByRole("checkbox")).not.toBeChecked();

  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-pressed", "true");
  await expect(possible).toContainText("Já lançada");
  await expect(possible.getByRole("checkbox")).not.toBeChecked();
  await expect(page.getByTestId("sum-create")).toHaveText("21");
  await expect(page.getByTestId("sum-matched")).toContainText("1 linha só é anotada");

  // Including it instead creates a new entry; matching again goes back.
  await possible.getByRole("checkbox").check();
  await expect(page.getByTestId("sum-create")).toHaveText("22");
  await expect(page.getByTestId("sum-matched")).toHaveCount(0);
  await toggle.click();
  await expect(page.getByTestId("sum-create")).toHaveText("21");

  await page.getByRole("button", { name: "Importar 21 lançamentos" }).click();
  await expect(page.getByText("21 lançamentos importados")).toBeVisible();
  await expect(page.getByText("1 linha foi anotada como um lançamento que você já tinha.")).toBeVisible();

  // Undoing this batch says the matched line only loses its link.
  await page.getByRole("button", { name: "Ver histórico" }).click();
  await page.getByRole("button", { name: "Desfazer importação" }).click();
  const undo = page.getByRole("dialog");
  await expect(undo.getByTestId("undo-matched")).toHaveText(
    "1 linha casada com um lançamento seu só perde o vínculo: o lançamento fica.",
  );
  await undo.getByRole("button", { name: "Cancelar" }).click();
  await expect(undo).toBeHidden();

  // The same file again: the matched line is a duplicate now, like the 21 created ones.
  await goTo(page, "Importar");
  await review(page, ACCOUNT, "Nubank");
  await expect(page.locator('[data-status="duplicate"]')).toHaveCount(22);
  await expect(page.locator('[data-status="possible_duplicate"]')).toHaveCount(0);

  // The history counts it.
  await page.getByRole("tab", { name: "Histórico" }).click();
  await expect(page.getByText("1 já lançada")).toBeVisible();
});
