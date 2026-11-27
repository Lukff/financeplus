# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M6 and UX1 to UX5 are archived in [`backlog/`](backlog/) (one file each). M7 is detailed below.
> Last updated: 27/11/2026

---

## Completed milestones and tracks

Archived with their stories, acceptance criteria and notes in `docs/backlog/`:

- [M1: Ledger core](backlog/M1-ledger-core.md): stories M1-S1 to M1-S15. The Linux build was checked by the user on 14/11/2026.
- [M2: Import + categorization](backlog/M2-import-categorization.md): stories M2-S1 to M2-S14. Verified by the user on 23/10/2026.
- [M3: Sync](backlog/M3-sync.md): stories M3-S1 to M3-S8. Checked by the user on Windows and Linux; the detailed vault checks and a half-synced file from a real cloud folder were dropped by the user on 14/11/2026.
- [M4: Cards + recurrences](backlog/M4-cards-recurrences.md): stories M4-S1 to M4-S8. Built and walked through by the user on a test livro; validated by the user on 12/11/2026.
- [M5: Budgets + dashboards](backlog/M5-budgets-dashboards.md): stories M5-S1 to M5-S10. Validated by the user on 12/11/2026.
- [M6: One password per ledger](backlog/M6-one-password.md): stories M6-S1 to M6-S5. Approved by the user on 27/11/2026; the manual Linux check without a keyring is in *Open checks*.
- [UX1: Interface consistency and simplification](backlog/UX1-interface-consistency.md): stories UX1-S1 to UX1-S18. Validated by the user on 13/11/2026; three small checks in *Open checks*.
- [UX2: Atomic components](backlog/UX2-atomic-components.md): stories UX2-S1 to UX2-S5. Validated by the user on 13/11/2026.
- [UX3: Spending and budgets together](backlog/UX3-spending-budgets.md): stories UX3-S1 to UX3-S5. Checked by the user in the real window on 13/11/2026.
- [UX4: Layout consistency review](backlog/UX4-layout-consistency.md): stories UX4-S1 to UX4-S10. Approved by the user in the real window on 14/11/2026.
- [UX5: Command bar](backlog/UX5-command-bar.md): stories UX5-S1 to UX5-S3. Verified by the user on 26/11/2026.

## Open checks

Built but not verified yet, one line each. Tick and remove a line once it is checked; a story keeps its
own unchecked boxes too.

- [ ] **Single instance** on macOS and Linux (checked on Windows only).
- [ ] **UX1-S15 door 4:** drop a file onto the real window; the rail mode shows only a dot.
- [ ] **UX1-S5:** a screen reader label pass of the row actions and `fp-menu`.
- [ ] **UX1-S10:** the expanded "Mais opções" dialog scrolls inside only when the window is shorter than 700 px.
- [ ] **M6-S5:** a ledger with a password on Linux without a Secret Service: add from folder, send and receive ask for the password each time; protecting a ledger is not offered.

---

## Technical tasks (not tied to a milestone)

Finished tasks are archived in [`backlog/technical-tasks-done.md`](backlog/technical-tasks-done.md).

