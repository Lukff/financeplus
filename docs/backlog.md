# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M5 and UX1 to UX4 are archived in [`backlog/`](backlog/) (one file each).
> Last updated: 14/11/2026

---

## Completed milestones and tracks

Archived with their stories, acceptance criteria and notes in `docs/backlog/`:

- [M1: Ledger core](backlog/M1-ledger-core.md): stories M1-S1 to M1-S15. The Linux build was checked by the user on 14/11/2026.
- [M2: Import + categorization](backlog/M2-import-categorization.md): stories M2-S1 to M2-S14. Verified by the user on 23/10/2026.
- [M3: Sync](backlog/M3-sync.md): stories M3-S1 to M3-S8. Checked by the user on Windows and Linux; the detailed vault checks and a half-synced file from a real cloud folder were dropped by the user on 14/11/2026.
- [M4: Cards + recurrences](backlog/M4-cards-recurrences.md): stories M4-S1 to M4-S8. Built and walked through by the user on a test livro; validated by the user on 12/11/2026.
- [M5: Budgets + dashboards](backlog/M5-budgets-dashboards.md): stories M5-S1 to M5-S10. Validated by the user on 12/11/2026.
- [UX1: Interface consistency and simplification](backlog/UX1-interface-consistency.md): stories UX1-S1 to UX1-S18. Validated by the user on 13/11/2026; three small checks in *Open checks*.
- [UX2: Atomic components](backlog/UX2-atomic-components.md): stories UX2-S1 to UX2-S5. Validated by the user on 13/11/2026.
- [UX3: Spending and budgets together](backlog/UX3-spending-budgets.md): stories UX3-S1 to UX3-S5. Checked by the user in the real window on 13/11/2026.
- [UX4: Layout consistency review](backlog/UX4-layout-consistency.md): stories UX4-S1 to UX4-S10. Approved by the user in the real window on 14/11/2026.

## Open checks

Built but not verified yet, one line each. Tick and remove a line once it is checked; a story keeps its
own unchecked boxes too.

- [ ] **Single instance** on macOS and Linux (checked on Windows only).
- [ ] **UX1-S15 door 4:** drop a file onto the real window; the rail mode shows only a dot.
- [ ] **UX1-S5:** a screen reader label pass of the row actions and `fp-menu`.
- [ ] **UX1-S10:** the expanded "Mais opções" dialog scrolls inside only when the window is shorter than 700 px.

---

## UX5: Command bar

One bar for commands and search, opened from any screen. Detailed with the user on 14/11/2026. The Pomar
`CommandPalette` page (today marked "planned") is the visual base; this track changes it from one mixed
list to two modes and updates the Pomar after approval.

