# Technical tasks and changes done outside a story

> Finished technical tasks (full text, by number) and changes that shipped without a backlog story (one line
> each, oldest first).
> Contracts and conventions they set are in [`technical-decisions.md`](../technical-decisions.md); open
> tasks stay in [`backlog.md`](../backlog.md).

## Technical tasks

- **T1: Strengthen the validation pipeline** (requested 24/10/2026; detailed and done 16/11/2026).
  Completed as one item on top of T14 (`tools/docscheck`) and UX2-S5 (`design-guard.test.ts`).
  **Shipped 16/11/2026:**
  - `tools/docscheck/rules_code.go`: `gofmt` (LF-normalized), `no-float-money` (AST structs/signatures under `internal/` and `services/`, 2 non-monetary allowlist entries), `no-ledger-mixing` (no package-level `*sql.DB`/`*sql.Tx` or `ledger_id` schema columns), `service-errors` (no `errors.New`/`fmt.Errorf` in exported `services/` methods), `sql-rows` (`Close()` + `Err()` in `internal/db/`), `complexity` (cyclomatic cap 20 + ratchet map), `svelte-runes`, `i18n-unused` (55 dead keys removed from `pt-br.json`), `playwright-channel`, and `privacy-staged` in `pre-commit`, each with unit tests in `rules_code_test.go`.
  - `tools/docscheck/coverage.go`: per-package statement coverage floor for `internal/` against `coverage-baseline.json` (19 packages).
  - Frontend ESLint 10 (`eslint-plugin-svelte`, `typescript-eslint`) and Prettier 3 (`prettier-plugin-svelte`) configured and passing across the frontend (`lint` and `format:check`).
  - `Taskfile.yml`: `task lint` (`go vet`, `go mod tidy -diff`, `go mod verify`, `staticcheck@v0.8.2`, `task check`, ESLint, Prettier), `task audit` (`govulncheck@v1.1.4`, `pnpm audit --prod`) and `task verify`. `go test -race` dropped (no goroutines in production code, pure-Go SQLite).

- **T3: Review the layout abstractions (noted 27/10/2026; folded into UX4 on 13/11/2026; done with UX4, approved 14/11/2026).**
  Layout mistakes of one kind keep reaching the user's screen. Seen so far: the empty state of
  Agendados, Sugestões and Faturas not centered in its white card (found while validating M4 in
  the real window), because each screen has to remember `fp-card center` and defines its own
  `.center` rule (`Accounts.svelte`, `Home.svelte`, `Payees.svelte` and now three more). The
  review should look at why the screens can get this wrong at all, not at fixing the next case:
  - **Shared building blocks:** whether `EmptyState` should carry its own card and centering
    (so a screen cannot place it badly), and which other patterns are repeated per screen with a
    local copy of the same CSS (`.center`, `.block`, `.screen`, headers with an action button,
    list cards, section titles). Prefer one component or design-system class per pattern.
  - **Where the rules live:** which of these belong in the vendored design system
    (`frontend/src/lib/design/`, changed only on purpose and recorded in `technical-decisions.md`)
    and which in app components in `frontend/src/lib/components/`.
  - **A check that catches it:** a visual pass at the common widths for every screen's empty,
    loaded and error states (Playwright screenshots or a layout assertion such as "the empty
    state is horizontally centered in its container"), so a new screen cannot ship the same
    slip. Fits T1 as a gate.
  - **Second case, the register (found 27/10/2026):** with 12 forecasts open the list of real
    entries had zero height, so the entry was missing even at the end of the scroll. The screen
    is as tall as the window and the list took "whatever is left" (`flex: 1; min-height: 0`),
    which is nothing when the blocks above grow. Fixed with a minimum height for the list and a
    maximum for the forecasts, but the pattern is the point: a fixed-height screen with a
    "the rest" child, repeated wherever a list sits under growing content (`Register`, and check
    `Statements`, `Agendados`, the import review). The review should give such screens one shared
    layout rule (a list that always keeps a minimum, blocks above that scroll or collapse) and a
    test that opens the biggest realistic content and asserts the main list is in view.
  - **Out of scope:** redesigning screens, changing behavior, or doing this in the middle of M4;
    fix the reported case when it appears (done for the cases above).

- **T4: Previstos of the register show one month by default (requested 27/10/2026; detailed
  28/10/2026; done 14/11/2026).** Today the register's Previstos section (`Register.svelte`, the
  `upcoming` list) shows every forecast the 12-month horizon generated (12 rows for one monthly
  schedule), open by default only when there are three or fewer. Wanted: the default view covers
  the **next month** only, and the user widens it from the section itself. The horizon of forecast
  generation (12 months, `ScheduleHorizonMonths`) does not change; this is only what the screen
  shows. The collapse toggle and the list's minimum height stay.

  **Decisions (confirmed 14/11/2026):**
  - **Period:** "Próximo mês" (default), "3 meses", "6 meses", "Tudo". "Próximo mês" means forecasts
    dated up to `today + 1 month` (a rolling window, not the calendar month, so on the 30th the
    screen is not empty); "N meses" is the same rule with N. Always counted from today, never from
    the last visible forecast. A forecast already past due and still open (late) always shows,
    whatever the period, so nothing overdue hides.
  - **Where the choice lives:** a compact `Segment` (`fp-segment--sm`, the Pomar rule for up to five fixed options; a `Select` was proposed first) in the section header, shown only while the section is open, next to the count. Kept for
    the session in memory only (a module-level value shared by all registers, like the other view
    choices that are not data), not saved in `localStorage` and not per account; closing the app
    returns to "Próximo mês". The collapse choice (`upcomingChoice`) stays per screen as today.
  - **Count in the title:** "Previstos (3 de 12)" when the period hides some, "Previstos (12)" when
    it shows all, so nothing looks missing. Next to the selector, no extra explanation text.
  - **Default open state:** open when the visible list has three or fewer rows (was six), so the common case (one month of a few schedules) opens by itself.
  - **Filters:** as today the section is hidden while a filter is active (`!filtered`); unchanged.
  - **Other lists:** Agendados "coming" and Home keep their own windows; this story does not touch
    them (if the user wants the same rule there it is a separate request).

  **Acceptance criteria:**
  - [x] With a monthly schedule over 12 months the register opens showing one forecast (plus any
    overdue) and the title says "3 de 12" style counts correctly.
  - [x] Choosing 3 months, 6 months or Tudo widens the list at once, without reloading the
    real entries; the count follows.
  - [x] An overdue open forecast shows under every period.
  - [x] The choice survives navigating to another account and back during the session and is gone
    after a restart.
  - [x] Nothing in generation, matching or balances changes (forecasts still never count in
    balances).
  - [x] Filtering is client-side over the list the screen already loads (no new binding), unless the
    list is large enough to justify a `RegisterService` parameter; decide when starting.
  - [x] Vitest for the window rule (`lib/` helper with today as a parameter: month-end days, 31 →
    shorter month, overdue, empty), a Playwright spec on mock bindings (default one month, widen,
    count text), PT-BR messages through Paraglide, and the `docs/` rows (this file, the register
    section of `technical-decisions.md` if it describes the list).
  - **Out of scope:** changing `ScheduleHorizonMonths`, per-account memory, Agendados and Home.
  - `.fp-table-scroll` became `position: relative`: the rows' screen-reader text (`fp-sr`, absolute) escaped
    the group's scroll box and, with "Tudo", stretched the page (found by the user in the real window).
  - Done with the helper `lib/upcomingPeriod.ts` (client-side, no new binding); the 30-day window and "Ver
    todos" link of UX4-S10 are replaced.

