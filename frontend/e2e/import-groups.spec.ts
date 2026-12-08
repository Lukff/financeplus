import { expect, test } from "@playwright/test";
import { ACCOUNT, openLedger, review } from "./helpers";

test("reviews the lines in groups: accept, leave one out, undo, and import the same as the table", async ({ page }) => {
  await page.setViewportSize({ width: 960, height: 600 });
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await review(page, ACCOUNT, "Nubank");
  await page.getByRole("button", { name: "Grupos", exact: true }).click();

  const groups = page.getByRole("region", { name: "Revisão em grupos" });
  const progress = groups.getByTestId("groups-progress");
  const rows = groups.getByTestId("group-row");
  await expect(progress).toHaveText("0 de 22 linhas revisadas");

  const accept = groups.getByRole("button", { name: /^Aceitar \d+ como propost/ });
  await expect(accept).toBeInViewport({ ratio: 1 });
  // The rows scroll inside their card, which ends within the window.
  await expect(groups.getByRole("list", { name: "Linhas do grupo" })).toBeInViewport({ ratio: 1 });
  await expect(groups.getByRole("list", { name: "Grupos" })).toBeInViewport({ ratio: 1 });

  const size = await rows.count();
  expect(size).toBeGreaterThan(1);
  await rows.first().getByRole("checkbox").uncheck();
  await accept.click();
  await expect(progress).toHaveText(`${size - 1} de 22 linhas revisadas`);
  // The group stays open while it has a line left out.
  await expect(rows.getByRole("checkbox")).toHaveCount(1);

  await groups.getByRole("button", { name: "Desfazer" }).click();
  await expect(progress).toHaveText("0 de 22 linhas revisadas");

  // By keyboard: Enter takes the whole group and moves on.
  // Enter works with the focus still on the checkbox just clicked.
  await rows.first().getByRole("checkbox").check();
  await page.keyboard.press("Enter");
  await expect(progress).toHaveText(`${size} de 22 linhas revisadas`);
  await page.keyboard.press("z");
  await expect(progress).toHaveText("0 de 22 linhas revisadas");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("Enter");
  await expect(progress).not.toHaveText("0 de 22 linhas revisadas");

  // Going to the table and back keeps what was reviewed.
  const reviewed = await progress.textContent();
  await page.getByRole("button", { name: "Tabela", exact: true }).click();
  await expect(page.getByTestId("sum-create")).toHaveText("22");
  await page.getByRole("button", { name: "Grupos", exact: true }).click();
  await expect(progress).toHaveText(reviewed!);

  await page.getByRole("button", { name: "Importar 22 lançamentos" }).click();
  await expect(page.getByText("22 lançamentos importados")).toBeVisible();
});
