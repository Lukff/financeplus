import { expect, test, type Page } from "@playwright/test";
import { goTo, openLedger, pickFromRowMenu, clickRowAction } from "./helpers";

// Fixed "today" keeps scheduled dates deterministic (2026-04-05 is a Sunday).
const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

async function setup(page: Page) {
  await openLedger(page, { accounts: [{ name: "Nubank", opening: 1000000 }] });
  await goTo(page, "Agendados");
}

async function newSchedule(
  page: Page,
  name: string,
  digits: string,
  opts: { adjust?: string; unknown?: boolean; days?: string } = {},
) {
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await dialog.getByLabel("Nome", { exact: true }).fill(name);
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  if (opts.unknown) await dialog.getByRole("button", { name: "ainda não sei" }).click();
  else await dialog.getByLabel("Valor", { exact: true }).fill(digits);
  if (opts.days) await dialog.getByLabel("Dia do mês").fill(opts.days);
  if (opts.adjust) {
    await dialog.getByRole("button", { name: "Mais opções" }).click();
    await dialog.getByLabel("Quando cair em fim de semana").selectOption({ label: opts.adjust });
  }
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
}

const rentAdjust = "ir para o próximo dia útil";

test("with nothing scheduled the screen invites the user to create one; a monthly rent is built with a form that names what is missing, previewed with the business-day adjustment and listed in words", async ({
  page,
}) => {
  await setup(page);
  await expect(page.getByRole("heading", { name: "Nenhum agendamento ainda" })).toBeVisible();
  await expect(page.getByTestId("sched-list")).toHaveCount(0);

  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  const hint = dialog.getByTestId("sched-missing");
  await expect(dialog.getByRole("button", { name: "Salvar" })).toBeDisabled();
  await expect(hint).toContainText("Falta: nome e valor");
  await dialog.getByLabel("Nome", { exact: true }).fill("Aluguel");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await expect(hint).toContainText("Falta: valor");
  await dialog.getByLabel("Valor", { exact: true }).fill("150000");
  await expect(hint).toHaveCount(0);
  await expect(dialog.getByRole("button", { name: "Salvar" })).toBeEnabled();
  await dialog.getByRole("button", { name: "Mais opções" }).click();
  await dialog.getByLabel("Quando cair em fim de semana").selectOption({ label: rentAdjust });

  // The next five dates with their weekday, the first moved off its Sunday.
  const preview = dialog.getByTestId("sched-preview");
  await expect(preview.getByRole("listitem")).toHaveCount(5);
  await expect(preview.getByRole("listitem").first()).toContainText("seg 06/04");
  await expect(preview.getByRole("listitem").first()).toContainText("era dom 05/04");
  await expect(preview.getByRole("listitem").nth(1)).toContainText("ter 05/05");
  await expect(preview.getByRole("listitem").nth(1)).not.toContainText("era");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page.getByText("Agendamento criado.")).toBeVisible();

  const row = page.getByTestId("schedule-row").filter({ hasText: "Aluguel" });
  await expect(row).toContainText("todo dia 5, no próximo dia útil");
  await expect(row).toContainText("06/04/2026");
  await expect(row).toContainText("R$ 1.500,00");
  await expect(page.getByTestId("due-row")).toHaveCount(2);
});

test("the guided patterns say what they mean in the list", async ({ page }) => {
  await setup(page);
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await dialog.getByLabel("Nome", { exact: true }).fill("Faxina");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Valor", { exact: true }).fill("20000");
  await dialog.getByRole("combobox", { name: "Repete" }).selectOption({ label: "nos dias da semana" });
  await dialog.getByRole("button", { name: "terça-feira" }).click();
  await dialog.getByRole("button", { name: "quinta-feira" }).click();
  await expect(dialog.getByRole("button", { name: "terça-feira" })).toHaveAttribute("aria-pressed", "true");
  await dialog.getByRole("button", { name: "segunda-feira" }).click(); // the default selection, turned off
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Faxina" })).toContainText(
    "toda terça-feira e quinta-feira",
  );

  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const second = page.getByRole("dialog", { name: "Novo agendamento" });
  await second.getByLabel("Nome", { exact: true }).fill("Condomínio");
  await second.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await second.getByLabel("Valor", { exact: true }).fill("45000");
  await second.getByRole("combobox", { name: "Repete" }).selectOption({ label: "no último dia do mês" });
  await second.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Condomínio" })).toContainText(
    "todo último dia do mês",
  );
});