- **T2: Code quality debt (reviews of 26/10 and 14/11/2026; consolidated 14/11/2026).** The hard
  rules of `AGENTS.md` hold: no Wails imports in the core, int64 money, no ledger mixing, runes
  only, no hardcoded UI text, synthetic `testdata/`. What follows is the debt found by the two
  reviews, checked against the code on 14/11/2026. Each item is picked up as its own task or story
  (detailed with acceptance criteria first); none changes product scope. Lint, CI and complexity
  limits belong to T1.

  **Judgement to keep:** trust the Go tests (`CheckIntegrity` after writes, the two-machine sync
  harness) more than Playwright as proof that the product is correct. E2E runs on a mock build
  served by `vite preview`: green means UI plus the TypeScript mocks, not UI plus SQLite, goose
  and age.

  **Real risks (highest leverage first):**
  1. **Mock ↔ Go behaviour drift (L).** `frontend/src/mocks/` is 29 files and about 7.6k lines,
     plus mock-only ports of Go logic (`lib/businessday.ts`, `detect.ts`). Their types now follow
     the bindings (`src/mocks/contract.ts`, checked by `task check`), but nothing compares
     behaviour. To decide: a few smoke tests on the real services (import, post, sync) or accepting
     the drift explicitly.
  2. **Migration coverage (M; on hold).** 3 of 21 migrations have a data test (00010, 00019, schema v2);
     those are the only data rewrites today. Action: one table-driven test that builds a
     populated ledger at each old version (`MigrateUpTo`), opens it and runs `CheckIntegrity`.
     On hold (14/11/2026): the migrations will be squashed once the app reaches its first version
     for real use; the test is written against the squashed set.
  3. **Large screens (M each).** The docscheck rule `file-size` keeps every source file under 800
     lines and the ones above it from growing: `ImportFlow.svelte` (1,405), `Register.svelte` (1,230,
     8 dialogs), `bookkeeping/installments.go` (1,019) and two mock files. `Register.svelte` shares
     selection, virtual paging and dialog state, and its table grid styles live in the screen, so
     splitting it needs a table component first; `ImportFlow` splits by step. One story each.

  **Nits left (small):**
  - Ledger rename commits the DB before saving the registry; a locked ledger is migrated before
    its password is checked. Both change behaviour on failure paths; decide before changing.
  - E2E `reports.spec.ts` "everything works from the keyboard" fails about 1 run in 10 under
    `--repeat-each=20` (the accounts popover is still open after Escape); seen on 14/11/2026 with
    and without the ledger-changed announcements, so it predates them.

  **Observations, no action planned:** `internal/db` is tested mostly through callers; card code
  spans `cards`, `bookkeeping`, `db` and `installment`; service adapters for backups, budgets and
  reports have no tests of their own (the core beneath is tested); services use
  `context.Background()` throughout.

- **T8: Update the README (requested 28/10/2026; to be detailed before it starts).** `README.md`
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

---

## M7: One-off forecasts

**Goal:** plan an expense, income or transfer that happens once (an event, a trip, a yearly tax)
as a forecast entry of its own, seen in every forward-looking view and kept apart from recurring
bills.

**Status:** detailed 27/11/2026 with the user; UI study approved the same day. S1 to S5 done 27/11/2026.

**Decided with the user (27/11/2026):**
- A one-off forecast is a transaction with `status = 'forecast'`, no `schedule_id` and no
  installment plan. No migration; no hidden one-occurrence schedule.
- Created from `Novo lançamento` ("Previsto") and from a new Planejar tab ("Avulsos"); Gastei,
  Recebi and Transferi can all be forecast.
- Amount: fixed; estimated (the typed approximate amount, counted in projections, flagged as
  "may change"); unknown (no amount, zero in projections, "Definir valor").
- Two splits only: with "Previsto" on, the advanced splits section is hidden. An event is several
  loose forecasts sharing a tag, never one forecast split in parts, and there is no group concept.
- Overdue: stays visible as "Atrasado" with confirm, adjust amount and discard; never removed on
  its own.

