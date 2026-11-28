# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M8 and UX1 to UX5 are archived in [`backlog/`](backlog/) (one file each).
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
- [M7: One-off forecasts](backlog/M7-one-off-forecasts.md): stories M7-S1 to M7-S5. Approved by the user and checked in the real window on 27/11/2026.
- [M8: The app's own title bar](backlog/M8-title-bar.md): stories M8-S1 to M8-S4. Built and checked on 27/11/2026 (Windows window, Linux in WSLg); three window checks in *Open checks*.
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
- [ ] **M8-S1:** resize the frameless window by every edge and corner, and close it with unsent changes (the send prompt shows).
- [ ] **M8-S4:** on a real Linux desktop (GNOME or KDE), the window manager's snapping and window menu with the frameless window. Everything else was checked in WSLg on 27/11/2026.
- [ ] **M6-S5:** a ledger with a password on Linux without a Secret Service: add from folder, send and receive ask for the password each time; protecting a ledger is not offered.

---

## M9: Other currencies (USD first)

**Goal:** each ledger has a main currency (BRL or USD to start) and can keep accounts in the other
currency next to the main ones (a dollar account in a BRL ledger, a real account in a USD one);
spending and transfers in that currency keep the rate they really had, and every total (Home, net
worth, reports, budgets) is in the ledger's main currency, without giving up double-entry rigor.

**Status:** drafted 27/11/2026 from the Ideas list (the only item left in the priority order of
26/11/2026); the decisions below were settled with the user the same day. The UI study of S2 and S3
is approved with screenshots before they are built.

**Checked in the real window** (27 and 28/11/2026, Windows; Linux in WSLg with a copy of the same
ledger): a USD account in a BRL ledger (opening balance, spending, a cross-currency transfer and editing
it, the rates and a manual rate, Contas, Início, Relatórios › Gastos, Patrimônio and Caixa), a USD
statement imported with no prior rate and its import undone, a dollar conta fixa confirmed with its
reais value, the English UI with two currencies, and a ledger kept in dollars. This check found that
schedules of a dollar account showed their dollars as reais (Planejar, the schedule dialog and Início
› Próximas contas); fixed on 28/11/2026.

**Tests (27/11/2026):** the mock now keeps value and quantity per split, the ledger's main currency,
and rates typed by hand plus the ones entries imply, so `e2e/currencies.spec.ts` covers an account in
another currency (opening balance, spending, a cross-currency transfer, the rates in Settings, the
"≈" and totals) and a ledger kept in dollars. Importing a statement in another currency (S7),
forecasts in such an account and reports still have no E2E: the mock import and reports do not
convert yet.

**Where the app is today:** money is `int64` centavos; every split already has a `currency` column
(default `'BRL'`, migration `00001`) kept for this, and `bookkeeping.Currency = "BRL"`. OFX
statements with another `CURDEF` are refused (`import_unsupported_currency`). The frontend formats
manually in `frontend/src/lib/format.ts`, `frontend/src/lib/atoms.ts` (`Amount.svelte`), and
`frontend/src/lib/components/MoneyInput.svelte` with literal `R$` and `abs % 100`.

**Model (GnuCash-style value and quantity, decision 1):**
- `accounts.currency` (default `'BRL'`): the currency an account counts in. Changeable only while it
  has no splits; placeholder groups count in `meta.currency`.
- `meta.currency`: the ledger's **main currency**, chosen when the ledger is created (default BRL)
  and fixed afterwards. `Income`, `Expenses`, `Equity` and the opening-balances account count in it.
- Each split keeps `amount` as its **value** in the ledger's main currency and gains a **`quantity`**
  in its account's currency. Same currency: `quantity = amount`. `splits.currency` (from migration
  `00001`) is **dropped** in M9-S1 to avoid duplication with `accounts.currency`. The transaction
  still balances on `amount`, so every rule, report and budget that sums `amount` stays right in the
  main currency.
- A split whose account is in another currency carries both numbers; the rate is strictly positive
  (`|amount| / |quantity|`), never stored apart from the entry.
- **Minor units per currency:** `amount` is in the main currency's minor unit and `quantity` in the
  account currency's minor unit, with the number of decimals taken from an ISO 4217 table in the
  core currency package (2 for BRL, USD and EUR, 0 for JPY and CLP, 3 for BHD), never assumed to be 2.
  Formatting, `MoneyInput` and the OFX parser ask that table (Mercado Pago stays BRL-only). Adding a
  currency later is then one entry in the list the UI offers, with no migration. Balances of a
  foreign account sum `quantity`.