test("realizing a forecast posts it with the real amount and removes it from the coming list", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  const first = page.getByTestId("due-row").first();
  await first.hover(); // the row's actions appear on hover or focus
  await first.getByRole("button", { name: "Marcar como realizado: Aluguel" }).click();
  const dialog = page.getByRole("dialog", { name: "Marcar como realizado: Aluguel" });
  await expect(dialog.getByLabel("Valor real")).toHaveValue("1.500,00");
  await dialog.getByLabel("Valor real").fill("152500");
  await dialog.getByRole("button", { name: "Realizar" }).click();
  await expect(page.getByText("Lançamento realizado.")).toBeVisible();
  await expect(page.getByTestId("due-row")).toHaveCount(1);

  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  await expect(
    page
      .getByRole("row")
      .filter({ hasText: "Aluguel" })
      .filter({ hasNot: page.getByTestId("upcoming-row") })
      .last(),
  ).toContainText("1.525,00");
  // Forecasts are a group of the register table: the next month first, wider periods on request.
  const upcoming = page.getByTestId("upcoming");
  const toggle = upcoming.getByRole("button", { name: "Previstos" });
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(upcoming).toContainText("de 12");
  await upcoming.getByRole("button", { name: "Tudo" }).click();
  await expect(upcoming.getByTestId("upcoming-row")).toHaveCount(12);
  await expect(upcoming).toContainText("(12)");
  await expect(upcoming.getByRole("button", { name: "Tudo" })).toHaveAttribute("aria-pressed", "true");
  // Screen-reader text in the rows stays inside the group's scroll box, so the page itself never scrolls.
  await page.setViewportSize({ width: 1180, height: 640 });
  expect(await page.locator("main").evaluate((e) => e.scrollHeight <= e.clientHeight)).toBe(true);
  // The open group scrolls inside the table without pushing posted rows off-screen.
  await expect(page.getByText("Lançamentos", { exact: true })).toBeInViewport();
  await toggle.click();
  await expect(page.getByTestId("upcoming-row")).toHaveCount(0);
  // The period choice belongs to the open list only.
  await expect(upcoming.getByRole("group", { name: "Período dos previstos" })).toHaveCount(0);
});

test("skip, change one and delete one act on a single occurrence", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });

  await clickRowAction(page.getByTestId("due-row").first().getByRole("button", { name: "Mudar só esta: Aluguel" }));
  const change = page.getByRole("dialog", { name: "Mudar só esta: Aluguel" });
  await change.getByLabel("Novo valor (deixe vazio para manter)").fill("160000");
  await change.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByTestId("due-row").first()).toContainText("R$ 1.600,00");
  await expect(page.getByTestId("due-row").nth(1)).toContainText("R$ 1.500,00");

  await pickFromRowMenu(page, page.getByTestId("due-row").first(), "Aluguel", "Pular esta");
  await page.getByRole("dialog", { name: "Pular esta ocorrência?" }).getByRole("button", { name: "Pular" }).click();
  await expect(page.getByText("Ocorrência pulada.")).toBeVisible();
  await expect(page.getByTestId("due-row")).toHaveCount(1);

  await pickFromRowMenu(page, page.getByTestId("due-row").first(), "Aluguel", "Excluir esta");
  await page
    .getByRole("dialog", { name: "Excluir esta ocorrência?" })
    .getByRole("button", { name: "Excluir ocorrência" })
    .click();
  await expect(page.getByText("Nada previsto para os próximos 30 dias.")).toBeVisible();
});

