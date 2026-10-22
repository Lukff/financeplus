# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 is detailed with acceptance criteria. M2 to M5 are outlines, to be detailed when their
> milestone starts.
> Last updated: 21/10/2026

---

## M1: Ledger core

**Goal:** keep the books manually for a month.

### M1-S1: App skeleton

**As** the user, **I want** the app to open with its basic navigation, **so that** the
following stories have a base to build on.

**Acceptance criteria**
- [ ] Wails v3 project (version pinned in `go.mod`) + Svelte 5 (runes) + TypeScript, building
      on Windows and Linux with `wails3 build`; window opening confirmed visually on both.
      *Windows: built, window opens and loads (checked); `task build` re-run at the end of M1
      (all stories S1 to S13) produces `bin/financeplus.exe` with Wails pinned at
      `v3.0.0-alpha2.117`. Linux: not built or run yet (needs a Linux machine or Docker, neither
      available on the dev machine); this is the only open M1 criterion.*
- [x] Thin-layer principle in place: `internal/` packages import nothing from Wails; services in
      `services/` are registered in `main.go`.
- [x] Design system "FinancePlus Pomar" wired in: vendored snapshot in
      `frontend/src/lib/design/` (tokens, `bundle.css`, Manrope self-hosted), `tokens.css`
      generated from `tokens.json` (`task design:tokens`), `fp` class on the root, `data-theme`
      following the OS and updating live when it changes.
- [x] Sidebar per the design system (`SidebarItem`, Lucide icons): Início, Contas, Tags,
      Importar, Orçamentos, Relatórios, Configurações, with placeholder screens; full sidebar or
      collapsed rail, changed **only by the user** (button at the foot of the sidebar, or Ctrl+B);
      no screen opens or closes it, and the choice is remembered.
- [x] Keyboard shortcut infrastructure (global handler, `fp-kbd` hints, `?` lists shortcuts);
      Ctrl+1…7 navigate between screens.
- [x] Base Svelte components ported from the design system: Button, IconButton, TextField,
      Dialog, Toast, EmptyState (others are ported by the stories that first need them).
- [x] i18n scaffolding: PT-BR as the only locale, all UI strings externalized (Paraglide JS);
      `pt-BR` `Intl` formatters for dates and BRL amounts available as helpers.
- [x] `log/slog` writing to a file in the local app data folder.
- [x] `Taskfile.yml` with `dev`, `build`, `test`, `vet`, `check` (frontend type check).
- [x] No legacy Svelte syntax (`export let`, `$:`, store `$` syntax for local state).

**Dependencies:** none.

---

### M1-S2: Local database and domain foundations

**As** the user, **I want** my data stored in a local database that is created on first run,
**so that** everything I enter is persisted safely.

**Acceptance criteria**
- [x] `internal/db.Open(path)` opens any ledger file (`modernc.org/sqlite`, WAL mode,
      `foreign_keys(1)`); nothing in the schema or core knows about other ledgers.
- [x] Goose migrations embedded via `embed.FS`, applied on open; schema v1 with `accounts`,
      `transactions`, `splits`, `tag_groups`, `tags`, `split_tags`, `payees`, `meta`.
- [x] `CHECK` constraints from `technical-decisions.md` (valid dates/times, non-empty names,
      enums, posted splits have amounts); account FKs with `ON DELETE RESTRICT`.
- [x] `meta` stores `ledger_id` (UUID) and display name.
- [x] Seed: the five root accounts (Assets, Liabilities, Income, Expenses, Equity) and the
      exclusive *Category* tag group (no tags).
- [x] `internal/bookkeeping` writes transactions only through a function that validates balance
      (sum of splits = 0), placeholder rules and amounts in minor units, inside one DB
      transaction, and increments `meta.change_counter`.
- [x] Integrity check routine (unbalanced transactions, splits on placeholders, orphan rows)
      covered by tests.
- [x] Typed domain errors with stable codes; services map them to `{code, params}`; the
      frontend shows the translated PT-BR message (one example error wired end to end).
- [x] Database newer than the app (schema version) is refused with a clear message.

**Dependencies:** M1-S1.

---

### M1-S3: Ledgers: create, open and switch