- **T6: Show which schedule a transaction belongs to (requested 27/10/2026; detailed 28/10/2026;
  done 14/11/2026).** A transaction knows its schedule (`transactions.schedule_id`, set when a schedule
  realizes a forecast, when a suggestion is turned into a schedule and links the old charges, and
  when an import promotes a forecast), and `RegisterService` already returns `scheduleId` on every
  row, but no screen shows it: only the Previstos list uses it, for its actions. So "Criar
  agendamento" from a suggestion says it links the past charges to the schedule and the user cannot
  see that link anywhere. Wanted: a mark on the register row (for example a small "Agendado" badge
  with the schedule's name, like the installment badge) and the same information in the transaction
  details, opening the schedule when clicked. To decide when detailing: the badge text, whether a
  click goes to the schedule in Agendados or opens its edit dialog, whether the register can be
  filtered by schedule, and what shows when the schedule was deleted (the link is removed, the
  transaction stays). Found while validating M4-S8 in the real window.

  **Decisions (confirmed 14/11/2026):**
  - **Badge:** on posted rows of the register, a link-style badge `fp-badge fp-badge--accent`
    with a calendar-repeat Lucide icon and the schedule's **name** (truncated with the full name in
    `title`/aria), placed after the description like the installment badge. A row that is both
    scheduled and an installment shows both. Forecast rows in Previstos already have their actions
    and keep them; they do not get the badge (it would repeat what the section says).
  - **Click:** goes to Agendados with that schedule's edit dialog open (route parameter, like the
    plan filter `initialPlanId`), because the badge's question is "what rule created this?". The
    click does not open the transaction details.
  - **Details panel:** a read-only line "Agendamento: <name>" with the same link, in the panel
    header next to the date and status; nothing editable (the link is set by the schedule, not by
    hand).
  - **Name source:** `RegisterService` returns `scheduleName` beside `scheduleId` (one `LEFT JOIN`
    on `scheduled_transactions` in the register and statement queries that already
    `COALESCE(t.schedule_id, 0)`); the frontend never makes a call per row.
  - **Deleted schedule:** the link is already cleared (`schedule_id` goes `NULL`, the transaction
    stays), so the badge simply does not show; no "deleted schedule" placeholder. Confirm in a test
    that deleting a schedule leaves its posted transactions and drops the badge.
  - **Filter by schedule:** yes, small: Agendados rows get a "Ver lançamentos" action that opens
    the register of the schedule's account with `?agendamento=<id>`, shown as a removable chip like
    the plan and payee filters. No filter control inside the register's filter bar for now.
  - **Statements (cards):** the fatura view already has `scheduleId` on rows; it shows the same
    badge so a card charge made by a schedule looks the same everywhere.

  **Acceptance criteria:**
  - [x] A transaction realized from a schedule, one linked by "Criar agendamento" from a suggestion
    (old charges) and one promoted by an import all show the badge with the schedule's name.
  - [x] The badge opens Agendados on that schedule's edit dialog; Esc/closing returns to a sane
    state; keyboard operable with an accessible name.
  - [x] The details panel shows the schedule line and link.
  - [x] `?agendamento=<id>` filters the register, shows a chip, is cleared with the other filters
    and combines with them.
  - [x] Deleting a schedule leaves its transactions and removes the badge (Go test for the join and
    the cleared link).
  - [x] Mock bindings return `scheduleName`; Go test for the new field; Playwright spec for badge,
    click-through and filter; PT-BR messages; `docs/` rows (this file, the register contract in
    `technical-decisions.md`).
  - **Out of scope:** changing a transaction's schedule by hand, unlinking from the badge, a
    schedule history page.
  - **As built:** the row badge is **icon only** (`ScheduleBadge compact`; the name repeated the description and
    pushed it out of the narrow column), with the name in the tooltip and accessible name; the details panel shows
    the badge with the name. Posted register rows did not carry `scheduleId` before: `db.ListRegister` now
    returns `ScheduleID`/`ScheduleName` and filters by `ScheduleID`, the fatura rows and `TransactionService.Get`
    return `scheduleName`. The Planejar link is `#/planejar?agendamento=<id>` (opens the edit dialog, then the
    parameter is dropped); "Ver lançamentos" opens the register of the schedule's real account (the destination of
    an income, the source otherwise) with `?agendamento=<id>`, shown as a note with "Mostrar tudo" like the
    installment plan filter.

