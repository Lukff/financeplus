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

test("chooses for the whole group: a tag from the search, the field keys, skip and back", async ({ page }) => {
  await page.setViewportSize({ width: 960, height: 600 });
  await openLedger(page, { accounts: [{ name: "Nubank" }] });
  await review(page, ACCOUNT, "Nubank");
  await page.getByRole("button", { name: "Grupos", exact: true }).click();

  const groups = page.getByRole("region", { name: "Revisão em grupos" });
  const progress = groups.getByTestId("groups-progress");
  const rows = groups.getByTestId("group-row");
  const search = page.getByRole("combobox", { name: "Procurar tag" });
  const size = await rows.count();

  // G opens the search, where a new tag is created; the letters typed there stay there.
  await groups.focus();
  await page.keyboard.press("g");
  await expect(search).toBeFocused();
  await search.fill("Reserva");
  await page.getByRole("option", { name: "Criar “Reserva”" }).click();
  await page.keyboard.press("Escape");
  await expect(groups.getByText("Enter aceita")).toBeHidden();
  await groups.getByRole("button", { name: "Pronto" }).click();
  await expect(rows.first()).toContainText("Reserva");
  const apply = groups.getByRole("button", { name: `Aplicar sua escolha a ${size}` });
  await expect(apply).toBeInViewport({ ratio: 1 });
  await expect(groups.getByRole("list", { name: "Linhas do grupo" })).toBeInViewport({ ratio: 1 });

  // Escape drops the choice; X leaves the group out and Z brings it back.
  await groups.getByRole("button", { name: "Voltar às propostas" }).click();
  await expect(rows.first()).not.toContainText("Reserva");
  await expect(groups).toBeFocused();
  await page.keyboard.press("x");
  await expect(rows.first()).toContainText("Não importar");
  await page.keyboard.press("Enter");
  await expect(progress).toHaveText(`${size} de 22 linhas revisadas`);
  await expect(page.getByRole("button", { name: `Importar ${22 - size} lançamentos` })).toBeVisible();
  await page.keyboard.press("z");
  await expect(page.getByRole("button", { name: "Importar 22 lançamentos" })).toBeVisible();

  // F and T reveal the payee and the other account, ready to type.
  await page.keyboard.press("f");
  await expect(page.getByRole("combobox", { name: "Favorecido" })).toBeFocused();
  await groups.getByRole("button", { name: "Pronto" }).click();
  await page.keyboard.press("t");
  await expect(groups.getByText("Outra conta", { exact: true }).last()).toBeVisible();
  await groups.getByRole("button", { name: "Pronto" }).click();

  // The chosen tag reaches the table.
  await page.keyboard.press("g");
  await search.fill("Reserva");
  await page.getByRole("option", { name: "Reserva", exact: true }).click();
  await page.keyboard.press("Escape");
  await groups.getByRole("button", { name: "Pronto" }).click();
  await page.keyboard.press("Enter");
  await expect(progress).toHaveText(`${size} de 22 linhas revisadas`);
  await page.getByRole("button", { name: "Tabela", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: "Reserva" })).toHaveCount(size);
});

test("shows the lines on their own one at a time, with the table's controls, and advances", async ({ page }) => {
  await page.setViewportSize({ width: 960, height: 600 });
  await openLedger(page, { accounts: [{ name: "Nubank" }, { name: "Poupança" }] });
  await review(page, ACCOUNT, "Nubank");
  await page.getByRole("button", { name: "Grupos", exact: true }).click();

  const groups = page.getByRole("region", { name: "Revisão em grupos" });
  await groups.getByRole("button", { name: /^Avulsos/ }).click();
  const card = groups.getByRole("region", { name: "Avulsos" });
  const line = card.locator('[role="row"][data-position]');
  await expect(line).toHaveCount(1);
  await expect(card.getByRole("heading")).toContainText("1 de ");
  const first = await line.locator(".dtext").innerText();
  const accept = card.getByRole("button", { name: "Aceitar e ver a próxima" });
  await expect(accept).toBeInViewport({ ratio: 1 });
  // At the minimum size the line shows whole, tags and transfer included, with the button to accept it.
  const transfer = line.getByRole("button", { name: /como transferência entre suas contas/ });
  await expect(transfer).toBeInViewport({ ratio: 1 });
  await expect(line.getByRole("button", { name: /Mudar.*tags|Adicionar tags/ })).toBeInViewport({ ratio: 1 });

  // A decision of the table is made here.
  await line.getByRole("button", { name: /Mudar.*tags|Adicionar tags/ }).click();
  const search = page.getByRole("combobox", { name: "Procurar tag" });
  await search.fill("Avulsa");
  await page.getByRole("option", { name: "Criar “Avulsa”" }).click();
  await page.keyboard.press("Escape");
  await line.getByRole("button", { name: "Pronto" }).click();
  await expect(line).toContainText("Avulsa");

  // Made a transfer, the line would belong to another group, but it stays until accepted.
  await line.getByRole("button", { name: /como transferência entre suas contas/ }).click();
  await line.getByLabel("Foi para").selectOption({ label: "Poupança" });
  await expect(line.locator(".dtext")).toHaveText(first);
  await expect(card.getByRole("heading")).toContainText("1 de ");

  await accept.click();
  await expect(card.getByRole("heading")).toContainText("2 de ");
  await expect(line.locator(".dtext")).not.toHaveText(first);
  await expect(groups.getByTestId("groups-progress")).toHaveText("1 de 22 linhas revisadas");
  await page.keyboard.press("Enter");
  await expect(card.getByRole("heading")).toContainText("3 de ");
  await page.keyboard.press("z");
  await expect(groups.getByTestId("groups-progress")).toHaveText("1 de 22 linhas revisadas");
  // The line that came back is the one shown.
  await expect(card.getByRole("heading")).toContainText("2 de ");

  await page.setViewportSize({ width: 1280, height: 800 });
  await page.getByRole("button", { name: "Tabela", exact: true }).click();
  // The table has what was decided there.
  await expect(page.getByRole("row").filter({ hasText: first })).toContainText("Poupança");
  await expect(page.locator('[role="row"][data-position]')).toHaveCount(22);
});