**As** the user, **I want** to keep separate ledgers (mine and a family member's) and choose
which one to open, **so that** their finances never mix.

**Acceptance criteria**
- [x] Ledger picker on startup: list of ledgers (name, last opened), last one preselected;
      **create** (name) seeds a new database at `<appdata>/financeplus/ledgers/<ledger_id>.db`.
- [x] Machine-local registry `ledgers.json`; rebuilt by scanning `ledgers/` if missing.
- [x] Rename and delete (confirmation typing the name; a final backup is kept).
- [x] **One ledger open at a time**; "switch ledger" in the sidebar closes the current one and
      returns to the picker; the open ledger's name is always visible.
- [x] Services get the database from a single session holder (no global `*sql.DB`); a test
      proves that switching ledgers shows no data from the previous one.

**Dependencies:** M1-S2.

---

### M1-S4: Accounts with guided creation

**As** the user, **I want** to create my real accounts (bank, cards, wallet, investments,
loans) and have the app suggest where each one goes, **so that** my account tree reflects
reality without me having to know accounting.

**Acceptance criteria**
- [x] Works inside the open ledger only.
- [x] Accounts screen shows the tree with current balances (natural sign per type).
- [x] "New account" asks **what it is** (checking, savings, cash/wallet, credit card,
      investment, loan, receivable, income source) and **suggests** location, type and subtype
      (table in `project.md`); the user can accept or change the parent.
- [x] Optional **opening balance** and date, recorded against `Equity:Opening Balances`
      (created on demand).
- [x] Rename, move (change parent), hide, mark as placeholder (refused if it has splits),
      close (refused with non-zero balance).
- [x] Delete only for accounts without splits; otherwise a clear message (no cascade).
- [x] Root accounts cannot be renamed, moved or deleted.
- [x] `Income`/`Expenses` subaccounts allowed; the UI hints that categories are tags.

**Dependencies:** M1-S3.

---

### M1-S5: Entering expenses, income and transfers

**As** the user, **I want** to record an expense, income or transfer with a simple
"from → to" form, **so that** daily entry is fast and every entry is still double-entry.

**Acceptance criteria**
- [x] Forms for **Expense** (from: real account; to: `Expenses` by default, hidden unless
      subaccounts exist), **Income** (from: `Income` or subaccount; to: real account) and
      **Transfer** (between real accounts).
- [x] Fields: amount, date (default today), optional time, description, notes.
- [x] Each form creates a balanced two-split transaction through `internal/bookkeeping`.
- [x] Amount input in BRL format (`1.234,56`), stored as integer centavos; no floats in Go or SQL.
- [x] Implemented as the design system's **QuickEntry** dialog (with MoneyInput, Select,
      DateInput): opens with N from anywhere (G/R/T to preselect Gastei/Recebi/Transferi),
      focus on amount, Tab order "quanto, o quê, de onde, para onde, quando", Enter saves,
      Ctrl+Enter saves and starts a new one, Esc closes (confirms if dirty). Card purchases come
      in M4.
- [x] Quick entry available from Home and from an account's register (account prefilled).
      *Home, sidebar and shortcuts; the register's "Novo lançamento" button prefills its account.*
- [x] **E2E harness:** Playwright runs the frontend on the Vite dev server with a mocked
      bindings module; this flow (create account → enter expense → see balance change) is the
      first E2E test.

**Dependencies:** M1-S4.

---

### M1-S6: Account register

**As** the user, **I want** to see the transactions of an account with a running balance,
**so that** I can check and fix what I entered.

**Acceptance criteria**
- [x] Register per account: date, time, description, counterpart account, category tag,
      amount (natural sign), running balance. *The category tag column arrives with M1-S7.*
- [x] Order by `date`, `time` (nulls last), `id`; newest first with correct running balance.
- [x] Filters: date range, text (description/notes), amount range.
- [x] Edit (opens the same simple form when the transaction has two splits) and delete with
      confirmation.
- [x] Paginated or virtualized list handling at least 10k transactions smoothly.

**Dependencies:** M1-S5.

---

### M1-S7: Tags and categories

**As** the user, **I want** to create my categories and other tags and apply them to entries,
**so that** I know what my money was spent on.

**Acceptance criteria**
- [x] Top-level Category tags get the next free **color slot** (1 to 8, user can change);
      children inherit it; rendered with the design system's TagChip and TagPicker.
- [x] Tags screen: manage groups (name, exclusive flag) and tags as a tree inside each group
      (create, rename, move, hide, delete when unused or after confirming removal from splits).