test("an amount not defined yet shows as such and asks for the real one when realized", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Luz", "", { unknown: true, days: "10" });
  const row = page.getByTestId("schedule-row").filter({ hasText: "Luz" });
  await expect(row).toContainText("valor a definir");
  const due = page.getByTestId("due-row").first();
  // With the amount unknown the amount cell is the "Definir valor" link; the clock realizes it.
  await expect(due.getByRole("button", { name: "Definir valor" })).toBeVisible();
  await due.getByRole("button", { name: "Marcar como realizado: Luz" }).click();
  const dialog = page.getByRole("dialog", { name: "Marcar como realizado: Luz" });
  await expect(dialog.getByRole("button", { name: "Realizar" })).toBeDisabled();
  await dialog.getByLabel("Valor real").fill("9870");
  await dialog.getByRole("button", { name: "Realizar" }).click();
  await expect(page.getByText("Lançamento realizado.")).toBeVisible();

  await expect(page.getByTestId("schedule-row").filter({ hasText: "Luz" })).toContainText(
    "valor a definir (~R$ 98,70 pela média)",
  );
});

test("pausing removes the coming forecasts after a confirmation, resuming brings them back", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  await pickFromRowMenu(
    page,
    page.getByTestId("schedule-row").filter({ hasText: "Aluguel" }),
    "Aluguel",
    "Pausar o agendamento Aluguel",
  );
  await page
    .getByRole("dialog", { name: /^Pausar o agendamento/ })
    .getByRole("button", { name: "Pausar" })
    .click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Aluguel" })).toContainText("Pausado");
  await expect(page.getByText("Nada previsto para os próximos 30 dias.")).toBeVisible();

  await pickFromRowMenu(
    page,
    page.getByTestId("schedule-row").filter({ hasText: "Aluguel" }),
    "Aluguel",
    "Retomar o agendamento Aluguel",
  );
  await expect(page.getByTestId("due-row")).toHaveCount(2);
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Aluguel" })).not.toContainText("Pausado");
});

test("editing asks which dates change, and deleting keeps what was realized", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  await page.getByTestId("due-row").first().hover();
  await page.getByTestId("due-row").first().getByRole("button", { name: "Marcar como realizado: Aluguel" }).click();
  await page
    .getByRole("dialog", { name: "Marcar como realizado: Aluguel" })
    .getByRole("button", { name: "Realizar" })
    .click();
  await expect(page.getByText("Lançamento realizado.")).toBeVisible();

  await clickRowAction(page.getByRole("button", { name: "Editar o agendamento Aluguel" }));
  const form = page.getByRole("dialog", { name: "Editar agendamento" });
  await form.getByLabel("Valor", { exact: true }).fill("170000");
  await form.getByRole("button", { name: "Salvar" }).click();
  await expect(form.getByTestId("sched-scope")).toContainText("Quais datas mudam?");
  await form.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByText("Agendamento atualizado.")).toBeVisible();
  await expect(page.getByTestId("due-row").first()).toContainText("R$ 1.700,00");

  await pickFromRowMenu(
    page,
    page.getByTestId("schedule-row").filter({ hasText: "Aluguel" }),
    "Aluguel",
    "Excluir o agendamento Aluguel",
  );
  await page
    .getByRole("dialog", { name: /^Excluir o agendamento/ })
    .getByRole("button", { name: "Excluir agendamento" })
    .click();
  await expect(page.getByRole("heading", { name: "Nenhum agendamento ainda" })).toBeVisible();
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: "Aluguel" })).toBeVisible();
  await expect(page.getByTestId("upcoming")).toHaveCount(0);
});

test("what was not realized turns overdue, and the Home shows the next ones and the overdue count", async ({
  page,
}) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  await page.evaluate(() => {
    (window as unknown as { __mockToday: string }).__mockToday = "2026-05-12";
  });
  await goTo(page, "Início");
  await expect(page.getByTestId("home-overdue")).toContainText("2 contas atrasadas");
  await expect(page.getByTestId("home-upcoming-row").first()).toContainText("Atrasada");

  await goTo(page, "Agendados");
  const block = page.getByTestId("sched-overdue-block");
  await expect(block).toContainText("2 contas atrasadas");
  await expect(block.getByTestId("due-row")).toHaveCount(2);
  await expect(page.getByTestId("overdue-badge")).toHaveCount(2); // read aloud on each row
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Aluguel" })).toContainText("2 atrasados");
});