- **T7: Renumbering the installments of a plan leaves their descriptions stale (found 28/10/2026;
  detailed 28/10/2026; done 14/11/2026).** Installment transactions are named "<name> - Parcela n/N" when a plan
  writes them, but a later change to the plan only updates `installment_no` and `count`: taking an
  installment out of a purchase ("Tirar da compra") renumbers the rest by date, and resizing changes
  N, while the description keeps the old text. Seen in the user's ledger: a plan of 2 installments
  whose remaining one is number 2 but is still called "Cadeira - Parcela 3/3". It misleads the
  reader and the next statement (which says "Parcela 2/2") seems not to match what the register
  says; matching itself uses the plan's number and count, so it still works. Wanted: every change
  that renumbers or resizes a plan also rewrites the marker of the descriptions it generated
  ("Parcela n/N"), for the forecast and the posted installments alike, and only when the description
  still has that generated form (a name the user edited is left alone). To decide when detailing:
  what to do with an imported installment whose description is the bank's text (it is kept as the
  bank wrote it), whether "Mudar quantidade ou total" counts, and a Go test per operation (detach,
  resize, group, cancel the rest) plus the mock port.

  **Decisions (confirmed 14/11/2026, with one change below):**
  - **One helper, one rule.** `planWriter.post` builds `"<plan.description> - Parcela n/N"`
    (`internal/bookkeeping/installments.go`). Add the inverse in the same place:
    `refreshInstallmentDescriptions(ctx, tx, plan)` reloads the plan's installments (forecast and
    posted) and, for each, rewrites the description **only if it equals the generated form for the
    number and count it had before the change** (`"<plan.description> - Parcela <old no>/<old
    count>"`); then writes the new form. Any other text (a name the user edited, the bank's own
    text of an imported installment, a description that carries a different base name) is left
    untouched. Because the comparison is against the old values, the helper takes the old
    `(no, count)` pairs captured before the renumbering, not a regex over the new text.
  - **Operations that call it** (each already runs in one DB transaction and bumps
    `change_counter` once, so the rewrite joins that same transaction): `DetachInstallment`
    ("Tirar da compra", renumbers the rest by date), `ResizeInstallmentPlan` ("Mudar quantidade ou
    total": yes, N changes, so it counts), `CancelRemainingInstallments` (the plan's count shrinks
    to what is left), `GroupAsInstallments` (when lines join an existing plan or are numbered by
    date), `EditInstallments` and `AnticipateInstallments` (check each: call the helper only if
    it changes numbers or the count).
  - **Imported installments:** an installment promoted from a statement keeps the bank's text as
    its description (it no longer matches the generated form, so the rule above leaves it alone).
    The badge in the register already shows the plan's `n/N` from the columns, so the marker
    never disagrees with the badge; only the text can differ from the number, and that is the
    bank's wording, kept on purpose.
  - **Payee and base name:** the plan's `description` is the base; if the plan itself is renamed
    elsewhere, that is a different operation (not in scope).
  - **Existing data:** a one-off repair for ledgers already carrying stale descriptions (the user's
    "Cadeira - Parcela 3/3" case) is not a migration; it is fixed by hand with the details panel,
    or by a "Corrigir descrições" action on the plan dialog only if the user asks. Do not add a
    migration that rewrites descriptions.
  - **Matching is unaffected:** it uses `installment_no` and `count`, not the text. A Go test pins
    that matching still works after a rewrite.

  **Acceptance criteria:**
  - [x] After detaching installment 2 of 3, the former 3 is numbered 2 and its description says
    "Parcela 2/2" (also when it is still a forecast); the detached one leaves the plan and keeps
    its own text (it is no longer a plan installment).
  - [x] Resizing a plan (count and/or total) rewrites "n/N" of every generated description, for
    forecast and posted installments alike; new installments created by the resize use the new N.
  - [x] Cancelling the remaining installments and grouping lines into a plan leave every
    description consistent with the plan's numbers.
  - [x] A description the user edited, and an imported installment with the bank's text, are never
    rewritten; a test per case.
  - [x] One Go test per operation (detach, resize, group, cancel the rest, edit, anticipate) that
    also runs `CheckIntegrity` and asserts `change_counter` rose by exactly one.
  - [x] The mock port (`frontend/src/mocks/installments.ts`) applies the same rule, with a
    Vitest case; one Playwright check on "Tirar da compra" showing the register text updated.
  - [x] `docs/` rows: this file, and the installments section of `technical-decisions.md` (the
    description is generated, rewritten only while it still has the generated form).
  - **Out of scope:** rewriting the bank's text, a data migration, renaming a plan.
  - **As built:** the generated form is recognised with **any** numbers ("<base> - Parcela n/N"), not only the
    old pair (decided with the user 14/11/2026), so a description already stale (the "Cadeira - Parcela 3/3"
    case) is fixed the next time its plan changes. Cancel keeps the plan's count (it marks the plan ended), and
    edit and anticipate do not renumber, so only detach, resize and group refresh the text. Matching still uses
    `installment_no`/`count`, untouched; the existing import-matching tests cover it. Go tests in
    `internal/cards/installment_descriptions_test.go`; Vitest on `refreshedDescription`; the "Tirar da compra"
    E2E checks the register text.

- **T8: Update the README (requested 28/10/2026; done 02/12/2026 as M11-S5, which records what shipped; the text below is the
  request).** `README.md`
  (25 lines) still describes the project as it was at M1-S1: it only lists dev, build, test, vet
  and check, says "the first build generates the bindings", and points to the dev page
  `#/dev/componentes`. It says nothing about what the app does today (multiple ledgers, import,
  tags, sync, cards and recurrences), the e2e task, the privacy rules or the layout of the repo.
  Wanted: a README that a person opening the repository for the first time can use to understand
  and run the project. Scope for whoever picks it up:
  - **What it is:** a short description and the current feature list, taken from `docs/project.md`
    and the milestones actually done (M1 to M4 built; M5 outline), not from plans.
  - **Run it:** requirements and versions (Go, Node, Task, Wails v3 CLI, Playwright's bundled
    Chromium with `pnpm exec playwright install chromium`), and the commands of `AGENTS.md` and the
    `Taskfile.yml` as they are today (`task e2e`, `task design:tokens`, `wails3 build`), checked by
    running them, not copied.
  - **Where things are:** a short map of the repo (`internal/`, `services/`, `frontend/`, `docs/`,
    `testdata/`) and links to `AGENTS.md`, `docs/project.md`, `docs/technical-decisions.md`,
    `docs/backlog.md` and the design system.
  - **Privacy and data:** that real statements and ledger databases never go in the repo, where
    local samples live (`local/`), and that the app keeps its data outside any sync folder.
  - **Language:** English, like the rest of the documentation; the app itself is PT-BR.
  - **To decide when detailing:** whether to add screenshots (they must use synthetic data only),
    a license line (the repository may open later, see Ideas), and a status badge section once T1
    brings a CI.
  - **Keep it current:** the README is not a source of truth; it points to `docs/`. It only needs
    a change when the commands or requirements change.
  - **Out of scope:** application behavior, rewriting `docs/`, a contribution guide.

