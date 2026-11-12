import { expect, test, type Page } from "@playwright/test";
import { createChecking, goTo, openLedger, pickFromRowMenu, clickRowAction } from "./helpers";

// The mock backend reads "today" from window.__mockToday: the dates are the same every day.
// 2026-04-05 is a Sunday.
const TODAY = "2026-04-05";

test.beforeEach(async ({ page }) => {
  await page.addInitScript((today) => {
    (window as unknown as { __mockToday: string }).__mockToday = today;
  }, TODAY);
});

async function setup(page: Page) {
  await openLedger(page);
  await createChecking(page, "Nubank", "1000000");
  await goTo(page, "Agendados");
}

async function newSchedule(page: Page, name: string, digits: string, opts: { adjust?: string; unknown?: boolean; days?: string } = {}) {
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

test("with nothing scheduled the screen invites the user to create one", async ({ page }) => {
  await setup(page);
  await expect(page.getByRole("heading", { name: "Nenhum agendamento ainda" })).toBeVisible();
  await expect(page.getByTestId("sched-list")).toHaveCount(0);
});

test("a monthly rent is built with a form, previewed with the business-day adjustment and listed in words", async ({ page }) => {
  await setup(page);
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await dialog.getByLabel("Nome", { exact: true }).fill("Aluguel");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Valor", { exact: true }).fill("150000");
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
  await expect(row).toContainText("Próxima: 06/04/2026");
  await expect(row).toContainText("R$ 1.500,00");
  // The upcoming 30 days: April 6th and May 5th.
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
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Faxina" })).toContainText("toda terça-feira e quinta-feira");

  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const second = page.getByRole("dialog", { name: "Novo agendamento" });
  await second.getByLabel("Nome", { exact: true }).fill("Condomínio");
  await second.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await second.getByLabel("Valor", { exact: true }).fill("45000");
  await second.getByRole("combobox", { name: "Repete" }).selectOption({ label: "no último dia do mês" });
  await second.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Condomínio" })).toContainText("todo último dia do mês");
});

test("realizing a forecast posts it with the real amount and removes it from the coming list", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  const first = page.getByTestId("due-row").first();
  await first.getByRole("button", { name: "Marcar como realizado: Aluguel" }).click();
  const dialog = page.getByRole("dialog", { name: "Marcar como realizado: Aluguel" });
  await expect(dialog.getByLabel("Valor real")).toHaveValue("1.500,00");
  await dialog.getByLabel("Valor real").fill("152500");
  await dialog.getByRole("button", { name: "Realizar" }).click();
  await expect(page.getByText("Lançamento realizado.")).toBeVisible();
  await expect(page.getByTestId("due-row")).toHaveCount(1);

  // It is in the register with the real amount; the next forecast is shown apart.
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: "Aluguel" })).toContainText("1.525,00");
  // A long list of forecasts starts closed so the real entries stay in view; the user opens and closes it.
  const toggle = page.getByTestId("upcoming").getByRole("button", { name: /^Previstos/ });
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(toggle).toContainText("(12)");
  await expect(page.getByTestId("upcoming-row")).toHaveCount(0);
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(page.getByTestId("upcoming").getByTestId("upcoming-row")).toHaveCount(12);
  // Even open, the forecasts scroll inside their box and never push the real entries out of sight.
  await expect(page.getByRole("row").filter({ hasText: "Aluguel" })).toBeInViewport();
  await toggle.click();
  await expect(page.getByTestId("upcoming-row")).toHaveCount(0);
});

test("skip, change one and delete one act on a single occurrence", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });

  await pickFromRowMenu(page, page.getByTestId("due-row").first(), "Aluguel", "Mudar só esta");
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
  await page.getByRole("dialog", { name: "Excluir esta ocorrência?" }).getByRole("button", { name: "Excluir ocorrência" }).click();
  await expect(page.getByText("Nada previsto para os próximos 30 dias.")).toBeVisible();
});

test("an amount not defined yet shows as such and asks for the real one when realized", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Luz", "", { unknown: true, days: "10" });
  const row = page.getByTestId("schedule-row").filter({ hasText: "Luz" });
  await expect(row).toContainText("valor a definir");
  const due = page.getByTestId("due-row").first();
  await expect(due).toContainText("valor a definir");
  // With the amount unknown the visible action is "Definir valor"; realizing is in the menu.
  await expect(due.getByRole("button", { name: "Marcar como realizado: Luz" })).toHaveCount(0);
  await expect(due.getByRole("button", { name: "Definir valor: Luz" })).toBeVisible();
  await pickFromRowMenu(page, due, "Luz", "Marcar como realizado");
  const dialog = page.getByRole("dialog", { name: "Marcar como realizado: Luz" });
  await expect(dialog.getByRole("button", { name: "Realizar" })).toBeDisabled();
  await dialog.getByLabel("Valor real").fill("9870");
  await dialog.getByRole("button", { name: "Realizar" }).click();
  await expect(page.getByText("Lançamento realizado.")).toBeVisible();

  // The next ones count with the average of what was realized.
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Luz" })).toContainText("valor a definir (~R$ 98,70 pela média)");
});