**Shared decisions:**
- **One component, two modes.** Ctrl+K opens it in **command mode** (empty input, no prefix); "/" opens it
  in **search mode** (`/` typed in the input). Typing or deleting the `/` switches mode without closing the
  bar (changed from a `>` command prefix on 14/11/2026 at the user's request). "/"
  only opens the bar when focus is not in a text field.
- **Before typing,** each mode lists its own recent choices (last items picked in that mode), stored in
  the ledger like every personal preference (T13).
- Enter runs the highlighted item, arrows move, Esc closes and returns focus. Matching is case- and
  accent-insensitive (`textfold` rules, same as the rest of the app). All text through Paraglide.
- The shortcut registry that feeds the sidebar and the shortcuts dialog is the single source for screens
  and actions; the bar shows each action's own shortcut on the right. Ctrl+K and "/" are added to the
  shortcuts dialog when each mode ships.

### UX5-S1: Command bar with command mode (Ctrl+K)

**As a** user, **I want** to press Ctrl+K and type what I want to do **so that** I reach any screen,
action or setting without the mouse.

**Acceptance criteria:**
- [x] Ctrl+K opens the bar in command mode from any screen when no dialog is open; a second Ctrl+K or Esc
  closes it.
- [x] **Screens:** every sidebar screen ("Ir para …"), from the shortcut registry, plus Todos os lançamentos
  and Sincronização (only when sync is on).
- [x] **Actions:** new entry (Novo lançamento, Gastei / Recebi / Transferi), Importar extrato, Nova conta,
  Nova tag, Enviar / Receber (only when there is something to send or receive), Trocar de livro. "Paguei
  cartão" is left out: the quick entry has no such form (the statement pays from its own screen).
- [x] **Settings:** the content width toggles in place and shows Ligado/Desligado; the theme lists its three
  choices, marks the current one and applies a pick at once (three values, so no trip to Configurações).
- [x] Empty input shows the recent commands (`command_bar.recent`, eight per mode); with no history, the
  most common actions.
- [x] The `CommandPalette` component is in `DevComponents` and follows the Pomar (tokens, `fp-*`
  classes, no screen-local CSS).
- [x] The Pomar page is updated to the two-mode design (look approved by the user on 14/11/2026; the published view is updated separately).
- [x] Ctrl+K is listed in the shortcuts dialog; every registered shortcut is a command of the bar by
  construction (only `bar: false` leaves one out).
- [x] Vitest for ranking and mode parsing (`commands.test.ts`, recents in `preferences.test.ts`); E2E on the
  mock build (`command-bar.spec.ts`): open, filter, run an action, Nova conta / Nova tag, toggle a setting,
  Esc returns focus, the `/` prefix switches mode.

### UX5-S2: Search mode ("/")

**As a** user, **I want** to press "/" and type a name or an amount **so that** I find an account, tag,
payee or entry from anywhere.

**Acceptance criteria:**
- [x] "/" opens the bar in search mode with `/` typed (outside text fields, not over another dialog);
  deleting the `/` switches to command mode and typing it comes back.
- [x] Results grouped as Contas, Tags, Favorecidos, Lançamentos, at most five per group, with
  "Ver todos (n)" at the end of a group that has more.
- [x] **Contas** open the account register; **Tags** and **Favorecidos** open Todos os lançamentos filtered
  by that tag or payee. "Ver todos" of Contas, Tags and Favorecidos opens Contas, Organizar › Tags and
  Organizar › Favorecidos.
- [x] **Lançamentos** match description, notes and payee name; text that reads as an amount ("R$ 45",
  "45,90", "1.234,56") also matches the amount the entry moves. Picking one opens its account register on
  that day with the entry selected and focused; "Ver todos" opens Todos os lançamentos with the typed text
  (`?texto=`), whose text filter now also finds payees and amounts.
- [x] Entry search runs in Go (`RegisterService.All` with `text` and `amount`, five rows plus the total);
  only posted entries are searched, so there are no forecasts to label.
- [x] Empty input shows the recent picks of search mode (accounts, tags, payees; entries and "Ver todos"
  are not remembered), or a hint.
- [x] "/" is listed in the shortcuts dialog; the Pomar page shows search mode.
- [x] Go table tests for the query (payee text, amount, transfer, text or amount); Vitest for amount parsing
  and name matching; E2E on the mock build for accounts, tags, entries by text and by amount, "Ver todos"
  and nothing found. Payees are covered by the Go and unit tests only (the mock seed has no payees).

**Depends on:** UX5-S1.

### UX5-S3: Choose the keys of the shortcuts

**As a** user, **I want** to change the key of each shortcut in Configurações **so that** the app fits the
keys my hands already know. Requested 12/11/2026; detailed with the user on 14/11/2026.

**Decisions:**
- Every global shortcut can change except **?** (the shortcuts list, so it can always be found) and Esc
  (dialogs). The registry stays the single source: the shortcuts dialog, the command bar and the key hints
  on buttons (Novo lançamento N, Importar I, Recolher Ctrl B, the Ctrl F in the filters) show the key in force.
- The new key is **recorded**: "Alterar" waits for a key or combination, Esc cancels. Bare keys (letters,
  digits, "/") and combinations with Ctrl, Alt or Shift are accepted; a modifier alone is not a key.
- **Conflict:** a key already used by another shortcut shows "Já usada por …" with "Trocar", which gives
  the key to this one and leaves the other without a key (until a new one is chosen), or "Cancelar".
- Each changed shortcut has "Padrão"; "Restaurar todos" puts every key back. A shortcut may have no key.
- Stored in the livro as the preference `shortcuts` (only the changed ones, by shortcut id).

**Acceptance criteria:**
- [x] Configurações has a "Atalhos do teclado" card listing every shortcut with its key, grouped as in the
  shortcuts dialog, with "Alterar" (and "Padrão" when changed); **?** is listed as "Fixo".
- [x] Recording a key changes it at once; the old key stops working and the new one works.
- [x] A conflicting key asks first; "Trocar" leaves the other shortcut without a key. The key of **?** is
  refused ("é da lista de atalhos").
- [x] "Padrão" and "Restaurar todos" put the keys back.
- [x] Global shortcuts do not run while a key is being recorded.
- [x] Hints on buttons, the shortcuts dialog and the command bar show the key in force (none when empty).
  When "n" and "shift+n" both exist, Shift+N runs the one that names Shift.
- [x] Go and Vitest tests for the preference, key parsing from events and the overrides; E2E on the mock
  build (`shortcut-keys.spec.ts`): change, Esc, conflict and swap, reset, fixed key, kept after reopening.

---

## Technical tasks (not tied to a milestone)

Finished tasks are archived in [`backlog/technical-tasks-done.md`](backlog/technical-tasks-done.md).

- **T1: Strengthen the validation pipeline** (requested 24/10/2026; to be detailed with acceptance
  criteria before it starts). Today the checks are `go vet`, `go test`, the Vitest suite, the
  frontend type check and Playwright (`task test`, `task check`, `task e2e`). To add, all runnable
  locally with one task and repeatable in CI later:
  - **Static analysis (Go):** `staticcheck` or `golangci-lint` with a pinned, small rule set
    (errcheck, ineffassign, unused, gosimple, `sqlclosecheck`/`rowserrcheck` for the hand-written
    SQL), `gofmt`/`goimports` check, and `go mod tidy`/`verify` drift check.
  - **Static analysis (frontend):** ESLint with the Svelte 5 plugin (the runes-only rule of
    `AGENTS.md` enforced, no legacy `export let`, `$:` or stores for local state) and Prettier check;
    flag hardcoded UI strings outside Paraglide and unused i18n keys.
  - **Complexity and size:** cyclomatic and cognitive complexity limits (`gocyclo`/`gocognit` or
    the linter's equivalents; thresholds set from today's code so the gate starts green and only
    ratchets down), duplicate-code detection (`dupl`/`jscpd`) and a file-length warning.
  - **Security:** `govulncheck` (Go dependencies), `pnpm audit` for the frontend (production deps),
    `gosec` for the Go code (SQL built by string concatenation, weak crypto, file permissions),
    secret scanning (`gitleaks`) and a guard that no real statement, ledger database, snapshot or
    backup is staged (the privacy rule in `AGENTS.md`: `*.db`, `*.age`, `local/`, real `*.ofx`).
  - **Project invariants as checks:** a test or script that fails when a migration already applied
    is edited (hash of the shipped migration files), when a `ledger_id` column or a global
    `*sql.DB` appears, when a service returns user-facing text instead of `{code, params}`, or when
    a `Co-Authored-By`/attribution line is in a commit message.
  - **Tests as a gate:** race detector (`go test -race`) on the packages that use goroutines,
    coverage report per package with a floor that only goes up, and Playwright on the bundled
    Chromium only (never a branded browser, see `AGENTS.md`).
  - **Wiring:** one `task verify` that runs everything in a sensible order and stops at the first
    failure, a pre-commit hook for the fast subset (format, vet, lint, unit tests) and, once the
    repository has a remote runner, the same task in CI. Decide which checks block a commit and
    which only report. Record the chosen tools and versions in `technical-decisions.md` (new
    dependencies need justification there).
  - **Out of scope:** changing application behavior; fixing every finding at once (findings are
    triaged: fix, suppress with a written reason, or lower the rule).
  - **Already delivered by T14:** the Wails-import check and the attribution-line check in
    commit messages (`tools/docscheck`, run by the git hooks).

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
  1. **One write path for the change counter (M).** Sync's "local changed" depends on every write
     bumping `meta.change_counter` once, but begin/bump/commit is implemented five times:
     `bookkeeping.inTx` (canonical, unexported), `budget.write`, `reportsets`, ledger rename
     (`ledgers.go`) and `password_ops.go`. The import commit writes through `ImportWriter.Tx()`
     with direct `db.Insert*` calls, `sync/restore.go` sets the counter with a plain `SetMeta`, and
     `ledgers/add.go` writes meta without a bump. Action: one exported write helper used by all;
     narrow `ImportWriter.Tx()`; a test that fails on `BeginTx` outside the helper. If some paths
     stay outside `bookkeeping` on purpose, `AGENTS.md` says which.
  2. **SQLite write transactions (S).** The DSN (`internal/db/db.go`) has no `_txlock=immediate`
     and the pool is unbounded. Write helpers read and then write; in WAL a read-then-write
     transaction that overlaps another commit fails with a busy-snapshot error that
     `busy_timeout` does not retry, and the frontend fires parallel calls (route refreshers,
     background `TopUp`). Action: immediate transactions (or one connection) plus a
     concurrent-writers test. Found by reading, not reproduced.
  3. **Sync failure ordering after the file swap (S–M).** `receive.go`: if `UpdateSync` fails after
     `ReplaceCurrent`, the call errors although the ledger was replaced, and the stored state is
     stale. `ledgers/replace.go`: `reopen()` swallows its error (session says a ledger is open,
     `DB()` says none). `receive.go` and `restore.go` ignore the `Close()` error and then delete
     the `-wal` sidecar, which can lose the counter written by Restore. Action: one targeted test
     per ordering; checkpoint or check `Close` before removing sidecars; make a failed reopen
     explicit.
  4. **Mock ↔ Go drift (S first step, L full).** `frontend/src/mocks/` is 29 files and about 7.6k
     lines (4.3k on 26/10), plus mock-only ports of Go logic (`lib/businessday.ts`, `detect.ts`).
     The mocks declare their own types and import nothing from `frontend/bindings`, so
     `task check` never compares them with the Go contract; no contract test compares behaviour.
     Action: type `mocks/services.ts` against the generated bindings first; later, decide between
     a few smoke tests on the real services (import, post, sync) and accepting the drift
     explicitly.
  5. **Migration coverage (M).** 3 of 21 migrations have a data test (00010, 00019, schema v2);
     those are the only data rewrites today. Action: one table-driven test that builds a
     populated ledger at each old version (`MigrateUpTo`), opens it and runs `CheckIntegrity`.
  6. **Frontend refresh after writes (M).** `quickEntry.saved` is used as a global "ledger
     changed" signal; `App.svelte` repeats the route+focus refresh pair for sync, budget alerts
     and review; writes outside quick entry (batch edit, import, review) wait for a route change.
     49 empty `catch(() => {})` hide refresh failures, and a few fetch-in-effect calls in
     `Register.svelte` have no stale-response guard. Action: one ledger-changed signal bumped by
     every write, one refresh helper, failures logged.
  7. **Large files, with a real trigger (M each).** "Extract when a story touches it" did not
     work: `Register.svelte` (1,218 lines, 8 dialogs) was edited in 26 commits since 26/10 and
     grew. Also `ImportFlow.svelte` (1,404), `importers/pipeline.go` (987; `Commit` about 270
     lines with six copies of one bounds loop), `bookkeeping/installments.go` (1,019),
     `reports/cashflow.go` `CashFlow` (278 lines). Action: one extraction story each for
     `Register.svelte` dialogs, `ImportFlow` steps and `Commit`, plus T1's size ratchet so they
     stop growing.
  8. **Untested native surface (standing risk).** Folder dialogs, window-close interception,
     single-instance, OS keyring and half-synced cloud files are not in automation; Wails stays
     pinned at alpha. Not actionable until a Wails upgrade, which stays its own task.

  **Nits (one chore, about a day):**
  - Four screens build their own `Intl.NumberFormat` (`AllEntries`, `ImportFlow`, `Register`,
    `RulesApplyDialog`) instead of `formatCount()`.
  - `TagDialog.svelte` uses `color: #fff` instead of `var(--on-accent)`; `MoneyInput` placeholder
    `"0,00"`. Consider adding hex colours and `Intl.NumberFormat` to the design guard.
  - Date helpers duplicated: `validDate` three times, month arithmetic four or five ways
    (`budget`, `reports`, `cards`, `installments`, `schedule`). A small shared dates package.
  - `services/budget_progress.go` calls `time.Now()` while other services inject `now`.
  - No test compares Go error codes with `frontend/src/lib/errors.ts` (`report_today_invalid` is
    missing there).
  - Ledger rename commits the DB before saving the registry; a locked ledger is migrated before
    its password is checked.
  - Raw SQL outside `internal/db` in `bookkeeping/imports.go`, `import_forecast.go`,
    `preferences.go`.
  - The single-instance id in `main.go` contains a personal handle; the repo is treated as public.
  - Stale agent folders under `.claude/worktrees/` pollute repo-wide searches.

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

- A second wave of component tests (follow-up of T12, archived): `BudgetProgress` states and the month
  control move to Vitest browser mode if they become components that take plain props.
- One-time import of history from GnuCash.
- Envelope / zero-based budgets with rollover.
- Multi-currency UI.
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
- One password per ledger, for opening and for sync (raised by the user on 12/11/2026). Today the
  open password (optional, Argon2id hash in `meta`) and the sync frase-senha (age/scrypt, optionally
  remembered in the keyring) are separate. The idea:
  - The password is set when the ledger is created (optional), and is the same for opening the ledger
    and for encrypting the sync file.
  - It can be remembered on the machine (keyring) so it is not asked again; a per-ledger setting says
    whether this machine must type it to open the ledger.
  - Changing it: the next send goes with the new password. A receive that fails to decrypt means it
    changed on the other machine, so the app asks for it again (the current "changed on the other
    computer" flow).
  - Without a password the sync file is not encrypted. Going without one is an explicit choice of the
    user, never a default. This changes the current decision (the sync file is always age-encrypted)
    and needs a deliberate update of `technical-decisions.md`.
  Settled with the user on 12/11/2026: no migration (there are no real ledgers in use yet); the local
  ledger file stays unencrypted as today, and a remembered password stays in the machine's keyring.
  Still to decide: the wording of the explicit "no password" choice and of the warning for an
  unencrypted sync file in a cloud folder.
- A dark theme pass over every screen (left out of the UX4 census, see `docs/ux4-findings.md`): capture each
  screen in the dark theme and turn what breaks a Pomar rule into stories.
- Update `README.md` to the current state of the app (asked by the user on 13/11/2026): what it does,
  how to build and run it, the test commands, and where the docs live.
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
