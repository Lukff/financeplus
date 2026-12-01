# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M9 and UX1 to UX5 are archived in [`backlog/`](backlog/) (one file each); M10 is detailed
> below.
> Last updated: 01/12/2026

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
- [M9: Other currencies (USD first)](backlog/M9-other-currencies.md): stories M9-S1 to M9-S7. Checked in the real window (Windows; Linux in WSLg) and approved by the user on 28/11/2026; the missing E2E coverage is in *Open checks*.
- [UX1: Interface consistency and simplification](backlog/UX1-interface-consistency.md): stories UX1-S1 to UX1-S18. Validated by the user on 13/11/2026; three small checks in *Open checks*.
- [UX2: Atomic components](backlog/UX2-atomic-components.md): stories UX2-S1 to UX2-S5. Validated by the user on 13/11/2026.
- [UX3: Spending and budgets together](backlog/UX3-spending-budgets.md): stories UX3-S1 to UX3-S5. Checked by the user in the real window on 13/11/2026.
- [UX4: Layout consistency review](backlog/UX4-layout-consistency.md): stories UX4-S1 to UX4-S10. Approved by the user in the real window on 14/11/2026.
- [UX5: Command bar](backlog/UX5-command-bar.md): stories UX5-S1 to UX5-S3. Verified by the user on 26/11/2026.

---

## M10: Statement import: transfers and more formats

**Goal:** money moved between the user's own accounts is recognized on import whatever the bank, a
manual entry matched once stays matched, and more statement files can be imported.

**Status:** drafted 28/11/2026 from the [GnuCash import study](gnucash-imports.md); S1 (TED wording
pending) and S2 built on 29/11/2026, S3 and S4 on 01/12/2026, S5 on hold. Stories are in
priority order. The criteria of S4 and S5 rest on assumptions about files: each is revised against
a real sample (kept in `local/`) before it is built. S5 is on hold since 01/12/2026: the user cannot
get an OFX with `NAME` and `MEMO` or with several statements, and the Nubank OFX files (one
statement, no `NAME` per line) do not exercise it.
UI changes are approved with screenshots before they are built.

**Decided with the user (28/11/2026):**
1. A pair without a common `FITID` is suggested only when **both** descriptions read as a money
   movement (Pix, TED or own-money movement).
2. A suggested pair still defaults to **create**; linking is the user's click.
3. Matching a line to an entry only records the link: no import marks splits `cleared`.
4. All five studied items are detailed now. Importing a GnuCash book is **dropped**.
5. S1: choosing "Veio de" / "Foi para" offers the link when that account already has the other
   side, whatever the description says.
6. S1: linking removes the earlier transaction's payee (today it stays), and the undo restores it.
7. S2: a rule's account comes filled in on the review line, like a rule's tags; one that comes only
   from history is offered.

### M10-S1: Pair the two sides of a transfer between my accounts

**As** the user, **I want** the import to recognize a Pix or TED between my own accounts when I
import the second bank, **so that** it counts as one transfer and not as an expense and an income.

**Today:** without a common `FITID`, `Plan` pairs only lines whose descriptions both clean to
`internal`; a Pix reads as `pix_out` / `pix_in`. Choosing "Veio de" / "Foi para" on the second file
creates a new transfer beside the earlier income or expense, counting the money twice.

**Acceptance criteria**
- [x] A line is `transfer_pair` when another account has an imported line with the exact opposite
      amount, dated within 3 days, whose transaction is still a plain posted income or expense in
      the same currency, and both descriptions read as a movement: the outgoing one as `pix_out`,
      TED sent or `internal`, the incoming one as `pix_in`, TED received or `internal`. Pix refunds,
      purchases and boletos never qualify.
- [ ] TED wording is added to the cleaning table only for banks whose real text is known, with
      synthetic fixtures. No real TED text is known yet, so no TED line reads as a movement (see
      *Open checks*).
- [x] The same-`FITID` pair is still tried first; the closest date wins, then the oldest line; one
      transaction is claimed by one line.
- [x] The default stays **create**. The review line shows the other side (account, date,
      description) next to "Vincular".
- [x] Choosing in "Veio de" / "Foi para" an account that has an eligible other side (same amount,
      date, currency and transaction conditions, any description) offers to link to it instead of
      creating a second movement; the user can still create it.
- [x] A linked transfer has no tags and no payee; undoing the import restores both on the earlier
      transaction.
- [x] The mock import follows the same rules; tests cover both import orders, same-direction lines,
      two candidates, a different currency, the undo, and an E2E with two banks.

**As built (29/11/2026):** a line that is a possible duplicate of an entry of the account stays one
(left out by default) instead of becoming a pair by date; choosing the account still offers the
link. An installment of a plan, and an entry moved to another account since its import, are never
linked. The undo keeps a payee the user gave the transfer after linking it. A linked line counts
apart from the new entries, in the notice after the import and in the history, and the batch's
register shows it too.