- **T9: Follow-ups of M5 (found 29/10/2026; reviewed in the app 14/11/2026; done 14/11/2026).** Small items left by the M5 build, none of which blocks the milestone. Reviewed in the real
  window on a test livro: the Caixa filter bar item (the tab now has its own 3/6/12 months control) and
  the repeated "Próximos agendados" Home card (only "Próximas contas" is left) are already solved.
  - **Register links from reports:** "Ver lançamentos" in Gastos (and the links of Orçamentos and
    Comparar tags) opens the first real account (`ReportsSpending.svelte` `registerAccount`) and the
    register ignores `de`/`ate` (`registerLinkFromPath` parses them, `App.svelte` never passes them).
    Seen 14/11/2026: Alimentação in November opened Conta Corrente with all 28 entries of every month,
    and the card spending of the same tag was not there. **Decided with the user 14/11/2026:** a
    new **all-accounts entries list** (no fixed account, a Conta column, the same filters as the
    register plus `de`/`ate`), which every report link opens with its tag and period, so its total
    matches the report; Contas gets a "Todos os lançamentos" link that opens it unfiltered. No new
    sidebar item. The per-account register also reads `de`/`ate`. This unblocks S5's open criterion
    "the distinct total equals the register's total" (add that test).
  - **Caixa chart:** the lowest point is in the summary and as a badge in the table, not on the chart;
    mark it there. Add a service-level Go test for cash flow (only `internal/reports` has one).
  - **Home "Gastos do mês" card:** since UX3 it lists the budgets, but a tree without a budget still
    closes the list (seen 14/11/2026: "Quem R$ 85,00", a spending already counted under Alimentação).
    **Decided with the user 14/11/2026:** Personalizar lets the user pick which trees without a
    budget the card shows; a tree starts **shown** (a new livro and a new tree look as today), and the
    user hides the ones that repeat spending, such as "Quem". The overlap notice stays while two shown
    groups can count the same spending. The choice is saved per livro with the Home layout.
  - **Fixtures in git worktrees:** the repository uses `core.autocrlf=true` and `.gitattributes` only
    covers `.githooks/*`, so the Mercado Pago PDF fixtures can turn CRLF in a fresh worktree; add
    `*.pdf binary` (and the other fixtures) so parallel work in worktrees runs the full Go suite.
  - **Mock `report_filter_unknown_tag` on Gastos:** not reproduced on 14/11/2026 (reloading Relatórios
    on the mock build logs no such error); check once with a tag in the filter, drop it if still clean.
  - **Budgets (test notes only):** the realized amount costs one query per budget (bounded, fine
    today); installments are tested as card entries on different dates, not through the
    installment-plan API.
  - **Out of scope:** new report types.
  - **As built (14/11/2026):** fixtures keep their bytes (`.gitattributes`); the register reads `de`/`ate`;
    `#/lancamentos` lists every account's entries (`RegisterService.All`, its `sum` equals the spending report's
    total for a tag and period, Go test `TestAllEntriesSumMatchesReports`) and is what report links and the
    Contas button open; the Caixa chart marks its lowest point (`LineChart` `mark`) and has a service test;
    Personalizar hides trees without a budget from "Gastos do mês" (meta `home_hidden_trees`, the hidden root
    ids; a tree starts shown). The mock `report_filter_unknown_tag` was not reproduced (only raised when a
    saved set is applied, and those calls swallow the error), so nothing changed there. The budget test notes
    stay as notes.

- **T5: Schedules adjust for weekends only; drop the holidays feature (decided and done
  27/10/2026).** After validating M4 in the real window the user did not like the holidays feature
  (the Configurações card, the custom holiday list, the Carnival switch). A short survey of GnuCash,
  Actual Budget, Firefly III and ZeroSum showed that they offer only a weekend rule (keep, previous
  weekday, next weekday) and none of them handles holidays (regional, needs yearly upkeep). Decision:
  **option B**, keep the weekend adjustment with its three choices ("manter a data", "ir para o dia
  útil anterior", "ir para o próximo dia útil") counting Saturday and Sunday only, and remove
  everything about holidays. Scope for whoever picks it up:
  - **Core:** `internal/schedule/holidays` becomes a weekend-only business-day check (or the
    package goes and `internal/schedule` keeps the check); `bookkeeping/holidays.go`,
    `bookkeeping/schedules.go` (the calendar passed to occurrence generation and previews),
    `db/holidays.go`. The adjustment names stored in `scheduled_transactions` (`none`, `previous`,
    `next`) do not change, so no schedule needs migrating.
  - **Data:** a new migration drops the holiday tables and settings created by `00014_holidays.sql`
    (never edit an applied migration). Forecasts already generated with a holiday-aware date are
    regenerated by the existing "when the template changes" path; check that a holiday date a user
    had added no longer moves anything and that nothing realized is touched.
  - **Services and bindings:** remove `HolidayService` (`services/holidays.go`, registration in
    `main.go`) and the holiday arguments of `ScheduleService`.
  - **Frontend:** remove `HolidaySettings.svelte` and its place in `Settings.svelte` (the screen goes
    back to Tema, Sincronização, Cópias de segurança), `lib/holidays.ts` and its tests, the mock
    (`mocks/holidays.ts` and the hooks in `accounts.ts`, `schedules.ts`, `services.ts`), the
    `holidays_*` and `holiday_*` messages and the holiday error codes in `errors.ts`; the weekend
    wording of the schedule form's adjustment can stay ("Quando cair em fim de semana ou feriado"
    becomes "...em fim de semana").
  - **Tests and docs:** drop `e2e/holidays.spec.ts` and the holiday cases of the Go and Vitest
    suites; keep a weekend adjustment test in each layer (previous, next, none, a month that starts
    on a weekend, the Carnival and holiday cases gone). Update `project.md`, `technical-decisions.md`
    (the holidays section and a changelog row, the S5 story marked as superseded here) and this file.
  - **Out of scope:** any other schedule behavior; adding holidays back as an optional extra later
    (it can return as an idea if a real need appears).

- **T10: Evaluate Vitest browser mode for component tests (requested 12/11/2026; done 12/11/2026: adopted, narrow scope).**
  Check Vitest browser mode with `vitest-browser-svelte` on the bundled Playwright Chromium (never a branded
  browser) for testing the UX2 components (`Amount`, `Badge`, `ListRow`, `RowActions`, `Menu`, `MoneyInput`…)
  in isolation: Svelte 5 runes, Paraglide and the Pomar CSS, speed against the E2E equivalent, and the cost
  of the new dev dependencies per `technical-decisions.md`. Use the count from T11 of E2E tests that really
  check one component.
  Outcome: a recommendation, adopt or not, with a first component as proof.

  **Shipped 12/11/2026 (decision: adopted, narrow scope).** `vitest-browser-svelte` and `@vitest/browser-playwright`
  (both devDependencies, pinned with `vitest` to 5.0.5) run `*.browser.test.ts` files in Playwright's bundled
  Chromium, headless, with the real Svelte 5 runes, Paraglide messages and the Pomar CSS. One `vitest.config.ts`
  with two projects (`unit` in Node, `components` in the browser); `task test` runs both. Cost: a browser test
  starts in about 0.1 s against 1.2 to 2 s of page load and ledger setup for the E2E equivalent (the 15 component
  tests run in 1.7 s). Limits: Svelte snippets cannot be written in a `.ts` test (a harness in `src/test/` holds
  such compositions), and it only pays for a component that needs focus, the top layer or computed CSS. Rules for
  where a test belongs are in `technical-decisions.md` (*Testing*).