- A **`prices`** table stores **manual rates only** (`date`, `currency`, `num > 0`, `den > 0`),
  reduced by GCD in **minor-unit terms** (`main_minor = round(foreign_minor * num / den)`).
  Conversion uses `math/big` with **half-away-from-zero** rounding (avoiding `int64` overflow);
  user-typed major-unit rates scale by `10^(main_dec - foreign_dec)`. "Newest rate on or before each
  date" is computed via a `UNION ALL` of `prices` and posted cross-currency `splits` (joined to
  `transactions` for `date`), with deterministic same-day tie-breaking (manual over entry, then
  newest id). Edits, deletes and import undo require zero `prices` maintenance. No rate is fetched
  from the internet (the app runs offline).

**Decided with the user (27/11/2026):**
1. **Model:** value and quantity per split, as above (not automatic "trading" accounts per currency,
   heavier to show to a non-accountant).
2. **Main currency:** chosen per ledger at creation, BRL or USD to start (decided with the user on
   27/11/2026: totals and every "≈" use the ledger's main currency, never a fixed BRL).
3. **Which accounts can be in another currency:** all asset/liability kinds except credit cards:
   `checking`, `savings`, `cash`, `investment`, `receivable`, `loan`. `credit_card`, `income_source`,
   and `Income` / `Expenses` / `Equity` stay in the main currency, so budgets and tags never mix
   currencies and card billing/installment cycles stay out of M9.
4. **Rate on entry:** spending from an account in another currency asks for the amount in that
   currency and shows "≈" in the main currency from the newest rate, editable.
5. **Opening balances:** setting an opening balance on a foreign-currency account (`CreateAccount` /
   `SetOpeningBalance`) requires the main-currency equivalent (prefilled from the newest rate on or
   before `OpeningDate` if one exists, otherwise editable/required, and recorded via the entry).
6. **Forecasts & recurrences:** `scheduled_transactions.amount` is stored in the account's currency
   (`quantity`), and `CashFlow` converts foreign forecasts dynamically at the newest rate.
7. **Exchange gains and losses:** not tracked; net worth just converts other-currency balances at the
   newest rate (no automatic adjustment entry).
8. **Import:** an OFX in another currency into an account of that currency inside M9, as S7, last.
   When no rate exists on or before a line's date, `Plan` leaves the main-currency value blank and
   requires user input in the review before `Commit`.

**Trade-offs considered:**
- *No trading accounts:* keeps 2 splits instead of 4 for non-accountants; trades away per-currency
  trial balance.
- *`Income` / `Expenses` fixed in the main currency:* keeps historical spending and budgets stable
  when rates move; trades away global pure-foreign spending totals (still visible in the foreign
  account's register).
- *No automatic exchange gain/loss entries:* keeps `Income` / `Expenses` free of FX noise and avoids
  lot/FIFO/average-cost tracking; trades away the strict accounting identity `ΔNetWorth = Income −
  Expenses` (month-to-month net worth reflects FX revaluation of foreign balances).
- *Credit cards kept in the main currency for M9:* Brazilian international cards bill in BRL and
  global debit cards work as `checking` in USD; foreign-billed credit cards can use `loan` in the
  meantime, and the model leaves the door open to support foreign-currency cards (`internal/cards/`
  + `installments.go`) in a future story.

**Stories:**

- [x] **M9-S1: Currency in the core.** Migration: `meta.currency` (`BRL` for existing ledgers),
  `accounts.currency`, `splits.quantity` (backfilled from `amount`), drop `splits.currency`, `NULL`
  guards/triggers for `quantity`, manual-only `prices` table. `db.CreateWithID` updates the 5 seeded
  root accounts to `meta.currency`; `db.Inspect` exposes `currency`. New core currency package
  with ISO 4217 codes/decimals, GCD reduction, and `math/big` half-away-from-zero conversion; the OFX
  parser asks it instead of assuming 2 decimals (Mercado Pago stays BRL-only). `internal/bookkeeping`
  validates: only the 6 allowed `Kind`s can hold another currency; main-currency splits have
  `quantity = amount`; foreign splits have non-zero `quantity` of the same sign as `amount`; an
  account's currency cannot change once it has splits. `SplitEdit`/`SplitDetail` support `Quantity`;
  `NewAccount`/`SetOpeningBalance` support the main-currency equivalent for foreign accounts;
  `BatchUpdate` refuses counterpart currency changes; `SetAccountClosed` checks own/per-currency
  balance (never summing mixed-currency subtrees); `ListAccounts` avoids raw cross-currency sums;
  `ReconcileStart`/`ReconcileFinish` sum `quantity`. `CheckIntegrity` verifies all currency
  invariants. Table-driven Go tests on every write path (`CheckIntegrity` after each); mocks follow
  the bindings. Update `docs/technical-decisions.md` and `docs/decisions/` alongside code.
  *Done when:* an existing ledger behaves exactly as before (all tests green), a ledger can be
  created in USD, and an account in the other currency holds balanced entries in the core.
- [x] **M9-S2: The ledger's currency and an account in another currency.** `format.ts`, `atoms.ts`
  (`Amount.svelte`), `MoneyInput.svelte` (including 0-decimal right-to-left digit entry without
  decimal separator, tested with a 0-decimal and a 3-decimal currency), and command-bar amount
  parsing (`search.ts`). New ledger dialog: main currency (Real, Dólar americano); the ledger
  picker does not show it (removed at the user's request on 27/11/2026). New account dialog: currency choice for the 6 allowed kinds, defaulting to the
  main one, plus main-currency equivalent on foreign opening balances (same in `OpeningBalanceDialog`).
  The account list, account card and register show an other-currency account in its own currency,
  with "≈" in the main currency only beside its balance; main-currency accounts show nothing extra.
  Pomar: pin exact symbols (`R$` / `$`) for both `pt-BR` and `en` and the other-currency rules in
  `valores.md`.
- [x] **M9-S3: Spending and receiving in another currency.** `Novo lançamento` from an account in
  another currency: the amount in that currency, the main-currency equivalent from the newest rate
  (editable, changes the rate), saved as value and quantity. Editing, details dialog (including
  advanced splits) and reconcile dialog support both amounts. Forecasts and recurrences:
  `scheduled_transactions.amount` stored in the account's currency (`quantity`), `RealizeForecast`
  takes `quantity` + `amount`, `ScheduleEstimate` averages `quantity`, and `schedule.Detect` compares
  `quantity` so FX swings don't break the 3% tolerance.
- [x] **M9-S4: Transfers between currencies.** Transferi between accounts of different currencies
  asks for both amounts ("Saiu R$ 5.500,00 · Entrou $ 1.000,00") and shows the resulting rate;
  two-foreign-currency transfers require an explicit main-currency `amount` in the core (disallowed
  in UI while only 2 currencies exist).
- [x] **M9-S5: Rates.** Configurações › Moedas e cotações (command "Ir para Moedas e cotações"); the card shows only the rate in effect per currency with "Ver histórico (n)", and the full list opens in a dialog (approved by the user on 27/11/2026, so the page does not grow with every entry): combined `UNION ALL` list (manual rates from `prices`
  + entry-derived rates from cross-currency splits), newest first; add and delete on manual rates
  only; the command bar finds it.
- [x] **M9-S6: Totals in the main currency.** `Home` (`AssetsTotal`/`LiabilitiesTotal` consistent
  with cards), `Contas` tree totals, `NetWorthRunning` (grouped by `(type, currency, month)` summing
  `quantity`, converted at each month-end rate, surfacing a note when months or accounts lack a rate)
  and `CashFlow` (dynamically converting foreign forecasts at the newest rate). An account with no
  rate yet shows its own currency and is left out of totals with a visible note. Budgets need no
  change (expenses are in the main currency).
- [x] **M9-S7: Import a statement in another currency.** OFX `CURDEF` pre-pass before amount parsing
  (decimal-aware, defaulting to 2 if omitted); an OFX whose `CURDEF` matches the account's currency
  is accepted (any other still refused). Each line's main-currency value uses the newest rate on or
  before its date, or stays blank in `Plan` when no rate exists yet (requiring user input in review
  before `Commit`), flagged in the review so it can be adjusted. Deduplication, `matchForecasts`,
  `BalanceCheck` and `planUndo` compare `quantity`; `StatusTransferPair` requires matching currencies
  and cross-currency own-account counterparts collect both amounts; `categorize` rules with
  `AmountMin`/`AmountMax` compare against main-currency `amount` (or account `quantity` when scoped
  to an account).

**Out of scope:** fetching rates online, currencies other than BRL and USD in the UI (the model takes
any ISO code; adding EUR later is a list entry), changing a ledger's main currency after creation, cards billed in another currency, exchange gain/loss
accounting, securities and quantities of investments (still a non-goal).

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

## Ideas (not committed)

Priority set by the user on 26/11/2026 (the rest stays unordered; one password per ledger became M6,
one-off forecast entries became M7, English UI translation shipped on 27/11/2026, the app's
own title bar became M8, and other currencies became M9): nothing left in the order.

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

- A custom app icon: design FinancePlus's own icon (taskbar, window, installer, shortcut) in place of
  the default Wails one, in the Pomar identity, with the sizes each platform needs.
- A dark theme pass over every screen (left out of the UX4 census, see `docs/ux4-findings.md`): capture each
  screen in the dark theme and turn what breaks a Pomar rule into stories.
- Study GnuCash's statement import (asked by the user on 13/11/2026): which formats it reads (OFX/QFX,
  QIF, CSV with column mapping, MT940/MT942, aqbanking sources), how it matches imported lines to
  existing transactions and accounts (Bayesian matching, duplicate detection), and list the features
  worth bringing here for wider compatibility, as candidate stories for the importers.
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