**Out of scope:** joining two transactions already saved as income and expense; pairs between
currencies.

**Dependencies:** none.

### M10-S2: Rules and history that propose the other account

**As** the user, **I want** the review to know that a recurring line moves money to another of my
accounts, **so that** I do not choose it by hand every month.

**Acceptance criteria**
- [x] A rule can set **the other account** instead of tags and payee (the three never go together;
      not on a continue rule), with a migration; a deleted, closed or group account makes the rule
      broken, like its other references.
- [x] When such a rule wins, the result carries only the account: tags added by earlier continue
      rules are dropped. It does not apply to a line imported into that same account.
- [x] The review line comes filled with "Veio de" / "Foi para" and "Regra: <name>"; "Não é
      transferência" brings back the line's payee and tags. An account in another currency asks for
      its amount, as today.
- [x] Nothing is filled on a line that is a duplicate, possible duplicate or transfer pair, or that
      matches a forecast.
- [x] After the user chooses an account on a line, the review offers "Criar regra", prefilled with
      the description text, the direction and the imported account; saving it re-evaluates the
      other undecided lines.
- [x] Without a rule, a line whose description and direction were last imported into this account as
      a transfer to an account is **offered** that account (one click to accept).
- [x] The rule list and dialog show the new action; "Apply to the untagged" ignores such rules.

**As built (29/11/2026):** what a line gets when it is not a transfer (tags and payee, here, in
"Apply to the untagged" and in "A revisar") comes from the rules left once the transfer ones are set
aside. The history is read only for a line **no** rule matches, and follows how the transaction of
the newest import of that description stands now, so a link or an edit made later counts; a hidden
account is not offered. No rule is offered on a line a rule already fills (a new one would never
win). A rule created in the review fills only lines whose tags and payee are untouched and that the
user did not mark "Não é transferência". Changing a line's payee re-runs its tags, not its transfer
proposal. A rule cannot name its own account condition as the other account.

**Out of scope:** an alias action; turning saved entries into transfers.

**Dependencies:** M10-S1.

### M10-S3: Match a possible duplicate to the entry it repeats

**As** the user, **I want** to say that a statement line is the entry I already recorded, **so
that** later imports stop asking about it.

**Today:** the line can only be skipped or created, and comes back as a possible duplicate, or as
new once the entry's date or amount changes.

**Acceptance criteria**
- [x] A possible duplicate offers **skip** (default), **create** and **match**.
- [x] Matching changes nothing on the transaction (date, description, tags, payee, reconcile state);
      it records the line as `matched` to it (migration for the new outcome), in the batch's write
      transaction. A reconciled entry can be matched.
- [x] Importing the line again into the account shows **duplicate**, even if the entry was edited,
      and the entry is no longer offered as a possible duplicate of another line there.
- [x] A matched line counts only while its transaction exists: deleting the entry, or undoing the
      batch that created it, lets the line come back.
- [x] Undoing the matching batch removes the link only and never deletes the entry.
- [x] The review summary and the import history count matched lines.
- [x] Tests cover re-import, edit, delete, both undo orders, a transfer entry matched from the
      second account, and the integrity check.

**As built (01/12/2026):** the review shows the entry a possible duplicate looks like (date and
description) with a toggle "Já é este lançamento"; the checkbox still means create. A matched line
has the badge "Já lançada" and counts in the summary, the notice after the import and the history. The
register filtered to a batch also lists the entries it matched. Migration `00026` rebuilt
`import_lines` (tested on a populated version 25 ledger, with its children and the AUTOINCREMENT
mark kept).

**Out of scope:** marking `cleared`; copying the bank's date or description to the entry.

**Dependencies:** none.

### M10-S4: Import any CSV by mapping its columns

**As** the user, **I want** to say which column is which in a bank's CSV, **so that** I can import
statements from banks without OFX or a dedicated importer.

**Acceptance criteria**
- [x] A `.csv` no dedicated importer recognizes opens a mapping step with a preview: delimiter,
      encoding (UTF-8 or Windows-1252), rows to skip at start and end, date column and format,
      number format, description (one or two columns), amount (one signed column, optionally
      inverted, or separate in and out columns), and optionally time, identifier and balance.
- [x] The mapping handles the two layouts of the Nubank CSV (real samples in `local/`, 01/12/2026):
      the account's `Data,Valor,Identificador,Descrição` (`DD/MM/AAAA`, signed amount with a decimal
      point, a UUID identifier equal to the OFX `FITID`) and the card's `date,title,amount`
      (`AAAA-MM-DD`, decimal comma with `.` for thousands, purchases **positive**, credits written
      `- 9,99` with a space, no identifier). The preview shows the sign inverted for the card.
- [x] Amounts are parsed to minor units of the account's currency without floats; a line that cannot
      be read blocks the import, naming the line.
- [x] The mapping is saved in the ledger as a named profile and suggested for a file with the same
      header, with its last target account; profiles can be renamed and deleted.