- [x] Simple forms get one **Tags** field (tag picker with tree and search, create-on-the-fly)
      that holds the category and the other tags together, with no separate group heading (the
      category is the one tag of the Category group; picking another category replaces it). The
      same field is used in the quick entry, the split editor and batch edit.
- [x] Tags are stored on the `Income`/`Expenses` split; exclusivity enforced in domain and
      schema (partial unique index); changing a group to exclusive is refused while conflicts
      exist.
- [x] Register shows the category tag; filter by tag (including descendants) combined with
      the account.
- [x] Untagged `Income`/`Expenses` splits show as **Uncategorized** (visual flag).

**Dependencies:** M1-S6.

---

### M1-S8: Transaction details and splits

**As** the user, **I want** to open any transaction and see (and edit) its splits, **so that**
I can split a purchase into several categories or fix complex entries.

**Acceptance criteria**
- [x] Details panel shows all splits: account, amount with debit/credit indication, memo, tags,
      reconcile state.
- [x] Advanced edit: add/remove splits, change amounts/accounts/tags; live "remaining to
      balance" indicator; saving an unbalanced transaction is impossible.
- [x] Example flow covered by tests: R$ 300 from a bank account split into R$ 250
      `food > groceries` and R$ 50 `home > cleaning`.
- [x] Transactions with more than two splits open in the details panel instead of the simple
      form.

**Dependencies:** M1-S7.

---

### M1-S9: Multi-selection and batch edit

**As** the user, **I want** to select several transactions to see their total and edit them
together, **so that** fixing many entries (especially after imports) is quick.

**Acceptance criteria**
- [x] Multi-select in the register (click, shift-click range, select all filtered).
- [x] **Selection total** shown while selecting.
- [x] Batch edit: category tag, add/remove other tags, counterpart account, date, description,
      payee. Applied in one DB transaction; ledger invariants still validated.
- [x] Batch delete with confirmation showing the count and total.

**Dependencies:** M1-S7.

---

### M1-S10: Payees

**As** the user, **I want** entries to have a payee (merchant/counterparty), **so that** I
can filter and later auto-categorize by who I paid.

**Acceptance criteria**
- [x] Payee field in forms with autocomplete and create-on-the-fly.
- [x] Payees screen: rename, merge two payees (re-pointing transactions), delete unused.
- [x] Register filter by payee.

**Dependencies:** M1-S6.

---

### M1-S11: Reconciliation

**As** the user, **I want** to reconcile an account against a statement balance, **so that**
I know my records match the bank.

**Acceptance criteria**
- [x] Split reconcile states: not reconciled / cleared / reconciled; toggle cleared from the
      register.
- [x] Reconcile flow: statement date and ending balance → mark splits → difference shown live →
      finish only when the difference is zero → splits become reconciled with the date.
- [x] Editing or deleting a reconciled split asks for confirmation.

**Dependencies:** M1-S6.

---

### M1-S12: Home summary

**As** the user, **I want** a home screen with my balances and net worth, **so that** I see my
situation at a glance.

**Acceptance criteria**
- [x] Balance per real account (grouped by Assets/Liabilities) and **net worth** (assets minus
      liabilities), computed in SQL from splits.
- [x] Month-to-date income and expenses totals; count of Uncategorized entries with a link to
      them.
- [x] Quick entry buttons (Expense, Income, Transfer).

**Dependencies:** M1-S7.

---

### M1-S13: Optional ledger open password

**As** the user, **I want** to protect a ledger with a password, **so that** another person
using the same machine cannot open it through the app.

**Acceptance criteria**
- [x] Set, change and remove the password from the ledger's settings (current password required
      to change/remove).
- [x] Stored as Argon2id hash + salt in the ledger's `meta`; asked in the picker before the
      ledger is opened; wrong password gives a generic error with a short delay.
- [x] The UI states clearly that this is an app lock and the file on disk is **not encrypted**.
- [x] No recovery: forgetting it means using a backup or the file outside the app (stated in
      the UI).

**Dependencies:** M1-S3.

---

### M1-S14: Theme setting

**As** the user, **I want** to choose the app theme in Configurações (light, dark or system),
**so that** the app looks the way I prefer regardless of my OS setting.

**Acceptance criteria**
- [x] Configurações has a "Tema" setting with three options: Claro, Escuro, Sistema (default).
- [x] An explicit choice overrides the OS; "Sistema" follows the OS color scheme live.
- [x] The choice applies immediately and is remembered between runs (machine-local, not stored
      in any ledger); missing or corrupted storage falls back to "Sistema".