- **T11: Map the test suite and cut what is redundant (requested 12/11/2026; done 12/11/2026).**
  The E2E suite has 344 tests and takes about 5 minutes. Map what each spec protects and find overlaps
  (the same behavior checked in several specs). Merge or drop what is redundant, and fix or replace the
  flaky chart tooltip spec (`tag-colors.spec.ts`). Also count the E2E tests that really check one component
  in isolation (menu keyboard, row actions, money field…): that number feeds the decision of T10.
  Outcome: a lighter suite with the same coverage of the domain rules and the main flows.

  **Shipped 12/11/2026:** the suite is mapped test by test (class F user flow, C one component, L logic, V layout,
  D duplicate). **344 tests / 216 s wall (4 workers) became 300 tests / about 198 s (3.3 min)**, all passing, with
  the same domain-rule coverage: 44 fewer tests by merging tests that rebuilt the same ledger (sync, reports,
  navigation, schedules, opening balance, review, tags, consistency) and by cutting true duplicates (two import
  "fits the window" loops covered by `layout.spec.ts`, two ListRow "one line" checks covered by `ui-fixes.spec.ts`,
  a repeated segmented-button check, the sidebar-vs-shortcuts order check folded into the shortcuts test);
  layout, page-container and Início "fits" loops run the bracketing sizes (960 and a large scaled window) instead of
  every combination. Every merge keeps all its assertions. **Test seed:** E2E tests start with accounts, tags and
  entries already in the mock bindings (`openLedger(page, { accounts, tags, entries })`, see `technical-decisions.md`)
  instead of building them through dialogs, in over 100 `openLedger` calls across 45 specs whose subject is not the creation; the tests of the
  new account, tag and entry dialogs still go through the UI. `newTag` and `spend` live in `e2e/helpers.ts`. The
  chart tooltip spec (`charts.spec.ts`) now waits for the bars and retries focus plus key, and no longer flakes
  (5 of 5 alone, and in the full suite). **Feed for T10:** 33 tests really check one component (menus, row actions,
  selection, chips, rail, chart components, dialog guards), 45 counting the borderline cases (Esc guards, the
  one-per-tree picker, Personalizar reorder, subtag-inside keyboard); 9 more are logic that Vitest covers or can
  cover, and 33 are pure layout checks that need a real browser. Not applied from the first proposals: the two
  sync-add refusal/cancel checks stay (they exercise the add-from-folder door, not the configure-folder one; the
  three refusals became one test) and the change-passphrase group became two tests instead of one.

- **T12: Move component checks out of E2E (requested 12/11/2026; done 12/11/2026, first wave).** Move the tests that
  T11 marked as component behavior to component tests as T10 decides (Vitest browser mode or plain Vitest), and record
  in `technical-decisions.md` the rule for where a new test belongs (domain, component, flow).

  **Shipped 12/11/2026:** the rule is in `technical-decisions.md` (*Testing*) and `AGENTS.md`. Moved to Vitest Node
  (extending `schedule.test.ts`, `netWorth.test.ts`, `chartColors.test.ts`): the next dates and sentences of the five
  "Repete" modes, the net worth value label ("Hoje" or the date; `currentValueLabel` extracted from
  `ReportsNetWorth.svelte`), and the chip/chart color equality. Browser mode: 15 tests (Menu 7, Dialog 3, ListRow 2,
  MoneyInput 2, Amount 1), every one checked by breaking the component on purpose. E2E went 300 to 297 tests
  (66 s wall, was 79 to 100 s): the old-path redirects, the `meses` mapping and the net worth label were already
  logic in Node; the menu keyboard and outside/Tab checks run in the browser project. **Left, on purpose:** Ctrl+1 to
  Ctrl+6 (the wiring of `App.svelte` to the route order; `routes.ts` cannot load in Node because of the Svelte
  icons), the tag-colors spec (it checks that the screens use the slot color; only the token equality moved), and
  most of the other 33 C-class tests, which need mock services, routes or several screens (register rows, chips
  that follow the sync state, charts, reports keyboard, budgets month control). Candidates for a later wave:
  `BudgetProgress` states and the month control, if they become components that take plain props.

- [x] **T13: Move personal preferences into the ledger (requested 12/11/2026).**
  Per the decision in `technical-decisions.md` (Personal preferences live in the ledger): move theme,
  content width and the remembered choices (last quick-entry kind, account that pays a card) from
  `localStorage` to the ledger's `meta`, with a one-time copy of the current machine values into the open
  ledger; the ledger picker keeps the last theme used on the machine; the sidebar state stays per machine.
  The customizable shortcuts idea (below) stores its keys in the ledger too.
  **Shipped:** `internal/bookkeeping/preferences.go` (whitelisted keys, validation, `pref.` prefix in `meta`, no counter bump when unchanged), `services/preferences.go` (`PreferenceService.All/Set`), `frontend/src/lib/preferences(.svelte).ts` (store, validation port, one-time migration), mock in `mocks/preferences.ts`. Keys: `theme`, `content_width`, `quick_entry.last_accounts` (JSON by kind), `pay_from.<cardId>`. Errors `preference_unknown` / `preference_invalid`. Not yet: the shortcuts keys (still an idea).

- **T14: Deterministic checks for docs and workflow consistency** (requested 13/11/2026; done
  13/11/2026). After the docs reorganization of 13/11/2026,
  keep the structure from drifting with checks that always give the same answer and cost almost
  nothing to run. No new dependency: a Go test with the standard library (for example
  `tools/docscheck`), run by `go test ./...` and `task test`, under a second. Living docs are
  `AGENTS.md`, `docs/technical-decisions.md`, `docs/decisions/*.md` except the changelog, and
  `docs/backlog.md`; history files (`docs/decisions/changelog.md`, `docs/backlog/*.md`) are exempt
  from the path checks. Exceptions live in an explicit allowlist that fails when an entry is no
  longer needed (as the UX2-S5 design guard does). Thresholds start from today's numbers so the
  check starts green.
  - **Links:** every relative Markdown link in `docs/`, `AGENTS.md`, the READMEs and
    `.claude/skills/` resolves to an existing file (template links in the skill allowlisted).
  - **Paths in text:** `docs/…md` and `internal/…` paths mentioned in the living docs exist.
  - **Package map:** the `internal/` tree in `AGENTS.md` lists exactly the directories under
    `internal/`.
  - **Indexes:** "Completed milestones and tracks" in `backlog.md` matches the files in
    `docs/backlog/`, and the index of `technical-decisions.md` matches the files in `docs/decisions/`.
  - **Size budgets:** `AGENTS.md` at most 14 KB, `technical-decisions.md` 25 KB, `backlog.md` 60 KB,
    each `docs/decisions/*.md` 40 KB; the failure says to archive or split.
  - **Changelog:** rows in date order; rows dated after 13/11/2026 at most about 600 characters.
  - **Open checks:** only unchecked items (`- [ ]`); a checked one must leave the list.
  - **Git hooks** in `.githooks/` (enabled once with `git config core.hooksPath .githooks`):
    `commit-msg` refuses a message that is not one `type: description` line or that carries a
    `Co-Authored-By` or other attribution line; `pre-commit` refuses a change to
    `technical-decisions.md` or `docs/decisions/*.md` without a row in the changelog, and only warns
    when code under `internal/`, `services/` or `frontend/src/` changes with nothing under `docs/`
    (internal refactors need no row).
  - **Decided 13/11/2026:** the Wails import check of T1 joins here (nothing under `internal/` or
    `services/` imports Wails); the migration hash check is left out.
  - **Out of scope:** Markdown style linting, spell checking, LLM-based checks, CI (no remote runner
    yet; the same test and hooks run there later), the rest of T1.

  **Shipped 13/11/2026:** `tools/docscheck` (`rules.go` pure rules with table tests, `repo.go` reading the
  repository, `allowlist.txt` with the reasoned exceptions) runs in `go test ./...` in about 0.1 s and as
  `go run ./tools/docscheck check`; `.githooks/commit-msg` and `.githooks/pre-commit` call it, `task hooks`
  enables them, `.gitattributes` keeps the hooks LF. Rules and hooks are described in
  `docs/decisions/testing.md` (*Consistency checks*). Added beyond the first scope: the Wails rule also
  covers `services/`, and `DOCSCHECK_SKIP_CHANGELOG=1` for typo-level decision fixes with the user's OK.