test("Repete is a sentence: the dialog lists the five modes, saves one and reads it back (dates and sentences are in schedule.test.ts)", async ({
  page,
}) => {
  await setup(page);
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  const mode = dialog.getByRole("combobox", { name: "Repete" });
  await expect(mode.locator("option")).toHaveText([
    "todo mês",
    "no último dia do mês",
    "a cada",
    "nos dias da semana",
    "num dia da semana do mês",
  ]);
  await expect(mode).toHaveValue("monthday");
  await expect(dialog.getByLabel("Dia do mês")).toHaveValue("5");
  await expect(dialog.getByTestId("sched-preview").getByRole("listitem")).toHaveCount(5);
  await mode.selectOption("lastday");
  await expect(dialog.getByLabel("Dia do mês")).toHaveCount(0);

  await mode.selectOption("nth");
  await dialog.getByRole("button", { name: "terça-feira" }).click();
  await dialog.getByRole("button", { name: "segunda-feira" }).click(); // turn off the default selection
  await dialog.getByLabel("Qual").selectOption({ label: "2ª" });
  await expect(dialog.getByTestId("sched-preview").getByRole("listitem").first()).toHaveText("ter 14/04");

  await dialog.getByLabel("Nome", { exact: true }).fill("Reunião");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Valor", { exact: true }).fill("1000");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Reunião" })).toContainText(
    "toda 2ª terça-feira do mês",
  );
  await clickRowAction(page.getByRole("button", { name: "Editar o agendamento Reunião" }));
  const edit = page.getByRole("dialog", { name: "Editar agendamento" });
  await expect(edit.getByRole("combobox", { name: "Repete" })).toHaveValue("nth");
  await expect(edit.getByLabel("Qual")).toHaveValue("2");
  await expect(edit.getByRole("button", { name: "terça-feira" })).toHaveAttribute("aria-pressed", "true");
});

test("the default dialog fits a 700 px window without scrolling, with Mais opções closed", async ({ page }) => {
  await page.setViewportSize({ width: 1100, height: 700 });
  await setup(page);
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await expect(dialog.getByRole("button", { name: "Mais opções" })).toHaveAttribute("aria-expanded", "false");
  await expect(dialog.getByTestId("sched-preview").getByRole("listitem")).toHaveCount(5);
  expect(await dialog.evaluate((el) => el.scrollHeight <= el.clientHeight)).toBe(true);
  await dialog.getByRole("button", { name: "Mais opções" }).click();
  await expect(dialog.getByRole("button", { name: "Mais opções" })).toHaveAttribute("aria-expanded", "true");
  await expect(dialog.getByLabel("Quando cair em fim de semana")).toBeAttached();
});