**Dependencies:** M1-S1.

---

### M1-S15: Responsiveness pass

**As** the user, **I want** every screen and dialog to stay usable when I resize the window, change
the OS scale or zoom the text, **so that** nothing is cut off, unreachable or unreadable.

**Acceptance criteria**
- [x] Audited every screen and dialog (picker incl. password dialogs, Início, Contas and its
      dialogs, register with filters, selection bar and its dialogs, quick entry, transaction
      details and split editor, Tags, Favorecidos, Configurações, placeholders, shortcuts, toasts)
      at 360 to 1600 px wide, short heights (400 and 500 px), light and dark, sidebar full and rail.
- [x] No horizontal page scroll at 640 px and up on any screen; the sidebar form stays user-controlled
      (it only narrows, never auto-collapses).
- [x] Dialog buttons stay reachable on short windows (sticky action bar inside the scrolling dialog).
- [x] The register adapts its columns to the room it has (drops Hora, Outra conta, then Saldo) and keeps
      the information in tooltips; big amounts stay readable.
- [x] `e2e/responsive.spec.ts` guards against page overflow and off-screen key controls.
- [ ] Checked in a live Wails window at the minimum size (960x600) and at 125% and 150% OS scale.

**Dependencies:** M1-S1.

---

## M2: Import + categorization (outline)

- **M2-S1:** Importer interface, registry and normalized `StatementLine`; import batches table.
- **M2-S2:** Generic OFX importer (ofxgo + pre-normalization, encodings) with review screen and
  dedup (FITID / fingerprint).
- **M2-S3:** Import batch history and undo.
- **M2-S4:** Nubank checking account importer.
- **M2-S5:** Nubank credit card importer.
- **M2-S6:** Payee aliases from raw descriptions.
- **M2-S7:** Categorization rules engine + rules screen.
- **M2-S8:** History-based suggestions in import review.
- **M2-S9:** Offer a rule from a correction in import review.
- **M2-S10:** Mercado Pago importer (format pinned from sample files).
- **M2-S11:** Santander importer (format pinned from sample files).
- **M2-S12:** "To review" list (Uncategorized and low-confidence suggestions).

## M3: Sync (outline)

- **M3-S1:** Per-ledger sync settings (enable/disable, folder), machine ID/name, sync status in the UI.
- **M3-S2:** Push: integrity check, `VACUUM INTO`, age encryption, manifest written last.
- **M3-S3:** Pull: manifest/hash verification, schema check, replace with prior backup.
- **M3-S4:** Session lock (acquire on pull, release on push, warning and takeover).
- **M3-S5:** Divergence screen (both versions summarized, choose, discarded side backed up).
- **M3-S6:** Per-ledger passphrase handling (ask, optionally remember in keyring per ledger, loss warning).
- **M3-S7:** Local automatic backups and restore from Settings.
- **M3-S8:** Pull on ledger open / push on close or exit prompts.
- **M3-S9:** Add an existing ledger from a sync folder (same `ledger_id`; refuse a folder that belongs to another ledger).

## M4: Cards + recurrences (outline)

- **M4-S1:** Card settings (closing/due day) and statements by cycle.
- **M4-S2:** Statement payment as a linked transfer.
- **M4-S3:** Installment purchases with forecast installments in future statements.
- **M4-S4:** Recurrence rules engine in Go (port `finances-core` test catalog first).
- **M4-S5:** Brazilian holiday calendar + user holidays; business-day adjustment.
- **M4-S6:** Scheduled transactions UI and forecast generation (estimated/unknown amounts).
- **M4-S7:** Matching imported lines to forecasts and installments.
- **M4-S8:** Recurrence detection from history with suggestions.

## M5: Budgets + dashboards (outline)

- **M5-S1:** LayerChart setup (Svelte 5 compatible) and shared chart components.
- **M5-S2:** Monthly budgets by tag (optional account filter), copy/repeat.
- **M5-S3:** Budget vs. realized view (current month and history).
- **M5-S4:** Spending by category with tag-tree drill-down.
- **M5-S5:** Spending by tag (any group), with overlap notice.
- **M5-S6:** Net worth over time.
- **M5-S7:** Projected cash flow (scheduled, statements, installments).
- **M5-S8:** Home dashboard with selected charts and budget status.
- **M5-S9:** Combined tag + account filters shared across reports.