**Approved UI study:**
- `Novo lançamento`: under the type segment, a "Previsto" switch row ("Ainda não aconteceu. Entra
  nas projeções e no Início até você confirmar."). On: an "O valor é" small segment (`sempre o
  mesmo`, `uma estimativa`, `ainda não sei`, the schedule dialog's texts); "ainda não sei" hides the
  amount and says it counts as zero; the date row becomes "Data prevista" with "Em 1 semana",
  "Em 1 mês" and a date field; the save button reads "Salvar previsto"; a footer hint says forecasts
  have no advanced splits.
- Planejar › Avulsos (between Contas fixas and Orçamento): tag filter and "Novo previsto" on top;
  a card with "Total previsto" (count, and how many still have no amount) and "Já confirmado com a
  tag" (posted entries with the filtered tag); a table like the Contas fixas upcoming list (Data,
  Descrição, Tags, Conta, Valor, confirm, menu) with the red "Atrasado" group first and "Próximos"
  below; estimated rows show the "estimado" badge and "≈"; unknown ones show "Definir valor".
  Empty state: "Nenhum previsto avulso", suggesting a tag to group an event's costs.
- Transfers take no tags, so a forecast transfer never enters a tag filter or its total.

**Builds on:** forecast transactions and the NULL "unknown" amount (M4), `ForecastActions` and the
Contas fixas upcoming list, `QuickEntryDialog`, cash flow (`db.ListForecastSplits`), statement
previews, import promotion (`import_promotions`, two splits), Home upcoming
(`db.ListScheduleForecasts`).

**Dependency order:** S1 → S2 → S3 → S4; S5 after the rest. Pomar changes go in the story that
builds the screen; the published Pomar view is updated once, after the user approves them.

### M7-S1: One-off forecasts in the core

**As a** user, **I want** a forecast that is not tied to a rule to behave like any other forecast.

- [x] Create, edit, confirm (date defaults to the forecast date, editable; amount required when
  estimated or unknown), adjust amount and discard (a plain delete after confirmation, no undo) for
  forecasts without `schedule_id`; today `scheduleForecast()` refuses them. Two splits only.
- [x] Home upcoming includes one-off forecasts; the Contas fixas due list (`DueForecasts`) does
  not.
- [x] Cash flow, statement previews, the register's "Previstos" and import matching (same day
  window and tolerance) count them; import promotion and its undo restore a one-off as it was.
- [x] Never counted in balances or realized figures; Go table tests for each path and the ledger
  invariants.

### M7-S2: "Previsto" in Novo lançamento

**As a** user, **I want** to mark a new entry as planned **so that** I record it where I already
record everything.

- [x] The switch, "O valor é", "Data prevista" and "Salvar previsto" as in the approved study, for
  Gastei, Recebi and Transferi (new entries only; installments are hidden while it is on, and the
  quick entry has no advanced splits section to hide).
- [x] Pomar: the `QuickEntry` README shows the forecast state (the dialog is a screen, not a
  `DevComponents` entry; it reuses `Switch` and `Segment`, already in the catalog).
- [x] Texts through Paraglide; E2E on the mock build for the three amount kinds and a transfer
  (`e2e/entry-forecast.spec.ts`).

### M7-S3: Planejar › Avulsos

**As a** user, **I want** one place to review my one-off forecasts **so that** I see an event's
costs and what is still open.

- [x] The tab, list, overdue group, row actions (shared with Contas fixas: `ForecastActions` with
  `oneOff`, which offers "Descartar" and no "Pular esta") and empty state as in the approved study;
  "Novo previsto" opens `Novo lançamento` with "Previsto" on.
- [x] Tag filter (the tag and its descendants) with "Total previsto" and "Já confirmado com a tag",
  shown only while a tag is picked; unknown amounts count as zero and are counted apart.
- [x] Never lists schedule or installment forecasts (Go test); E2E for the filter, totals, confirm
  and discard (`e2e/oneoffs.spec.ts`).

### M7-S4: Overdue one-offs in Home and the register

**As a** user, **I want** a one-off forecast whose date passed to keep asking for my attention.

- [x] Home upcoming and the register show overdue one-offs as "Atrasado" with the same actions as
  schedule forecasts; nothing removes them on its own. Home has no row actions: its "Resolver" leads
  to Avulsos when the oldest overdue entry is a one-off. The register's "Atrasado" badge marks any
  overdue forecast of the account.
- [x] Editing a one-off keeps it a forecast (date, amount kind, payee, tags, account): "Editar
  previsto" (the row's pencil in the register and Avulsos, and the transaction details) opens
  `Novo lançamento` on it with "Previsto" on; turning it off posts it.
- [x] E2E for confirm and discard from the register, Home's overdue block and its "Resolver" link,
  and the edit (`e2e/oneoffs-overdue.spec.ts`; confirm and discard from Avulsos in
  `e2e/oneoffs.spec.ts`).

### M7-S5: Archive tags *(after the rest of the milestone)*

**As a** user, **I want** to archive an event's tag once it is over **so that** it stops being
suggested without losing its history.

- [x] "Ocultar nas listas de escolha" (`tags.hidden`) becomes "Arquivar" (the dialog checkbox and a
  row action "Arquivar" / "Desarquivar"); archived tags stay on their splits and in reports, as
  hidden ones did.
- [x] The Tags screen gathers archived tags in a collapsed "Arquivadas" group at the end of the
  tree (an archived tag with a live subtag stays in the tree, marked); unarchiving puts the tag back
  where it was.
- [x] Texts, `docs/decisions/tags-categorization.md` and E2E (`e2e/tags-archive.spec.ts`) updated.

**Definition of done:** a user plans an event's costs as one-off forecasts with a tag, sees them
in Planejar, Home, cash flow and statement previews, confirms or imports them as they happen, and
archives the tag afterwards.

---

## Ideas (not committed)

Priority set by the user on 26/11/2026 (the rest stays unordered; one password per ledger became M6
and one-off forecast entries M7): 1. the app's own title bar; 2. other currencies, starting with
USD; 3. English UI translation.

- A second wave of component tests (follow-up of T12, archived): `BudgetProgress` states and the month
  control move to Vitest browser mode if they become components that take plain props.
- Envelope / zero-based budgets with rollover.
- Investments with securities, quantities and prices.
- Opening the source (license choice, contribution guide for importers).
- A rule or alias action that proposes the other account for recurring transfers between the
  user's own accounts in the import review (follow-up of M2-S10).
- Adjust the opening balance from the import review's balance warning: when the statement balance
  and the account balance differ, offer to set the opening balance so they match (follow-up of
  M2-S14; the dialog and `AccountService.SetOpeningBalance` already exist).
- Evaluate a warning when the user records a transfer (and possibly any entry) dated before the
  opening balance of one of the accounts involved: today nothing is said, and the entry counts only
  from its own date, so it can look inconsistent next to the account's balance. To decide: whether
  it is a blocking error or a dismissible warning, which flows it covers (quick entry, edit, import
  review, batch edit), and whether it offers to move the opening balance earlier (follow-up of
  M2-S14).
- Create accounts without leaving the import: from the target-account picker before the review
  (when no account of the right kind exists, or none fits) and from the own-account transfer picker
  on a review line (M2-S10). To decide: reuse the guided account-creation dialog with the kind
  preselected from the file (bank or card) and, if the source gives one, the external account
  identifier remembered for the new account; where the new account lands in the tree; and how the
  review keeps its state while the dialog is open (follow-up of M2-S4 and M2-S10).

- The app's own title bar: a frameless window with a title bar drawn by the app (ledger name, drag
  area, minimize/maximize/close), in the Pomar look and following the theme, instead of the native
  Windows one. To decide: what it holds besides the window controls, and how it behaves on macOS
  (traffic lights) and Linux.
- A custom app icon: design FinancePlus's own icon (taskbar, window, installer, shortcut) in place of
  the default Wails one, in the Pomar identity, with the sizes each platform needs.
- A dark theme pass over every screen (left out of the UX4 census, see `docs/ux4-findings.md`): capture each
  screen in the dark theme and turn what breaks a Pomar rule into stories.
- Study GnuCash's statement import (asked by the user on 13/11/2026): which formats it reads (OFX/QFX,
  QIF, CSV with column mapping, MT940/MT942, aqbanking sources), how it matches imported lines to
  existing transactions and accounts (Bayesian matching, duplicate detection), and list the features
  worth bringing here for wider compatibility, as candidate stories for the importers.
- English UI translation (asked by the user on 13/11/2026): an `en` locale in Paraglide next to
  PT-BR, a language setting, and number and date formats that follow the locale. To decide: where
  the choice lives (machine or ledger) and how the design system vocabulary ("livro", "Gastei") reads
  in English.
- Other currencies, starting with USD (asked by the user on 13/11/2026). Today money is BRL only. To
  decide: currency per account or per ledger, how transfers between currencies are recorded
  (exchange rate, the double-entry trading-account pattern), how reports and net worth convert, and
  formatting (`Intl.NumberFormat` with the currency).
- AI features, off by default (drafted and set aside on 26/11/2026): an assistant that answers
  questions about the open ledger in plain Portuguese, and later an agent that suggests tags for the
  lines the current suggester leaves empty or low. Settled so far: the user enables it per ledger and
  picks the provider and model (remote API with their own key, local endpoint optional), keys in the
  OS keyring; Go computes every figure and the model only picks tools and writes the answer; writes
  are only proposals saved after the user confirms; both are measured on a synthetic evaluation set
  (accuracy and cost per question; tagging compared against `internal/categorize`). To decide before
  detailing: what ledger data may leave the machine, prompt injection through imported descriptions,
  the exception to "the core returns no user-facing text", the entry point (panel or command bar),
  and whether actions become a milestone of their own.