- **T15: Trim code comments (requested 13/11/2026; done 13/11/2026).** Many comments repeat
  the backlog (story ids, history of a decision) or say what the next line does. Keep only what the code
  cannot say: why a choice was made, a constraint or a workaround (such as the WebView2 crash in the filter
  panels), and the contract of an exported function or prop when its name is not enough. Story ids and
  history live in `docs/` and git, not in code. Done file by file, with an `AGENTS.md` rule so new code
  follows it; no behavior change.

  **Shipped 13/11/2026:** 367 source and test files trimmed across Go and the frontend (removing story/task
  IDs, decision dates, history notes, boilerplate headers, dividers and obvious restatements while keeping
  whys, constraints, contracts and directives); dead leftover popover handlers in
  `frontend/src/lib/components/FilterBar.svelte` removed; `design-guard.baseline.json` lowered (`Home.svelte`
  and `ImportFlow.svelte` `<style>` lines); `AGENTS.md` updated with the comment rule; and `tools/docscheck`
  gained the `story-id` rule (`docs/decisions/testing.md`).

## Changes without a story

- **24/10/2026, bring back a deleted livro from its sync folder:** choosing a folder whose livro is not on
  this computer offers "Trazer o livro", which runs the add-from-folder flow (`sync_folder_other_ledger`
  carries `ledger_id` and `registered_here`).
- **03/11/2026, Orçamento rows and chart axes:** budget rows grow with their content instead of
  overlapping in the fixed-height `.fp-tr`; chart x axes drop overlapping labels; month names capitalize
  the first letter only ("Novembro de 2026").
- **12/11/2026, Início "Próximas contas":** name alone on the first line and state on the second, then
  reworked: overdue rows in one red block ("N contas atrasadas", "Resolver"), then "A seguir", one line per
  row with the amount read per Pomar.
- **12/11/2026, Início without the "Sem tags" card:** the "A revisar" strip is the one place for untagged
  entries; the Contas row badge covers the per-account shortcut.
- **12/11/2026, Início without the "Lançar agora" card:** redundant with "Novo lançamento" (N) and the
  G/R/T shortcuts.
- **12/11/2026, Relatórios › Gastos limits:** the Mês a mês limit line was 100 times too high (centavos
  plotted against reais); every tag opens in Gastos and a single-tag filter shows its own limit line.
- **12/11/2026, simpler ledger picker:** the whole row opens the ledger; rename, password and delete in
  the row menu; "Novo livro" next to the title; a long list scrolls inside itself.
- **13/11/2026, overdue bills in Planejar:** "Próximos 30 dias" groups overdue entries in the same red
  block as Início, aligned with the rows under "A seguir".
- **13/11/2026, Início cards share one height** (`--home-card-height`, 420 px; content scrolls inside).
- **13/11/2026, account groups fold in Contas:** a group opens and closes from its name; the closed
  groups are kept per machine.
- **13/11/2026, no focus ring on the ledger picker at startup:** the last opened ledger keeps focus
  (Enter opens it), but its ring shows only once the keyboard moves (Tab, arrows) or focus leaves it.
- **14/11/2026, design system source in the repo:** the Pomar files live in `docs/design-system/`, so
  agents other than Claude Code read the same rules; the artifact is published from that folder.
- **14/11/2026, where a spending row leads:** in Relatórios › Gastos a row that opens the tag ends in `›` and
  one that opens the register ("Direto em …", "Sem tags") in `↗`; the hint below the list says so.
- **14/11/2026, open checks reviewed with the user:** the passphrase never reaches the log (Wails logs call
  arguments only at debug level, the app logs at info); deleting a ledger goes on when the vault refuses to
  forget its passphrase (a warning with the ledger id only); closing from the taskbar still asks; a ledger with
  an open password added from a sync folder asks for it; the Linux build and the touchpad overscroll were
  checked by the user; the M3 vault and half-synced checks were dropped by the user; Orçamento rows are one
  line since UX4-S10. The sync status now also refreshes on every saved write and when the ledger menu opens,
  so a tag or rule edit no longer leaves the "local changes" mark behind.