---

## Ideas (not committed)

- One-time import of history from GnuCash.
- Envelope / zero-based budgets with rollover.
- Multi-currency UI.
- Investments with securities, quantities and prices.
- Opening the source (license choice, contribution guide for importers).

---

## Progress log

| Date | Change | Notes |
|------|--------|-------|
| 20/10/2026 | Backlog created: M1 detailed (11 stories), M2 to M5 outlined. | |
| 20/10/2026 | Multiple ledgers: added M1-S3 (ledgers) and M1-S13 (open password), renumbered M1 stories, adjusted M1-S2 and M3 outline. | |
| 21/10/2026 | Design system adopted: M1-S1 now wires tokens, theme, sidebar, shortcuts and base components; M1-S5 uses the QuickEntry dialog; M1-S7 assigns tag color slots. | |
| 21/10/2026 | `AGENTS.md` created; removed from Ideas. | |
| 21/10/2026 | M1-S1 done except the Linux build check: Wails v3 + Svelte 5 shell, Pomar tokens/theme, sidebar with rail and Ctrl+B, shortcut registry (`?`, Ctrl+1…7), base components, Paraglide, slog to a file, Taskfile. | Components are exercised in a dev-only page at `#/dev/componentes`. |
| 21/10/2026 | M1-S2 done: schema v1 with constraints and triggers, `db.Open`/`Create`/`Inspect`, `bookkeeping.PostTransaction`, `CheckIntegrity`, typed errors (`internal/errs`) mapped to `{code, params}`. | The example error (`InspectLedgerFile` → schema_too_new / not_a_ledger) is shown through the dev page `#/dev/componentes`. Verified by unit tests and by reading the Wails runtime source; not yet exercised in a live Wails window. |
| 21/10/2026 | M1-S3 done: ledger registry (`ledgers.json`, rebuilt by scanning), create/rename/delete with a final `VACUUM INTO` backup, session holder (one open ledger), picker, switch ledger, open ledger name in the sidebar. | Isolation proven by `TestSwitchingLedgersShowsNoDataFromThePreviousOne`. The picker was exercised in a browser against mock bindings (`VITE_MOCK_BINDINGS=1`), not yet in a live Wails window. |
| 21/10/2026 | M1-S4 done: account tree with natural-sign balances, guided creation (kind → suggested type/subtype/place, groups created on demand), opening balance against `Equity` (created on demand), rename/move/hide/placeholder/close/delete with the core's rules, roots fixed, advanced mode. | Core and services covered by Go tests; the screen was exercised in a browser against mock bindings (per-ledger in-memory port of the rules), not in a live Wails window. `Select` is a native `<select>` and `MoneyInput` has no direction toggle yet (see technical-decisions). |
| 21/10/2026 | M1-S5 done: `bookkeeping.PostEntry` (Gastei/Recebi/Transferi as debit To, credit From), `EntryService`, QuickEntry dialog (N, G, R, T, Enter, Ctrl+Enter, Esc with discard prompt), sidebar button and Home buttons, first Playwright test suite. | "Quick entry from an account's register (account prefilled)" is ready (`quickEntry.show({ fromId, toId })`) and gets its button when the register exists in M1-S6. The suite runs against mock bindings in the installed Edge on Windows (`PW_CHANNEL` for others). |
| 21/10/2026 | M1-S6 done: account register screen (`#/contas/<id>`, linked from the account name on Contas) with date, time, description, counterpart, amount in natural sign and running balance, newest first; filters for text, date range and amount range; windowed rendering over `RegisterService.List` pages of 100; edit through the QuickEntry dialog in edit mode; delete with confirmation; empty states. Also closes the S5 leftover: "Novo lançamento" in the register prefills its account. | Single-split-pair lines only (`splitCount == 2` and Gastei/Recebi/Transferi accounts) open the form; others show a disabled edit button until the details panel (M1-S8). Verified against mock bindings with Vitest and Playwright (including 10,000 entries), not in a live Wails window. |
| 21/10/2026 | M1-S7 backend: tag groups/tags CRUD, color slots, exclusivity, entry tags, register category column and tag/uncategorized filters, `TagService`. | No S7 criterion ticked yet: they close with the frontend. The S7 criterion "Register shows the category tag" tracks the register column (S6's note defers it to S7). |
| 21/10/2026 | M1-S7 done (frontend): Tags screen (groups with an exclusive switch, tag tree per group, create/rename/move/hide/color/delete, usage counts, delete in use offers "remover de N lançamentos", refused exclusivity shows `tag_group_conflicts`), `TagChip` and `TagPicker` (tree, accent-insensitive search, create on the fly, exclusive groups replace instead of stacking), Category and "Outras tags" fields in the QuickEntry dialog (edit always sends both fields; Transferi has none), register category column with `Sem categoria` flag, tag filter with descendants and "Só sem categoria", register links with `?tag=<id>` / `?sem-categoria=1` for the Home summary (M1-S12). | The design system vendors CSS only, so `TagChip`/`TagPicker` are own components over `fp-chip*`/`fp-popover`/`fp-option`. Mock bindings mirror `TagService`, entry tags, the descendant filter, exclusivity and the uncategorized rules. Verified with Vitest and Playwright against mocks, not in a live Wails window. The picker creates top-level tags only (subtags come from the Tags screen). |
| 21/10/2026 | M1-S8 done (frontend, on top of the backend of c522cfe): details panel (dialog) opened from a register row (click, Enter or the new "ver detalhes" button) listing every part with account, debit/credit badge, amount, memo, category and other tags, reconcile state and the estimated flag; advanced editor in the same panel (header, add/remove parts, account, debit/credit toggle, amount, memo, category and other tags only on Income/Expenses accounts), live "falta R$ X de débito/crédito para fechar" indicator, "Usar o que falta" per part, save disabled while unbalanced, with fewer than two parts or with an empty account or amount, confirmation before discarding and before changing reconciled parts (retry with `confirmReconciled`); "Dividir este gasto" shortcut prefilled from a simple expense; lines with more than two parts (or not editable with the simple form) open the panel from the edit button, simple lines keep the QuickEntry edit. Mock `TransactionService` with full-replace semantics and the core's error codes; errors translated. | Debit/credit wording appears only in the parts section. The panel has no way to create a transaction from scratch (`TransactionService.Create` is mocked but unused until a later story) and forecast entries are read-only. Reconciled state is only exercised through a mock-only test hook (there is no reconcile screen yet). `TagPicker` now keeps its list open on scrolls that do not move the opener. Verified with Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S10 done (done before M1-S9, whose batch edit needs payees): payee CRUD in `internal/bookkeeping` (names trimmed, inner spaces collapsed and unique ignoring case and accents; rename; delete only when unused, `payee_in_use`; merge A into B re-pointing every transaction in one DB transaction), usage counts, accent-insensitive search/autocomplete, `PayeeService`, optional `payeeId`/`payeeName` (create on the fly, reuse by name) on `EntryInput` and `TransactionInput`, payee on register lines and in the details, register `payeeId` filter. Frontend: `PayeeField` combobox (QuickEntry "Mais detalhes", details editor, register filter), Payees screen (`#/favorecidos`, sidebar item, rename, merge with a confirmation that shows the counts, delete unused / explanation when in use), payee next to the description in the register. | Matching is done in Go (`internal/textfold`), no migration: SQLite folds only ASCII. The register text filter now ignores accents too (candidates filtered in Go, page loaded by id). The Payee field sits under "Mais detalhes" so the Tab order stays quanto, o que, de onde, para onde, quando. A new name is created when the entry is saved, not while typing. Verified with Go tests, Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S9 done: `bookkeeping.BatchUpdate`/`BatchDelete` (all or nothing in one DB transaction, `change_counter` bumped once, ids de-duplicated, up to 50,000 per call) with optional category set/clear on the Income/Expenses splits, tags added/removed, counterpart account (simple two-split transactions only, same kind of account), date, description and payee (reused or created by name); `SummarizeSelection` and `SelectRegister` (all ids and the natural total of a register filter, for "select all filtered" over the windowed list); `BatchService` and `RegisterService.SelectAll`. Frontend: checkbox column, click/ctrl-cmd-click/shift-click range, Space, Shift+arrows, Ctrl+A, Esc and Delete in the register; selection bar (count, live total, select all N, edit, delete, clear) using the design system `fp-batchbar`; batch edit dialog with a preview of the changes and refusals that name the offending rows (with "Tirar da seleção"); batch delete confirmation with count and total. | Refusal policy (documented in `batch.go`): the whole batch is refused and nothing is written, with the error carrying `transaction_ids` (up to 50) and `count`; nothing is silently skipped. Counterpart changes keep the kind of the other account (expense to expense, income to income, real to real) so tags stay valid; tags go on every Income/Expenses split and transfers refuse category and new tags; adding a tag to an exclusive group that already has another tag on the split is refused. Reconciled splits: moving one, or deleting a transaction that has one, needs `confirmReconciled`; edits of text, date, payee and tags never do. The selection total is summed locally when every selected row is loaded, otherwise `BatchService.Summary` answers (sign: the register Amount column, natural for the account); selection is cleared when filters or the account change and after applying. The register grid got minimum column widths. Verified with Go tests (including rollback and 10,000 rows), Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S11 done: `bookkeeping.ReconcileStart` / `ReconcileFinish` / `SetCleared`, `ReconcileService` (`Start`, `Finish`, `SetCleared`). Start lists the account's posted, not reconciled splits dated up to the statement date (cleared ones come pre-marked), the reconciled balance so far and the difference with the cleared ones marked; Finish revalidates the marked splits, requires difference zero (`reconcile_difference`, params `difference`, `statement_balance`, `reconciled_balance`, `marked_total`) and sets them to `reconciled` with `reconcile_date` = statement date in one DB transaction (`change_counter` once); unmarked cleared splits stay cleared. `RegisterService` rows carry `reconcileState`/`reconcileDate` and the query a `reconcile` filter (none / cleared / reconciled); `RegisterService.Update` (new `confirmReconciled` on `EntryInput`) and `Delete(id, confirmReconciled)` now refuse reconciled splits with `reconciled_split` unless confirmed (a confirmed change sends the changed split back to not reconciled). Frontend: state column (click or the C key toggles Compensado; a Conciliado line asks before going back), "Conciliar" dialog on asset and liability registers (statement date and balance with a negative checkbox, checklist, live marked total and difference, Concluir only at zero, success toast), state filter, confirmation prompts when editing (QuickEntry) or deleting (single) a reconciled line; mocks mirror the rules and the mock-only `__mockReconcile` hook is gone (specs reconcile through the real dialog). | Sessions are stateless: nothing is stored between Start and Finish, the client keeps the marked split ids and the backend revalidates everything on Finish (a stale or tampered list fails with `reconcile_invalid_split` and writes nothing). Amounts and the statement balance use the account's natural sign (a card's debt is positive), so the same arithmetic serves assets and liabilities. A register line's state aggregates the account's splits in the transaction (all reconciled, all none, otherwise cleared). The cleared toggle on a reconciled line is the only way to un-reconcile, and needs confirmation. Cleared is a mark on the register only; the reconcile dialog does not write marks until Concluir. Verified with Go tests (difference arithmetic for assets and cards, atomic finish, refusal, integrity), Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S12 done: `bookkeeping.Home(ctx, q, today)` + `db.ListHomeBalances` / `RawTotalByType` / `RawTotalByTypeBetween` / `TopUncategorizedAccount` and `HomeService.Summary()`: balance per real account (asset/liability, non-placeholder; hidden or closed ones only when they hold a balance) in natural signs with group subtotals, net worth = assets minus liabilities (totals come from SQL over all accounts of the type, independent of what is listed), month-to-date income/expenses/result from the first of the month through `today` (machine-local date, a parameter for tests), posted only, and the overall uncategorized count (S7 query) with the real account holding the most of them. Frontend: Home with net worth card, "Neste mês" card (Recebi / Gastei / Sobrou-Faltou with `fp-delta`), "O que eu tenho" / "O que eu devo" lists linking to each register, "Sem categoria" card, the quick entry buttons, and an empty state pointing to Contas; reloads on `quickEntry.saved`. | The uncategorized link opens the register of the account with the most uncategorized entries (`/contas/<id>?sem-categoria=1`) instead of a new cross-account screen: simplest way to satisfy "link to them"; the card says how many are in that account, so entries in other accounts are reached from their own registers (a cross-account list can be added later on top of `TagService.Uncategorized`). Month to date ignores posted entries dated after today. Verified with Go tests (fixed `today`, forecast excluded, liabilities and net worth, month and leap-year boundaries, visibility rules, empty ledger, integrity), Vitest and Playwright against mocks, not in a live Wails window. |
| 21/10/2026 | M1-S13 done: optional ledger open password as an **app lock** (the file is not encrypted; no recovery). Backend: Argon2id hash in `meta.open_password_hash` (PHC string with parameters), `Session.Open(ctx, id, password)` refuses a locked ledger with the single code `ledger_password_invalid` after a 500 ms pause, `SetPassword` / `ChangePassword` / `RemovePassword` (current password required to change or remove, minimum 6 characters, writes bump `change_counter`), `Manager.List` / `LedgerSummary.locked` read through a short-lived read-only open and never stored in the registry. Frontend: key button per ledger in the picker (set dialog, or change / remove for a locked one), lock icon on locked ledgers, unlock dialog (show/hide, Enter, generic error, focus returns to the emptied field), clear lock and no-recovery statements, translated error codes, mocks mirroring the rules. | Verified with Go tests (hash format and parameters, malformed hashes, set/change/remove, wrong and missing passwords, injected delay, ledgers never mixing, registry rebuild keeping the lock state, no plaintext in the database file, snapshot or logs), Vitest and Playwright (bundled Chromium, one worker) against mocks, not in a live Wails window. No attempt counter: the fixed pause is the only back-off. The password dialogs live in the picker; the open ledger has no password menu in the sidebar (switch to the picker first). The only M1 criterion still open is the Linux build check of M1-S1. |
| 21/10/2026 | M1-S14 done (added to M1 on request): theme setting in Configurações (Claro / Escuro / Sistema). Pure helpers `parsePreference` / `resolveTheme` in `lib/theme.ts`, state and `initTheme` in `lib/theme.svelte.ts` (preference kept in `localStorage` like the sidebar form, machine-local, falls back to Sistema; "Sistema" keeps following the OS live), `screens/Settings.svelte` with the design system segmented control. Vitest and `e2e/settings.spec.ts` (bundled Chromium, one worker). Not checked in a live Wails window. |
| 21/10/2026 | M1-S15 done (added to M1 on request): general responsiveness audit with a throwaway script on bundled Chromium (about 50 screens and dialog states at 10 sizes between 360x800 and 1600x800 plus 1024x500, 640x400 and 800x500, light and dark at 640 and 1024, sidebar full and rail). Found and fixed: dialog buttons pushed off-screen on short windows (quick entry save, split editor, new account, batch edit, reconcile) with a sticky action bar in `Dialog.svelte`; sidebar buttons squashed to 20 px on short windows (nav now scrolls) and a full sidebar that never narrowed (now 208 to 236 px, shortcut hints hidden below 900 px); register clipped Saldo and the row actions at the 960 px minimum window (columns now follow the screen width with container queries: drop Hora, Outra conta, then Saldo, whose value moves to the amount tooltip), filter bar rebuilt as a grid, list keeps a 540 px minimum height and the page scrolls instead of squeezing it, full text in tooltips for cut descriptions, payees and counterparts; Início figures spilling out of the card with R$ 1.234.567,89 (flex wrap); Tags tree rows clipped by long tag names, group header wrapping and 380 px grids forcing sideways scroll; Contas toolbar overflowing at 640 px; ledger picker rows overlapping at 360 px; fixed-column dialog forms stacking below 640 px. `e2e/responsive.spec.ts` added. Left on purpose: below about 480 px the content area is under 300 px (the real minimum window is 960x600, so 360 and 480 are stand-ins), where long names in Contas still wrap per word and Tags still scrolls 14 px; a field focused by Tab can sit under the sticky dialog buttons (a `scroll-padding` fix closed the payee popup in e2e, so it was reverted); the register filter bar still takes up to three rows at 960 px. Not checked in a live Wails window. | Playwright runs only on bundled Chromium, one worker. |
| 21/10/2026 | M1-S7 follow-up (requested): fixed "Outras tags" not offering to create a tag in a ledger without custom tag groups (the picker had no group to create in; it now creates a group named "Outras tags" on first use), then merged the separate Category and "Outras tags" fields into **one Tags field** in the quick entry (create and edit), the split editor and batch edit ("Adicionar tags"; "Tirar tags" and "Tirar a categoria" stay separate because the backend treats clearing the category as its own change). `TagPicker` gained `groupHeads`, `fallbackGroupName` and closes after a pick from an exclusive group; `splitTagIds` splits the combined selection back into `categoryTagId` + `otherTagIds`, so no backend or schema change. | One shared behaviour across the app, as asked. Register tag filter keeps its own selector (it filters, it does not edit). Verified with Vitest (154) and Playwright (53, `e2e/tags-edit.spec.ts` new) against mocks, not in a live Wails window. |