test("pausing removes the coming forecasts after a confirmation, resuming brings them back", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  await pickFromRowMenu(page, page.getByTestId("schedule-row").filter({ hasText: "Aluguel" }), "Aluguel", "Pausar o agendamento Aluguel");
  await page.getByRole("dialog", { name: /^Pausar o agendamento/ }).getByRole("button", { name: "Pausar" }).click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Aluguel" })).toContainText("Pausado");
  await expect(page.getByText("Nada previsto para os próximos 30 dias.")).toBeVisible();

  await pickFromRowMenu(page, page.getByTestId("schedule-row").filter({ hasText: "Aluguel" }), "Aluguel", "Retomar o agendamento Aluguel");
  await expect(page.getByTestId("due-row")).toHaveCount(2);
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Aluguel" })).not.toContainText("Pausado");
});

test("editing asks which dates change, and deleting keeps what was realized", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  await page.getByTestId("due-row").first().getByRole("button", { name: "Marcar como realizado: Aluguel" }).click();
  await page.getByRole("dialog", { name: "Marcar como realizado: Aluguel" }).getByRole("button", { name: "Realizar" }).click();
  await expect(page.getByText("Lançamento realizado.")).toBeVisible();

  await clickRowAction(page.getByRole("button", { name: "Editar o agendamento Aluguel" }));
  const form = page.getByRole("dialog", { name: "Editar agendamento" });
  await form.getByLabel("Valor", { exact: true }).fill("170000");
  await form.getByRole("button", { name: "Salvar" }).click();
  await expect(form.getByTestId("sched-scope")).toContainText("Quais datas mudam?");
  await form.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByText("Agendamento atualizado.")).toBeVisible();
  await expect(page.getByTestId("due-row").first()).toContainText("R$ 1.700,00");

  await pickFromRowMenu(page, page.getByTestId("schedule-row").filter({ hasText: "Aluguel" }), "Aluguel", "Excluir o agendamento Aluguel");
  await page.getByRole("dialog", { name: /^Excluir o agendamento/ }).getByRole("button", { name: "Excluir agendamento" }).click();
  await expect(page.getByRole("heading", { name: "Nenhum agendamento ainda" })).toBeVisible();
  // What was realized is still in the register.
  await goTo(page, "Contas");
  await page.getByRole("link", { name: "Abrir o extrato de Nubank", exact: true }).click();
  await expect(page.getByRole("row").filter({ hasText: "Aluguel" })).toBeVisible();
  await expect(page.getByTestId("upcoming")).toHaveCount(0);
});

test("what was not realized turns overdue, and the Home shows the next ones and the overdue count", async ({ page }) => {
  await setup(page);
  await newSchedule(page, "Aluguel", "150000", { adjust: rentAdjust });
  // A month later, nothing was realized.
  await page.evaluate(() => {
    (window as unknown as { __mockToday: string }).__mockToday = "2026-05-12";
  });
  await goTo(page, "Início");
  await expect(page.getByTestId("home-overdue")).toContainText("2 contas atrasadas");
  await expect(page.getByTestId("home-upcoming-row").first()).toContainText("Atrasada");

  await goTo(page, "Agendados");
  await expect(page.getByTestId("overdue-badge")).toHaveCount(2);
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Aluguel" })).toContainText("2 atrasados");
});

test("the form names what is still missing while Salvar is disabled", async ({ page }) => {
  await setup(page);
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
});

