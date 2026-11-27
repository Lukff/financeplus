import { expect, test } from "@playwright/test";
import {
  clickRowAction,
  goTo,
  openLedger,
  openQuickEntry,
  openRegister,
  pickFromRowMenu,
  registerRow,
} from "./helpers";

test("an archived tag leaves the tree and the pickers, keeps its entries, and comes back where it was", async ({
  page,
}) => {
  await openLedger(page, {
    accounts: [{ name: "Nubank", opening: 100000 }],
    tags: [{ name: "Eventos" }, { name: "Festa junina", parent: "Eventos" }, { name: "Casamento", parent: "Eventos" }],
    entries: [{ amount: 5000, description: "Quentão", tags: ["Festa junina"] }],
  });
  await goTo(page, "Organizar");
  const tree = page.getByRole("region", { name: "Tags" });

  await pickFromRowMenu(page, page, "Festa junina", "Arquivar Festa junina");
  await expect(page.getByRole("status").filter({ hasText: "Tag “Festa junina” arquivada" })).toBeVisible();

  const group = page.getByTestId("tags-archived");
  const toggle = group.getByRole("button", { name: "Arquivadas (1)" });
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(tree.getByText("Festa junina")).toHaveCount(0);
  await toggle.click();
  await expect(group).toContainText(/Eventos\s*›\s*Festa junina/);

  // Not offered when tagging, but still on the entry that used it.
  await openQuickEntry(page, "Gastei");
  await page.getByRole("dialog").getByRole("button", { name: "Tags", exact: true }).click();
  await expect(page.getByRole("option", { name: "Casamento", exact: true })).toBeVisible();
  await expect(page.getByRole("option", { name: "Festa junina", exact: true })).toHaveCount(0);
  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
  await openRegister(page, "Nubank");
  await expect(registerRow(page, "Quentão")).toContainText("Festa junina");

  await goTo(page, "Organizar");
  await page.getByTestId("tags-archived").getByRole("button", { name: "Arquivadas (1)" }).click();
  await pickFromRowMenu(page, page.getByTestId("tags-archived"), "Festa junina", "Desarquivar Festa junina");
  await expect(page.getByRole("status").filter({ hasText: "Tag “Festa junina” de volta à lista" })).toBeVisible();
  await expect(page.getByTestId("tags-archived")).toHaveCount(0);
  const rows = tree.getByRole("listitem").filter({ hasText: "Eventos" }).first();
  await expect(rows).toContainText("Festa junina");
});

test("the tag dialog archives with the same meaning", async ({ page }) => {
  await openLedger(page, { tags: [{ name: "Viagem" }] });
  await goTo(page, "Organizar");
  await clickRowAction(page.getByRole("button", { name: "Editar a tag Viagem" }));
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("checkbox", { name: "Arquivar" }).check();
  await expect(dialog).toContainText("vai para Arquivadas");
  await dialog.getByRole("button", { name: /^Salvar/ }).click();
  await expect(page.getByTestId("tags-archived").getByRole("button", { name: "Arquivadas (1)" })).toBeVisible();
});