- **Fixtures keep their bytes in worktrees** (14/11/2026, from T9): `.gitattributes` marks `testdata/**` as `-text` and `*.pdf` as `binary`, so a fresh worktree on Windows (`core.autocrlf=true`) runs the importer tests unchanged.
- **Ctrl+F focuses the text filter** (requested 14/11/2026): in an account register and in Todos os lançamentos, Ctrl+F focuses and selects the text filter, which shows the key; elsewhere it does nothing and the command is not in the command bar. The webview's own find bar never opens (WebView2 browser keys are off in Wails, and the app cancels Ctrl+F on every screen). E2E `filter-shortcut.spec.ts`.
- **Ctrl+Alt shortcuts on AltGr layouts** (14/11/2026, found in the real window): on Windows layouts with AltGr, Chromium reports Ctrl+Alt+N as the character AltGr types ("ñ") without Ctrl or Alt, so recording saved "Ñ". Key recording and matching now read AltGr as Ctrl+Alt plus the physical key (`lib/keys.ts`, unit test in `keys.test.ts`); checked in the real window.
- **Ledger picker "⋯" follows the row actions rule** (14/11/2026, left over from the design audit idea that UX4 carried out): the "⋯" of each ledger appears on hover and keyboard focus of its row, like every other list; `RowActions` `reveal` now also works when its row holds it directly.
- **One write path and immediate transactions** (14/11/2026, from T2): every ledger write runs in `db.Write`/`db.WriteIf` (`internal/db/write.go`), which bumps `meta.change_counter` once; budget, report sets, ledger rename and open password had their own copies. The docscheck rule `one-write-path` refuses `BeginTx` elsewhere. Transactions begin `IMMEDIATE`: 16 concurrent read-then-write calls failed with `SQLITE_BUSY` before (`write_test.go`).
- **Sync failure ordering after the file swap** (14/11/2026, from T2): a receive whose file swap succeeded no longer reports a failure when the sync state cannot be stored (logged; the screens would have kept the old ledger); a swap that cannot reopen the file put back closes the session instead of leaving an entry without a database; restore, adding from the folder and the copy check close with `db.CloseFile`, which checkpoints the WAL and keeps the sidecars if that or the close fails. Tests in `receive_test.go` and `write_test.go`. Not checked: how the screens react to the session closing after a failed swap.
- **Mocks typed against the Go bindings** (14/11/2026, from T2): `frontend/src/mocks/contract.ts` makes `task check` fail when a mock service or function is missing or its parameters or results no longer match the generated bindings. The first run found the import plan lines without `forecast`, `installmentOffer` and `discount` in their type (added by casts) and account and tag lists typed `unknown[]`; all fixed. Behaviour drift stays in T2.
- **Screens reload after any write** (14/11/2026, from T2): `db.OnWrite` lets the shell emit `financeplus:ledger-changed` after every committed write; `ledgerActivity.changes` replaced `quickEntry.saved`, which about 25 kinds of write (batch edit, import, review tagging, rules, accounts, tags, payees, card payments, reconcile) never bumped. The mocks announce their writes the same way. `App.svelte` keeps its badges fresh with `keepFresh`; 49 empty catches became `logFailure`; the register ignores stale schedule names and forecasts after a fast account switch. Not checked in the real window.
- **Import commit in its own file, file size ratchet** (14/11/2026, from T2): `Commit`, its options and their checks moved from `importers/pipeline.go` (987 lines, now 573) to `importers/commit.go`; the six copies of the line-index check became `commitOptions.check`, which reports the lowest bad line. New docscheck rule `file-size`: 800 lines at most per source file, the five files above it may only shrink.
- **Code quality nits** (14/11/2026, from T2): screens use `formatCount()` instead of their own `Intl.NumberFormat`, `TagDialog` uses `var(--on-accent)` instead of `#fff` and `MoneyInput` takes its placeholder from `formatBRL`; the design guard now refuses hex colours and `new Intl.NumberFormat` in screens. Day and month arithmetic lives in `internal/dates` (three `validDate` copies, `addMonths`, `addMonthsClamped`, `clampDay`/`daysInMonth` removed). Docscheck rule `error-codes`; `report_today_invalid` got its text. `BudgetService` takes an injectable clock. Four raw queries moved from `bookkeeping` to `internal/db`. The single-instance id no longer carries a personal handle (`app.financeplus`).
- **In-SQLite ledger restore, read-only SQLite opens and settled reloads** (14/11/2026, from T2): `Session.ReplaceCurrent` (receive, "use the folder's version", backup restore) overwrites the open WAL ledger in place via `db.RestoreFile` using `modernc.org/sqlite`'s `(*sqlite.Conn).NewRestore` through `sql.Conn.Raw` (the one documented driver-specific exception in `docs/technical-decisions.md`), normalizing a mismatched `page_size` to a temp copy first, keeping the session open and rolling back inside SQLite on any failure (`ledger_replace_failed`, leaving `sync_replace_failed` for send) without closing, reopening, or renaming files on disk (removing `.db.replaced`, `.stale`, `-displaced.db`, `sync_replace_closed`, `sync_replace_kept_aside`, and frontend `replacing`). Read-only helpers (`Inspect`, `ReadMetaReadOnly`, `BackupFile`, `ReadFileStats`) open via a `file:` URI with `mode=ro` so they never create empty files or switch backups to WAL (`ledger_file_missing` when absent); verification and closed-ledger meta writes close with `db.CloseFile` (which checks the WAL checkpoint result). Preferences and ledger meta use `db.WriteQuietly` (refreshing sync status without reloading screens); `financeplus:ledger-changed` events settle in `lib/settle.ts` (75 ms debounce, 500 ms cap); the register keeps its rows and in-flight pages across keep-place reloads (`mergeReload`, `fetchPages`); `lib/toastLimit.ts` keeps the newest toast and drops self-closing ones before an error. Tests verify `db.RestoreFile` on Windows WAL (shrink/growth, `page_size` normalization, `sqlite_sequence`, pooled connections, mid-restore rollback, subprocess crash mid-`Step`), sync/restore failures and uncheckpointed WAL overwrite in Go, and `settle`, `register`, `toastLimit` in Vitest.
- **Screens load on demand** (25/11/2026): `App.svelte` imports each routed screen (Home, Register, Statements, AllEntries, Planejar, Organizar, Import, Reports, Settings, Sync, SyncChoice, Placeholder, DevComponents) with a dynamic `import()` inside `{#await}`, so Vite splits them into their own chunks and the first paint loads only the shell and the open screen. Dialogs, the ledger picker and the command bar stay static. Type check, Vitest and the full E2E suite pass; not checked in the real window.
- **Cash flow account picker layout** (26/11/2026): in Relatórios › Caixa the account popover kept names centered and wrapped; names now sit next to the checkbox on one line, balances align right, and the popover is anchored to the right edge of its button. Checked by the user in the real window.
- **English UI translation** (27/11/2026): added `en` locale alongside `pt-BR` in `frontend/messages/en.json` with Paraglide `["globalVariable", "baseLocale"]`, reactive `locale` store (`lib/locale(.svelte).ts`) persisted as a per-ledger preference with a `localStorage` copy (`financeplus.locale`) for the ledger picker, Settings and Command Bar language switcher, locale-aware formatting (`format.ts`, `DateInput`, `search.ts`, charts, schedules, cards, importers), key/placeholder parity test (`i18n.test.ts`), and Playwright E2E (`locale.spec.ts`). Not yet checked in the real Wails window.
- **Shortcuts list behind a second click** (27/11/2026, asked by the user): Configurações shows a "Atalhos do teclado" card with the count of shortcuts and of changed keys and "Ver e alterar atalhos", which opens the editor in a dialog; `e2e/shortcut-keys.spec.ts` opens it first.
- **Coverage floors restored** (27/11/2026): `internal/sync` was at 81.4% against its 82.0% floor (lowered to 81.4 during M9), and M9 left `internal/reports` (90.2% < 92.0%) and `internal/importers` (87.7% < 88.0%) below theirs. New tests cover the folder error codes and the no-keyring case, the currency conversions of net worth and the cash flow (rate per month, a dollar loan, no rate yet), the report input checks and name ties, and how an imported line in another currency becomes main value and quantity; the sync floor is back to 82.0.
- **Backups behind a second click** (27/11/2026, asked by the user): the "Cópias de segurança deste livro" card shows the newest copy and "Ver todas (n)", which opens every copy in a dialog (restoring closes it first); `e2e/backups.spec.ts` opens it.
- **Início card layout** (28/11/2026, reported by the user): the cards were 420 px high whatever they held, the third one wrapped beside an empty column and empty states sat left of center. A shared `CardGrid` replaces the screen's grid and the two copies of the height (`docs/decisions/frontend.md`); guards in Vitest browser mode and E2E.
- **Empty picker with one action** (29/11/2026, asked by the user): with no livro, "Adicionar de uma pasta de sincronização" is no longer a second button in the empty state; it stays in the "⋯" next to the title, the same place as when there are livros. "Novo livro" is the only visible action.
- **Possible-duplicate hint wording** (01/12/2026, M10-S3/S4 real-window review): the hint said the entry was made "à mão" even when it came from another import; it now says "você já tem". The match toggle, "Já lançada" badge, mapping step and profiles were checked in the real window with synthetic files (960 and 1280 px, dialogs at 1024 × 500): no layout defects.
- **Backups of the same instant** (02/12/2026, found by the first CI runs): two folder-file copies written in one millisecond shared a name and the second replaced the first without an error; every backup now takes the next free name, and a snapshot no longer fails in that case.
- **Report E2E reading the address too early** (02/12/2026, a CI run on Linux): some report specs compared the address right after an action; they now wait for it.
- **Two-plans E2E clicking the wrong badge** (02/12/2026, a CI run on Linux): the register was still reloading after an anticipation and the click landed on the other plan; the spec now picks the plan by its badge, by keyboard, and waits for the dialog to show it.
- **Installment plan dialog showing the previous plan** (02/12/2026, noticed while fixing the two-plans E2E): opening another plan showed the one opened before, with its buttons, until the new one loaded; it now shows nothing of a plan other than the one asked for.
- **Creating the account without losing the imported file** (03/12/2026, noticed on a first run with an empty ledger): with no account to import into, "Criar conta" left for Contas with no form open and the chosen file was gone. It now opens the new account dialog over the account step, on checking or card and in the statement's currency when the app offers it; the new account comes back selected. E2E `import.spec.ts`; checked in the mock build, not in the real window.
- **Import account step and invoice summary without their styles** (03/12/2026, reported by the user on a Windows build): the "no account" card was not centered, and the file facts, the account card, the notes and the card invoice summary showed browser defaults, because their rules stayed scoped in `ImportFlow.svelte` when the markup moved to child components. The rules now reach them, and the empty state sits in a centered `Card` like every other. E2E `import.spec.ts` and `import-mercadopago-card.spec.ts`; checked in the mock build, not in the real window.
- **Import committing an emptied transfer amount** (03/12/2026, found by reading the code in a UI review trial): in a foreign-currency statement, clearing the amount in a main-currency other account still enabled "Importar", which recorded the converted value no longer shown. The line now counts as missing an amount. Unit tests in `importing.test.ts`; not checked on screen (the mock build imports `BRL` statements only).
- **Design system in English** (03/12/2026, asked by the user): `docs/design-system/` (prose, token descriptions, CSS comments, preview metadata) translated; PT-BR interface wording stays quoted; four files and the brand asset group renamed. The published artifact is not updated yet (waits for the user's approval).
- **Review step for UI changes** (03/12/2026, asked by the user after another empty state off center): the `ui-review` skill and a two-axis review when a story closes (`decisions/testing.md`, Review before commit).
- **Empty state off center and unstyled budget warning** (03/12/2026, found by the review of unused components): the block `EmptyState` centers itself, local centering left Placeholder, Reports and Compare, the cash flow "no account" state sits in a centered card, and the budget's default-limit warning has its style and icon, as does the broken-rule hint in Regras; the published Pomar view waits for approval.
- **Selectors and cash flow accounts panel** (03/12/2026, seen on the Linux artifact and in the review of unused components): the closed selector draws the app's look instead of the system's, the five hand-written `<select>` use `Select`, and the Caixa account picker is a `Popover` (closes with Esc and a click outside). Fixed the same day after CI: `Select` follows a value changed from outside once the user has chosen by hand (applying a saved filter left the old period showing).
- **Provisional app icon** (03/12/2026, asked by the user): the Pomar mark (white plus on the accent square) in `docs/design-system/assets/Brand/financeplus-icon.svg`, replacing the Wails icon in the Windows executable, the icns and the running app; the drawn icon stays in *Ideas*.
- **Sync dialogs without a password vault** (03/12/2026, found by the Linux checks): the first send, set, change and add-from-folder dialogs no longer say the password becomes the ledger's on this computer there; they say it is asked at each send or receive and the ledger opens without one, as does the closing question on a first send.
- **Release 0.2.0 version** (04/12/2026): `build/windows/wails.exe.manifest`, which still carried the old number after `task version:set`, joined the files it writes and `version-files` checks.
- **Dropping a statement on the window** (04/12/2026, found by the Windows checks): the drag showed the blocked cursor on any screen and on the importer's zone; fixed in the frontend, covered by a real browser drag in E2E and tried by the user in a local Windows build; it failed on Linux (next fix there).
- **Resizing the window while the page scrolls** (04/12/2026, found by the Windows checks): the scrollbar took the press at the right edge and bottom-right corner; fixed with a strip the title bar keeps over that edge, covered in E2E and checked in a local Windows build (edge, corner, scrollbar beside the strip and maximized); passed on Linux on 07/12/2026.
- **Dropping a statement on the window on Linux** (07/12/2026, found by checking the Windows fix on Ubuntu 26.04.1, GNOME Wayland): the webview opened the file in place of the app; the shell now receives the drop. Tried by hand in both places; tests in Go, Vitest and E2E (retried on Windows by the user the same day).
- **Release 0.2.1 version** (07/12/2026): the two window fixes for Windows and Linux (file drop and resizing beside a scrollbar).
- **Crowded month labels in the charts** (08/12/2026, found by the M14-S1 check in the real window): the chart library measured the axis labels smaller than they are drawn, so they touched; it now gets the drawn size, covered by a browser test.
- **Pickers asked for with a button come ready to type** (08/12/2026, found by the M15-S1 check in the real window): after "Mudar" or "Escolher" the field had no focus and typing ran the app's shortcuts. The tag picker now opens (`startOpen`) and the payee field takes the focus (`startFocused`); the transfer account list and a new split part still do not.
- **Release 0.3.0 version** (08/12/2026): profiles and computer settings (M13), what the report's spending bars share (M14) and the import review in groups (M15).
- **Release skill** (08/12/2026): the order of the steps to prepare, publish and record a release (`.claude/skills/release/`), so it is no longer rebuilt from the previous release's history.
- **Transfer button cut by a fraction of a pixel** (08/12/2026, found by the CI of the 0.3.0 pull request): on Linux the longer direction label passed its column at the smallest window. The button has less side padding there and the test asks for room to spare.
- **Real-window check skill** (08/12/2026): `.claude/skills/window-check/`, with the synthetic profile generator moved into `tools/seed` (from the local M5 validation tool, without its expected-figures report).
- **Looser time limits in the tests** (08/12/2026): the large-fixture tests of reports, budgets and schedules no longer fail on a slow runner; their checks of the results are unchanged.