test("Repete is a sentence: each of the five modes adapts it and shows its next dates", async ({ page }) => {
  await setup(page);
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  const mode = dialog.getByRole("combobox", { name: "Repete" });
  const dates = dialog.getByTestId("sched-preview").getByRole("listitem");
  await expect(mode.locator("option")).toHaveText(["todo mês", "no último dia do mês", "a cada", "nos dias da semana", "num dia da semana do mês"]);

  // todo mês, no dia 5 (the day of today, a Sunday)
  await expect(mode).toHaveValue("monthday");
  await expect(dialog.getByLabel("Dia do mês")).toHaveValue("5");
  await expect(dates).toHaveText([/dom 05\/04/, "ter 05/05", "sex 05/06", "dom 05/07", "qua 05/08"]);
  await dialog.getByLabel("Dia do mês").fill("10, 25");
  await expect(dates).toHaveText(["sex 10/04", "sáb 25/04", "dom 10/05", "seg 25/05", "qua 10/06"]);

  // no último dia do mês
  await mode.selectOption("lastday");
  await expect(dialog.getByLabel("Dia do mês")).toHaveCount(0);
  await expect(dates).toHaveText(["qui 30/04", "dom 31/05", "ter 30/06", "sex 31/07", "seg 31/08"]);

  // a cada 2 semanas, then a cada 3 meses
  await mode.selectOption("interval");
  await dialog.getByLabel("A cada", { exact: true }).fill("2");
  await dialog.getByLabel("Unidade").selectOption({ label: "semanas" });
  await expect(dates).toHaveText(["dom 05/04", "dom 19/04", "dom 03/05", "dom 17/05", "dom 31/05"]);
  await dialog.getByLabel("A cada", { exact: true }).fill("3");
  await dialog.getByLabel("Unidade").selectOption({ label: "meses" });
  await expect(dates).toHaveText(["dom 05/04", "dom 05/07", "seg 05/10", "ter 05/01", "seg 05/04"]);

  // nos dias da semana: terça e quinta
  await mode.selectOption("weekdays");
  await dialog.getByRole("button", { name: "terça-feira" }).click();
  await dialog.getByRole("button", { name: "quinta-feira" }).click();
  await dialog.getByRole("button", { name: "segunda-feira" }).click(); // the default, turned off
  await expect(dates).toHaveText(["ter 07/04", "qui 09/04", "ter 14/04", "qui 16/04", "ter 21/04"]);

  // num dia da semana do mês: a 2ª terça (quinta turned off)
  await dialog.getByRole("button", { name: "quinta-feira" }).click();
  await mode.selectOption("nth");
  await dialog.getByLabel("Qual").selectOption({ label: "2ª" });
  await expect(dates).toHaveText(["ter 14/04", "ter 12/05", "ter 09/06", "ter 14/07", "ter 11/08"]);

  // Saved, it is read back as the same sentence.
  await dialog.getByLabel("Nome", { exact: true }).fill("Reunião");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Valor", { exact: true }).fill("1000");
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Reunião" })).toContainText("toda 2ª terça-feira do mês");
  await clickRowAction(page.getByRole("button", { name: "Editar o agendamento Reunião" }));
  const edit = page.getByRole("dialog", { name: "Editar agendamento" });
  await expect(edit.getByRole("combobox", { name: "Repete" })).toHaveValue("nth");
  await expect(edit.getByLabel("Qual")).toHaveValue("2");
  await expect(edit.getByRole("button", { name: "terça-feira" })).toHaveAttribute("aria-pressed", "true");
});

test("an existing schedule opens on its sentence, and the interval sentence round-trips", async ({ page }) => {
  await setup(page);
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await dialog.getByLabel("Nome", { exact: true }).fill("Academia");
  await dialog.getByLabel("Saiu de").selectOption({ label: "Nubank" });
  await dialog.getByLabel("Valor", { exact: true }).fill("9000");
  await dialog.getByRole("combobox", { name: "Repete" }).selectOption("interval");
  await dialog.getByLabel("A cada", { exact: true }).fill("3");
  await dialog.getByLabel("Unidade").selectOption({ label: "meses" });
  await dialog.getByRole("button", { name: "Salvar" }).click();
  await expect(page.getByTestId("schedule-row").filter({ hasText: "Academia" })).toContainText("todo dia 5, a cada 3 meses");

  await clickRowAction(page.getByRole("button", { name: "Editar o agendamento Academia" }));
  const edit = page.getByRole("dialog", { name: "Editar agendamento" });
  await expect(edit.getByRole("combobox", { name: "Repete" })).toHaveValue("interval");
  await expect(edit.getByLabel("A cada", { exact: true })).toHaveValue("3");
  await expect(edit.getByLabel("Unidade")).toHaveValue("months");
});

test("the default dialog fits a 700 px window without scrolling, with Mais opções closed", async ({ page }) => {
  await page.setViewportSize({ width: 1100, height: 700 });
  await setup(page);
  await page.getByRole("button", { name: "Novo agendamento" }).first().click();
  const dialog = page.getByRole("dialog", { name: "Novo agendamento" });
  await expect(dialog.getByRole("button", { name: "Mais opções" })).toHaveAttribute("aria-expanded", "false");
  await expect(dialog.getByTestId("sched-preview").getByRole("listitem")).toHaveCount(5);
  expect(await dialog.evaluate((el) => el.scrollHeight <= el.clientHeight)).toBe(true);
  // The options open on demand; the dialog then scrolls inside itself.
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

  // Closed: the summary line keeps the schedule in view.
  await expect(more).toHaveAttribute("aria-expanded", "false");
  await expect(dialog.getByTestId("sched-summary")).toHaveText(/^Internet · ~R\$\s119,90 · .*12/);
  await expect(dialog.getByLabel("Quando cair em fim de semana")).toHaveCount(0);

  await more.click();
  await expect(more).toHaveAttribute("aria-expanded", "true");
  await expect(dialog.getByTestId("sched-summary")).toHaveCount(0);
  // The twelve months show only after the click.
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
  await expect(edit.getByLabel("Começa em")).toHaveValue("2026-05-12");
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
  await expect(page.getByRole("dialog", { name: "Editar agendamento" }).getByRole("button", { name: "Mais opções" })).toHaveAttribute("aria-expanded", "true");
});