test("Mais opções: every option round-trips through create and edit, and the toggle is a button", async ({ page }) => {
  await page.setViewportSize({ width: 1100, height: 900 });
  await setup(page);
  await goTo(page, "Tags");
  await page.getByRole("button", { name: "Nova tag", exact: true }).click();
  await page.getByLabel("Nome da tag").fill("Casa");
  await page.getByRole("button", { name: "Criar tag" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await goTo(page, "Agendados");
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  const more = dialog.getByRole("button", { name: "Mais opções" });
  await dialog.getByLabel("Nome", { exact: true }).fill("Internet");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Valor", { exact: true }).fill("11990");
  await dialog.getByRole("button", { name: "uma estimativa" }).click();
  await dialog.getByLabel("Dia do mês").fill("12");

  await expect(more).toHaveAttribute("aria-expanded", "false");
  await expect(dialog.getByTestId("sched-summary")).toHaveText(/^Internet · ~R\$\s119,90 · .*12/);
  await expect(dialog.getByLabel("Quando cair em fim de semana")).toHaveCount(0);

  await more.click();
  await expect(more).toHaveAttribute("aria-expanded", "true");
  await expect(dialog.getByTestId("sched-summary")).toHaveCount(0);
  await expect(dialog.getByRole("button", { name: "janeiro" })).toHaveCount(0);
  await dialog.getByRole("combobox", { name: "Favorecido" }).fill("Provedor Teste");
  await page.getByRole("option", { name: /Provedor Teste/ }).click();
  await dialog.getByRole("button", { name: "Tags", exact: true }).click();
  await page.getByRole("option", { name: "Casa", exact: true }).click();
  await dialog.getByLabel("Começa em").click();
  await dialog.getByLabel("Começa em").fill("2026-05-12");
  await dialog.getByLabel("Termina").selectOption({ label: "depois de N vezes" });
  await dialog.getByLabel("Quantas vezes").fill("6");
  await dialog.getByRole("button", { name: /Todos os meses/ }).click();
  await dialog.getByRole("button", { name: "janeiro" }).click();
  await dialog.getByRole("button", { name: "março" }).click();
  await dialog.getByLabel("Quando cair em fim de semana").selectOption({ label: rentAdjust });
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();

  // The panel was left open: the next dialog starts open (per session).
  await clickRowAction(page.getByRole("button", { name: "Editar o agendamento Internet" }));
  const edit = page.getByRole("dialog", { name: "Editar agendamento" });
  await expect(edit.getByRole("button", { name: "Mais opções" })).toHaveAttribute("aria-expanded", "true");
  await expect(edit.getByLabel("Começa em")).toHaveValue("12/05/2026");
  await expect(edit.getByLabel("Termina")).toHaveValue("count");
  await expect(edit.getByLabel("Quantas vezes")).toHaveValue("6");
  await expect(edit.getByLabel("Quando cair em fim de semana")).toHaveValue("next");
  await expect(edit.getByRole("button", { name: "janeiro" })).toHaveAttribute("aria-pressed", "true");
  await expect(edit.getByRole("button", { name: "fevereiro" })).toHaveAttribute("aria-pressed", "false");
  await expect(edit.getByRole("button", { name: "março" })).toHaveAttribute("aria-pressed", "true");
  await expect(edit.getByRole("combobox", { name: "Favorecido" })).toHaveValue("Provedor Teste");
  await expect(edit.getByText("Casa", { exact: true })).toBeVisible();
  await edit.getByRole("button", { name: "Mais opções" }).click();
  await expect(edit.getByRole("button", { name: "Mais opções" })).toHaveAttribute("aria-expanded", "false");
  await expect(edit.getByTestId("sched-summary")).toBeVisible();
  await edit.getByRole("button", { name: "Cancelar" }).click();

  // An edited schedule that uses an option opens the panel even when the session left it closed.
  await clickRowAction(page.getByRole("button", { name: "Editar o agendamento Internet" }));
  await expect(
    page.getByRole("dialog", { name: "Editar agendamento" }).getByRole("button", { name: "Mais opções" }),
  ).toHaveAttribute("aria-expanded", "true");
});

test("an entry shows its schedule, opens it, and the schedule lists its entries", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  const first = page.getByTestId("due-row").first();
  await first.hover();
  await first.getByRole("button", { name: "Marcar como realizado: Aluguel" }).click();
  await page
    .getByRole("dialog", { name: "Marcar como realizado: Aluguel" })
    .getByRole("button", { name: "Realizar" })
    .click();
  await expect(page.getByText("Lançamento realizado.")).toBeVisible();

  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  const badge = page.getByRole("button", { name: "Agendamento Aluguel: abrir" });
  await expect(badge).toHaveCount(1);
  await expect(page.getByTestId("upcoming").getByTestId("schedule-badge")).toHaveCount(0);

  // The details show the same link.
  const row = page.getByRole("row").filter({ has: badge });
  await pickFromRowMenu(page, row, "Aluguel", "Detalhes");
  const details = page.getByRole("dialog");
  await expect(details.getByTestId("txd-schedule")).toContainText("Aluguel");
  await details.getByRole("button", { name: "Agendamento Aluguel: abrir" }).click();
  const edit = page.getByRole("dialog", { name: "Editar agendamento" });
  await expect(edit).toBeVisible();
  await expect(edit.getByLabel("Nome", { exact: true })).toHaveValue("Aluguel");
  await edit.getByRole("button", { name: "Cancelar" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
  await expect(page).toHaveURL(/#\/planejar$/);

  // "Ver lançamentos" filters the account's register by the schedule.
  await pickFromRowMenu(page, page.getByTestId("schedule-row").first(), "Aluguel", "Ver lançamentos");
  await expect(page.getByTestId("schedule-filter")).toContainText("Aluguel");
  await expect(page.getByTestId("schedule-badge")).toHaveCount(1);
  await expect(page.getByText("Saldo inicial")).toHaveCount(0);
  await page.getByTestId("schedule-filter").getByRole("button", { name: "Mostrar tudo" }).click();
  await expect(page.getByText("Saldo inicial")).toBeVisible();
});
