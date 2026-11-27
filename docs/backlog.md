# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M5 and UX1 to UX5 are archived in [`backlog/`](backlog/) (one file each).
> Last updated: 27/11/2026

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

## M6: One password per ledger

**Goal:** each ledger has one optional password, used both to open it and to encrypt its sync file,
so the user has one secret to remember instead of two (the open password and the sync passphrase).

**Status:** detailed 26/11/2026 from the approved design. No story started.

**Builds on:** `config.Keyring` (`sync:<id>` today), the open password in `internal/ledgers`
(Argon2id hash in `meta.open_password_hash`, `ledger_password_invalid` with a fixed pause), the sync
send, receive, change-passphrase, add-from-folder and restore flows in `internal/sync`, and the
password and sync dialogs in the frontend.

**Dependency order:** S1 → S2 → S3 → S4; S5 after S3. Each story updates
`docs/decisions/ledgers-accounts.md`, `docs/decisions/sync-backups.md` and the changelog for what it
changes.

### M6-S1: The password lives in the keyring

**As a** user, **I want** my ledger's password kept only on my machine **so that** nothing about it
sits inside the ledger file.

- [x] One keyring entry per ledger (`ledger:<id>`); `ledgers.json` gains "has password" and "ask on
  this machine"; entries without them read as no password, ask off. Old `sync:<id>` entries are
  ignored (sync still reads them until M6-S3).
- [x] A goose migration drops `open_password_hash`; the Argon2id code and the database password
  operations go away. Old backups that still carry the key restore fine.
- [x] Set, change (current one first) and remove in Go; 8 to 256 characters; turning "ask" off needs
  the current password, turning it on does not. The current password is never refused for its length.
- [x] Open with "ask" on compares with the keyring entry in constant time, keeping the fixed pause on
  a wrong one; with "ask" off it opens directly. `Manager.List` reads the marker from `ledgers.json`.
- [x] Keyring entry missing on a never-synced ledger: it opens, `Open` reports `passwordLost` (the
  message arrives in M6-S2), and the marker is cleared. A keyring that fails while a password exists
  fails closed.
- [x] Go table tests for every case above. Also done here, ahead of M6-S3: the receive and restore
  "different open password" notice (`PasswordChanged`) is gone, since the password no longer travels.

### M6-S2: Password in the ledger screens

**As a** user, **I want** to set and manage the password where I create and configure the ledger.

- [x] Creating a ledger offers an optional password, typed twice.
- [x] The ledger settings set, change and remove the password and toggle "pedir senha para abrir
  nesta máquina"; the picker shows the lock only when this machine asks. Kept in the picker's row
  menu (decided with the user on 26/11/2026). A password missing from the keyring shows a notice to
  set it again.
- [x] All text through Paraglide; E2E on the mock build for set, change, remove and the toggle.

### M6-S3: Sync uses the ledger password

**As a** user, **I want** sync to use the same password **so that** I never type a second one.

- [x] Send and receive use the keyring entry with age and never prompt; the separate passphrase
  prompts, the "remember" choice and `Syncer.Forget` go away. The first send of a ledger without a
  password asks for one, which becomes the ledger password (decided with the user on 26/11/2026).
- [x] Changing the password on a synced ledger ends with a send under the new one (today's change
  flow). The other machine keeps opening with the old entry; its next sync fails to decrypt, asks for
  the current password and replaces the entry only after it decrypts. It happens on the Sync screen;
  the picker answers `ledger_password_synced` for change and remove (decided with the user).
- [x] Synced ledger with the keyring entry missing: it opens with a notice (a toast that stays), and
  the next sync asks for the password and checks it by decrypting.
- [x] Adding a ledger from the folder asks the password, checks it by decrypting, stores it with
  "ask" on. Restoring an encrypted backup asks only to decrypt and never touches the keyring.
- [x] `ReceiveResult.PasswordChanged` and its notice are removed (done in M6-S1).
- [x] Go tests on the two-machine harness for the change, the missing entry and add-from-folder.

### M6-S4: Sync without a password

**As a** user, **I want** to sync a ledger without a password only as a choice I made knowingly.

- [x] A ledger without a password syncs an unencrypted file (`<uuid>.fpl`); one place knows both file
  forms, and a folder holding both is an error (`folder_both_forms`).
- [x] Turning sync on without a password warns that the data will sit unencrypted in the cloud
  folder and offers to set a password (wording approved on 27/11/2026).
- [x] The sync panel shows "Sem criptografia" while that is the case.
- [x] Setting or removing the password on a synced ledger rewrites the folder file in the new form in
  the same flow; the old form moves to the backups only after the new file and the state are saved.
- [x] An unencrypted folder file for a ledger that has a password here always asks for confirmation
  ("A senha do livro foi removida em outro computador?"); refusing changes nothing. An encrypted file
  for a ledger without a password here asks for the password.
- [x] Go tests for every transition, including a swapped file and an interrupted rewrite.

### M6-S5: A machine without a keyring

**As a** user on a machine with no keyring (for example Linux without a Secret Service), **I want** to
keep using a ledger with a password there.

- [x] Send, receive and add-from-folder ask for the password each time on that machine; nothing is
  stored.
- [x] Opening with "ask" is not offered there, and the app explains why; setting a password is
  refused with `keyring_unavailable`.
- [x] Go tests with a fake unavailable keyring; manual check on a Linux machine goes to *Open checks*.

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

Priority set by the user on 26/11/2026 (the rest stays unordered; one password per ledger, the
first, became M6): 1. one-off forecast entries; 2. the app's own title bar; 3. other currencies,
starting with USD; 4. English UI translation.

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
- One-off forecast entries for planned non-recurring costs, such as planning a big event (asked by
  the user on 16/11/2026). Today a user can fake this with a `ScheduleDialog` rule ending after
  1 occurrence, which is unintuitive and mixes one-off planned expenses with recurring bills in
  Planejar › Contas fixas. Wanted: a natural flow to create standalone `forecast` transactions
  (single date, fixed/estimated/unknown amount, tags, account/card) that feed cash flow projection,
  statement previews, Home upcoming bills, and import matching, without appearing as recurring
  schedules. To decide: where creation lives (a "Previsto" toggle in `Novo lançamento`, a dedicated
  section/tab in Planejar, or both), whether standalone forecasts can be edited/grouped (e.g. for an
  event), and how overdue one-off forecasts behave in the register and Home.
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