- [x] The result goes through the same plan, review, commit and undo as every source.
- [x] A line with the same amount, dated within 3 days of one imported into the account **from
      another source or profile**, is a possible duplicate (so the same period in two formats does
      not double).
- [x] The Nubank CSV of a period imported after (or before) its OFX gives the lines as duplicates:
      the account's by the identifier, the card's by the fingerprint. A line whose text differs
      between the two files is shown as a possible duplicate, not created twice.
- [x] Synthetic fixtures cover the delimiters, encodings, amount layouts and refusals, and
      reproduce the two Nubank layouts with invented data (the real files never enter the repository).

**As built (01/12/2026):** package `internal/importers/csvmap` (source `csv`, `Detect` 10). The
mapping step comes between choosing the file and choosing the account and starts from what the file
suggests (delimiter, encoding, header, rows above the table, columns, date and number formats; never the
kind or the inversion, which stay the user's choice) or from the saved profile with the same header. A
saved profile keeps the mapping and the last account; it can be renamed and deleted in the step. A
line that cannot be read blocks the mapping with the file line, in the preview. A line of another
source or profile is a possible duplicate (a line of its own source and profile never is). The Nubank
CSVs of a period dedupe against their OFX in both orders (tests with synthetic fixtures built from the
OFX ones; also checked locally, counts only, with the real CSV and OFX of 01/12/2026: the account's 28 lines
are all duplicates in both orders; the card's CSV after its OFX gives 71 duplicates and 1 possible duplicate
(a text that differs), and the OFX after the CSV is covered by the identifier fallback). Migration `00027`. Fixtures in
`testdata/importers/csv/`.

**Out of scope:** XLSX, QIF, multi-line transactions, a column naming the other account or tags.

**Dependencies:** M10-S3 (so a cross-source possible duplicate can be matched). The importer
interface gains parse settings: record it in `technical-decisions.md`.

### M10-S5: Read more OFX files *(on hold until a real OFX with `NAME` and `MEMO`, or with several statements, is available)*

**As** the user, **I want** OFX files from other banks to import with useful descriptions, **so
that** the Nubank export is not the only shape that works well.

**Acceptance criteria**
- [ ] With both `NAME` and `MEMO` filled and different (folded, neither containing the other), the
      description is `NAME - MEMO`; otherwise the fuller one. With neither, `CHECKNUM` or `REFNUM`.
- [ ] A file imported before this change imports again as all duplicates, with and without `FITID`.
- [ ] Payee cleaning, aliases and rules give the same result as today for files without `NAME`
      (Nubank), and still find the payee when the two are joined.
- [ ] A file with several statements asks which one to import (account number, kind, currency,
      period, number of lines) instead of `ofx_multiple_statements`; each is imported on its own.
- [ ] Synthetic fixtures for each case.

**Out of scope:** investment statements (`INVSTMTRS`).

**Dependencies:** none.

---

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
- [ ] **M9:** E2E for importing a statement in another currency (S7), forecasts in such an account and
  reports; the mock import and reports do not convert yet.
- [ ] **Início card grid:** the new layout in the real window (checked in the mock build only).
- [ ] **M10-S1:** TED wording in the cleaning table, with synthetic fixtures, once a real statement
  line with a TED sent or received is available (none in the local OFX and CSV samples).
- [ ] **M10-S1:** the transfer sides of the import review with files of two real banks. Checked in the
  real window (Windows) on 29/11/2026 with synthetic files only.
- [ ] **M10-S2:** E2E for a rule filling a line whose other account is in another currency (the
  mock import does not convert, see *M9*; the prefilled amount is covered by a unit test).
- [ ] **M10-S4:** the mapping step and a saved profile in the real window (Windows) with a real bank CSV
  other than the two Nubank layouts, and a Windows-1252 file from a real bank (checked on mocks and
  synthetic fixtures; the real Nubank files were only compared in a throwaway test, never imported).
- [ ] **M10-S3:** the match toggle and the "Já lançada" badge in the real window at 960 px (checked
  in the mock build only).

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

Upcoming priorities recorded on 30/11/2026 (the 26/11/2026 priorities all shipped or became
M6–M9; the rest below stays unordered):

1. **Release pipeline (`develop` → `main` with version tags):** move day-to-day development to
   `develop` and add a pipeline driven by version tags to build the executables and publish them as
   releases on merges/MRs into `main`.
2. **Evaluate an installer:** assess packaging the app with an installer.
3. **Application update path:** prepare the path for updating the app to new versions (whether
   distributed as an executable or via an installer).

- A second wave of component tests (follow-up of T12, archived): `BudgetProgress` states and the month
  control move to Vitest browser mode if they become components that take plain props.
- Envelope / zero-based budgets with rollover.
- Investments with securities, quantities and prices.
- Opening the source (license choice, contribution guide for importers).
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
