# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M3 are detailed with acceptance criteria. M4 and M5 are outlines, to be detailed when
> their milestone starts.
> Last updated: 24/10/2026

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
      exclusive *Category* tag group (no tags). *(No groups since M2-S11.)*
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
- [x] `Income`/`Expenses` subaccounts allowed; the UI hints that spending kinds are tags (worded "categories are tags" before M2-S11).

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
      amount (natural sign), running balance. *The category tag column arrives with M1-S7* (it is the "Tags" column since M2-S11).
- [x] Order by `date`, `time` (nulls last), `id`; newest first with correct running balance.
- [x] Filters: date range, text (description/notes), amount range.
- [x] Edit (opens the same simple form when the transaction has two splits) and delete with
      confirmation.
- [x] Paginated or virtualized list handling at least 10k transactions smoothly.

**Dependencies:** M1-S5.

---

### M1-S7: Tags and categories

> *Superseded in part by **M2-S11** (23/10/2026, tags only, one per tree): there are no categories, tag groups or exclusive groups any more; a split takes any number of tags, at most one per tree; "Uncategorized" is now "no tags" ("Sem tags"). The criteria below are kept as history of what was built then.*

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

> *Superseded in part by **M2-S11** (23/10/2026, tags only, one per tree): the batch edit no longer has a category field: tags are only added and removed (swapping a tag for another of its tree is a remove plus an add). The criteria below are kept as history of what was built then.*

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
      them *(since M2-S11: entries without tags, "Sem tags")*.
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
- [x] Checked in a live Wails window at the minimum size (960x600) and at 125% and 150% OS scale
      (confirmed by the user on 22/10/2026).

**Dependencies:** M1-S1.

---

## M2: Import + categorization

**Goal:** a month of real statements imported with little manual work.

**Scope decision (22/10/2026):** M2 imports **OFX only**, through one generic importer. The
reference format is the Nubank export (checking account and credit card), pinned from two
anonymized samples now in `testdata/importers/ofx/`. Source-specific importers (Nubank CSV,
Mercado Pago, Santander) are out of M2; they come back as separate stories if real files from a
bank turn out to need them. **Update (23/10/2026):** analysis of real Mercado Pago files showed
that Mercado Pago does **not** offer OFX (account statement: CSV, XLSX or PDF; credit card
invoice: PDF only), so the generic importer cannot read it. Two source-specific importers were
therefore added to M2: **M2-S12** (account statement, CSV) and **M2-S13** (credit card invoice,
PDF). Nubank CSV and Santander remain out of M2. The earlier outline stories for Nubank, Mercado Pago and Santander
importers were dropped, the import flow was split into pipeline (S3) and screen (S4), and the
history suggestions and rule-from-correction stories were merged (S8). Installment markers
("Parcela 3/10") are not parsed in M2: the raw description is kept, and parsing moves to M4-S3.

Dependency order: S1 → S2 → S3 → S4 → S5 and S6; S6 → S7 → S8 → S9. The first usable cut is
S1 to S5 (import, deduplicate, undo); S6 to S9 add categorization on top. S10 (transfers between
the user's own accounts in the review) is a requested addition on top of S4, S5 and S9. S11 (tags
only, one per tree) is a requested model change over M1-S7 and S7 to S9. S12 (Mercado Pago
account statement, CSV) depends on S1 to S10; S13 (Mercado Pago credit card invoice, PDF) depends
on S1 to S10 and, for its payment-pair test, on S12.

### M2-S1: Import foundations

**As** the user, **I want** the app to have a common model for statement lines and import
batches, **so that** every import is recorded, traceable and reversible.

**Acceptance criteria**
- [x] `internal/importers` defines the `Importer` interface (`ID`, `DisplayName`, `AccountKinds`,
      `Detect`, `Parse`), the registry (sources register themselves; listing is ordered and
      deterministic) and the normalized types `StatementLine` and `StatementInfo`, with no Wails
      imports.
- [x] `StatementLine`: posted date (and optional time), signed amount in `int64` centavos from the
      account's perspective, raw description exactly as in the file, optional external ID
      (`FITID`), optional balance. `StatementInfo`: source ID, account kind (bank / credit
      card), currency, period start and end, statement balance and its date, external account
      identifier (as in the file).
- [x] Schema migration (new goose migration, existing ones untouched) adds `import_batches` and
      `import_lines` per `technical-decisions.md`: the batch records the source, file name, file
      SHA-256, target account, statement period, counts per outcome and creation time; each line
      keeps the normalized fields, the fingerprint and its outcome (`created`, `duplicate`,
      `skipped`), and links to the created transaction. `transactions.import_batch_id` already
      exists and is wired to the batch with `ON DELETE RESTRICT`.
- [x] Fingerprint function in `internal/importers`: `sha256(account, date, amount, normalized
      description, occurrence index)`, where the occurrence index counts identical
      (date, amount, description) lines within the same file, in file order. Normalization
      (trim, collapse whitespace, case-fold) is covered by table-driven tests.
- [x] Repository functions in `internal/db` to create a batch, add its lines and read them
      back, taking an `execer`/`querier`; nothing is written outside a DB transaction.
- [x] Integrity check also flags transactions whose `import_batch_id` points to a missing batch
      and lines pointing to a missing transaction; covered by tests.
- [x] Tests: registry (duplicate IDs refused, deterministic order), fingerprint (identical lines on
      the same day get different indexes, stable across runs), migration up on an existing M1
      ledger without losing data.

**Dependencies:** M1 done.

---

### M2-S2: OFX parser (generic importer)

**As** the user, **I want** to read an OFX file from my bank, **so that** its lines can be
reviewed and imported.

**Acceptance criteria**
- [x] `internal/importers/ofx` registers the `ofx` importer. `Detect` recognizes OFX 1.x (SGML,
      with `OFXHEADER`) and 2.x (XML) from the first bytes, regardless of extension, and returns a
      confidence.
- [x] Pre-normalization before parsing: byte-order mark removed; encoding taken from the header
      (`ENCODING` / `CHARSET`), with `UTF-8`, `USASCII` + `1252`, Windows-1252 and ISO-8859-1
      supported (and UTF-8 assumed when the header says nothing, falling back to Windows-1252 if
      the bytes are not valid UTF-8); line endings (LF, CRLF) and trailing spaces tolerated;
      tags without closing tags (SGML) closed. There is no `ofxgo`: the tolerant
      tag scanner is the only parser (stdlib, see technical-decisions) and extracts the statement transactions instead; a file that yields no
      transactions is refused with a typed error.
- [x] Bank statements (`STMTRS`) and credit card statements (`CCSTMTRS`) are both parsed. The
      account kind comes from the message set; `StatementInfo` carries `BANKID` / `BRANCHID` /
      `ACCTID` / `ACCTTYPE` when present (the card export has no `BANKID`, and its `ACCTID` is a
      UUID), `CURDEF`, `DTSTART` / `DTEND` and `LEDGERBAL`.
- [x] Dates in `YYYYMMDDHHMMSS[-3:BRT]` and `YYYYMMDD` forms are read as calendar dates in the
      statement's own offset (no timezone shift moves a transaction to another day); amounts are
      parsed from decimal strings to centavos without floats, in the sign convention of the
      account (card purchases are negative).
- [x] `StatementLine` per `STMTTRN`: `TRNAMT`, `DTPOSTED`, `FITID`, and `MEMO` (or `NAME` when
      there is no memo) kept **verbatim** as the raw description. Memo structure (payee,
      document, bank) is not interpreted in this story. Lines keep file order; the importer
      does **not** assume ascending or descending date order.
- [x] `FITID` is **not assumed unique** within a file: the sample card file repeats the `FITID` of
      the main purchase on its IOF lines and on a refund. The parser keeps every line and
      exposes the external ID as-is; deduplication (M2-S3) must not rely on it alone.
- [x] Vendor extensions that are not part of the standard are ignored without error (for example
      the Nubank `BALLIST` block).
- [x] Malformed input yields typed errors with stable codes (not an OFX file, unsupported
      encoding, no statement found, invalid date, invalid amount) carrying the line or tag in
      `params`; the Go core returns no user-facing text.
- [x] Table-driven tests against `testdata/importers/ofx/nubank-account.ofx` (22 lines, UTF-8,
      with accents and `•` in the memos) and `nubank-card.ofx` (43 lines, ASCII/CP1252,
      descending order, negative balance, repeated FITIDs), plus small synthetic fixtures for:
      OFX 2.x (XML), Windows-1252 bytes, CRLF, BOM, missing closing tags, a missing
      `DTSTART`, and an invalid amount. Asserted: line counts, totals, first and last line,
      period, balance, and that no fixture contains real data.

**Dependencies:** M2-S1.

---

### M2-S3: Import pipeline and deduplication

**As** the user, **I want** an import to create only the transactions I do not have yet,
**so that** overlapping statements never double-count anything.

**Acceptance criteria**
- [x] `internal/importers` exposes `Plan(querier, targetAccount, info, lines)`, which classifies
      each line without writing anything: `new`, `duplicate` (already imported into this
      account) or `possible_duplicate` (see below), with the matching transaction when there is
      one. `Commit(tx, plan, decisions)` writes the batch. *As built:* `Plan(ctx, querier,
      PlanInput{AccountID, Statement, FileName, FileSHA256, ConfirmKind})` adds a fourth status,
      `transfer_pair`; `Commit(ctx, conn, plan, decisions)` takes the connection (the write
      transaction is opened by `bookkeeping.WriteImport`) and re-plans inside it, refusing with
      `import_plan_stale` if any line's classification changed.
- [x] **Exact duplicate** (against `import_lines` of the same account whose outcome was
      `created`): with a `FITID`, the key is (`FITID`, date, amount); without one, the S1
      fingerprint. `FITID` alone is **never** the key: in the Nubank card sample the IOF lines and
      a refund repeat the `FITID` of another purchase. Lines identical in every field (the three
      5,40 tolls) are told apart by the occurrence index, so re-importing the same file marks all
      of them `duplicate`, and importing a file that has one more identical line than before
      marks only that one `new`.
- [x] **Overlapping periods**: importing a statement that overlaps a previous one yields only the
      lines outside the overlap as `new`; a golden test imports the two sample files, then a
      second file built from them with a shifted period.
- [x] **Possible duplicate of a manual entry**: a line with no exact match but with a posted
      transaction in the same account, not created by an import, with the same amount and a
      date within 3 days is flagged `possible_duplicate`; it is **skipped by default** and the
      user may force it in.
- [x] **Possible transfer pair**: a line whose `FITID` and absolute amount equal a line already
      imported into **another** account, with the opposite sign (the card payment is in both the
      account and the card file), is flagged. Confirming with "link as transfer" turns the
      earlier transaction into a transfer between the two accounts instead of creating a second
      transaction; without it, the line is imported as usual. No transfer is created silently.
- [x] `Commit` creates, for each included `new` line, a posted transaction through
      `internal/bookkeeping` with two splits: the target account (signed amount) and the
      counterpart root account (`Income` for positive, `Expenses` for negative amounts), no tags,
      description equal to the raw description, `import_batch_id` set. Everything (batch, lines,
      transactions, `meta.change_counter`) is one DB transaction: any failure leaves the ledger
      untouched. The integrity check runs at the end of the tests for every path.
- [x] Lines are recorded in `import_lines` with their outcome (`created`, `duplicate`,
      `skipped`); duplicates and skipped lines stay recorded so the history shows what was in the
      file.
- [x] The statement balance (`LEDGERBAL`) is compared with the account balance on its date and
      the difference is returned as information; it never blocks the import.
- [x] The external account identifier from the file is remembered per source and target account
      (small table via a new migration), so the next file for the same account suggests it.
- [x] A `services/` adapter exposes `Plan` and `Commit` to the frontend (file passed as bytes
      plus name; errors as `{code, params}`); mock bindings in the frontend implement the same
      rules against an in-memory ledger. *As built:* `ImportService.Read` / `Plan` / `Commit` in
      Go; the frontend mock bindings (`frontend/src/mocks/imports.ts`) and the PT-BR messages for
      the new error codes were done in M2-S4, the first frontend consumer.
- [x] Tests: the cases above table-driven; a target account of the wrong kind (card file into a
      bank account) is refused with a typed error unless the caller confirms; a closed or
      placeholder target account is refused.

**Dependencies:** M2-S1, M2-S2.

---

### M2-S4: Import flow and review screen

**As** the user, **I want** to pick a statement file and review what will be created before
confirming, **so that** I stay in control of what enters my books.

**Acceptance criteria**
- [x] The Importar screen (today a placeholder) has the tabs **Importar**, **Histórico** (S5) and
      **Regras** (S7), the last two placeholders until their stories. Shortcuts and rail
      behavior unchanged.
- [x] Flow: choose the file (native dialog opened by the Wails shell, or drag and drop) → source
      auto-detected and shown (overridable once there are more sources) → target account picker
      (suggested from the remembered external ID; only open, non-placeholder accounts of the
      right kind, with a warning on kind mismatch) → review → confirm. *As built:* the picker
      lists the accounts of the right kind first and the other open real accounts apart under
      "Outro tipo de conta"; choosing one of those shows the warning and needs "Importar mesmo
      assim" (`confirmKind`). The source is shown, not yet selectable (there is only OFX).
- [x] Review table: date, description, amount (design system rules for signs and colors), status
      badge (`Nova`, `Duplicada`, `Possível duplicada`, `Pagamento já importado`) using existing
      badge variants only, and an include checkbox. Duplicates start unchecked and locked;
      possible duplicates start unchecked and can be forced in; "link as transfer" is offered on
      transfer pairs.
- [x] Summary above the table: counts per status, total in and out of the lines that will be
      created, statement period, and the balance check from S3 (difference shown as information).
- [x] Selecting rows supports the same total and keyboard behavior as the register; select all /
      none new lines; filter by status; lines sorted by date (newest first, like the register) regardless of the file's order. *As
      built:* clicking a row selects it (the include checkbox is a separate control); the
      selection bar totals the selected lines and can include or leave them out; "Marcar todas
      as novas" / "Desmarcar todas as novas" act on the `new` lines.
- [x] Confirm creates the batch through S3 and goes to the target account's register filtered to
      that batch, with a toast ("N lançamentos importados") that links to the history. *As
      built:* `RegisterQuery` / `db.RegisterFilter` gained `ImportBatchID`; the register link is
      `#/contas/<id>?importacao=<batch>` and shows a "Ver todos" note to drop the filter; the toast
      links to `#/importar?aba=historico`.
- [x] A file that cannot be read (S2 errors) shows the translated message with the code's
      params (for example the offending tag), and never a blank screen.
- [x] All text in PT-BR through i18n; no accounting terms; Svelte 5 runes only.
- [x] *(moved from S3)* The frontend mock bindings implement `ImportService` (`Read`, `Plan`,
      `Commit`) with the S3 rules against the in-memory ledger, and `errors.ts` translates the
      `import_*` codes.
- [x] Playwright E2E on mock bindings: import the account sample, import it again (all
      duplicates), import the card sample, link the card payment as a transfer, cancel mid-way,
      invalid file. Layout checked at 960x600 and with the responsive spec's sizes.

**Dependencies:** M2-S3.

---

### M2-S5: Import history and undo

**As** the user, **I want** to see past imports and undo a whole one, **so that** a wrong file
never forces me to clean up line by line.

**Acceptance criteria**
- [x] The **Histórico** tab lists batches (newest first): date, source, file name, target
      account, statement period, counts (created, duplicate, skipped); opening a batch shows its
      lines with outcomes and links to the created transactions. *As built:* a batch opens at
      `#/importar?aba=historico&lote=<id>` (the import toast links there); lines are newest first
      with the badges Criada / Virou transferência / Duplicada / Deixada de fora; a created line
      links to the account's register filtered to the batch (a linked one to the plain register,
      since its transaction belongs to the other batch); there is no single-transaction route yet.
- [x] Undo of a whole batch: first a `VACUUM INTO` snapshot in the local backups folder (the
      mechanism and rolling window from `technical-decisions.md`), then deletion of the batch's
      transactions and lines through `internal/bookkeeping` in one DB transaction, then the
      integrity check; any failure restores the previous state. *As built:* refusals are checked
      before the snapshot (`<dataDir>/backups/<ledger_id>/<UTC stamp>-before-undo.db`, newest 30
      kept); the lines are kept as the record (not deleted) and lose their transaction link; the
      integrity check runs inside the write transaction and any issue that was not there before
      rolls it back (`import_undo_integrity`).
- [x] Undo is **refused** when any of the batch's transactions was reconciled, and **warns**
      (with counts) when some were edited, categorized or selected into a transfer after the
      import, letting the user confirm. A transaction that was linked as a transfer in S3 is
      returned to its previous form (the earlier transaction's original counterpart is restored).
      *As built:* also refused while a later, active import linked one of this batch's
      transactions as a transfer (`import_undo_linked_later`: undo that one first); "edited" means
      date, time, description, payee, notes, amount or parts differ from the line, "categorized"
      any tag, "selected into a transfer" the other side on a real account; a linked transfer
      changed since the link is left as it is (counted, needs confirmation). The pre-link account
      and tags are recorded at link time (migration `00005`); links without that record go back to
      the Income/Expenses root without tags.
- [x] A batch can be undone only once; its record stays in the history as `desfeito`, with the
      line outcomes, so deduplication later treats those lines as new again.
- [x] Re-importing the same file after an undo imports it again (tested).
- [x] Payees, tags and rules created during the import are **not** removed by the undo (stated
      in the confirmation dialog).
- [x] Tests: undo restores balances and the change counter semantics; refusal cases; undo after
      a transfer link; E2E on mock bindings for the history and the undo dialog.

**Dependencies:** M2-S4.

---

### M2-S6: Payees from the raw description

**As** the user, **I want** imported lines to get a clean payee instead of a raw bank string,
**so that** my register is readable and later rules and suggestions have something stable to
match.

**Acceptance criteria**
- [x] `payee_aliases` table (new migration): normalized pattern, match type (`equals`,
      `starts_with`, `contains`), payee, created-from-batch reference optional. Same normalization
      as the fingerprint plus removal of the installment suffix ("- Parcela 2/6") for matching
      only; the stored description stays raw. *As built:* migration `00006` (unique on pattern and
      match type; `import_lines.assigned_payee_id` is added by the same migration);
      `bookkeeping.MatchKey` is the normalization.
- [x] Description cleaning for **display and alias suggestion**, data-driven (a list of prefix and
      structure patterns, tested on the fixtures): strips "Compra no débito - ", reads the Pix
      memo ("Transferência enviada/recebida pelo Pix - NOME - documento - banco ...") into
      counterparty name, masked document and bank, and keeps the rest as is. The raw memo is
      never altered or lost, and the masked document is the only identifier kept (full documents
      from other formats are not stored). *As built:* `importers.CleanDescription`, a table of
      regular expressions (`cleaningRules`); it also reads the boleto prefix, `IOF de "X"`,
      `IOF de volta de X` and `Estorno de "X"` (all give X), removes the installment suffix, turns
      all-caps names into title case and gives no name to own-money lines (Resgate RDB, Pagamento
      de fatura, Crédito em conta, Pagamento recebido). The masked document and the bank are
      shown on the line and not stored.
- [x] During review, each line shows the payee proposed by (1) an alias, otherwise (2) the cleaned
      counterparty/merchant name as a suggestion to create; the user can change it, pick an
      existing payee, or leave it empty. *As built:* the proposal is `alias`, `existing` (a payee
      already has the cleaned name) or `new`; aliases are compared with the raw description and
      the cleaned name, so one alias covers a purchase, its installments, its IOF and its refund.
      The payee is shown with a badge (Lembrado, Já cadastrado, Novo, Escolhido) and changed with
      the register's payee field; only lines that are created get a payee, and linked or left-out
      lines show none.
- [x] "Lembrar para próximas importações" (on by default for new payees) creates the alias on
      confirm; without it only this line gets the payee.
- [x] Aliases are listed and editable in the Favorecidos screen (M1-S10): add, change match type,
      delete; deleting an alias never changes past transactions. *As built:* a
      "Reconhecimento nas importações" section under the payees (text, match type, payee; create,
      edit in a dialog, delete with confirmation). Deleting a payee deletes its aliases; merging
      payees moves them to the surviving one.
- [x] Two aliases matching the same line resolve deterministically (most specific first, then
      older); covered by tests. *As built:* `equals` > `starts_with` > `contains`, then the longer
      pattern, then the lower id (`importers.ResolveAlias`, tested with shuffled input).
- [x] Tests on both Nubank fixtures: Pix in and out, debit purchases, card merchants with
      installment suffix, IOF lines ("IOF de \"X\"" stays attached to X's payee), refunds.
      E2E on mock bindings: create, reuse and delete an alias from the review.

**Dependencies:** M2-S4.

---

### M2-S7: Categorization rules engine and rules screen

> *Superseded in part by **M2-S11** (23/10/2026, tags only, one per tree): a rule's action is a list of tags (no category field); continue rules may add any tags; on a tree conflict the earlier tag wins; "apply to the uncategorized" is "apply to the untagged". The criteria below are kept as history of what was built then.*

**As** the user, **I want** to define rules that categorize imported lines automatically,
**so that** repeat spending needs no manual work.

**Acceptance criteria**
- [x] `categorization_rules` table (new migration) per `technical-decisions.md`: conditions over
      description (`contains`, `starts_with`, `equals`), payee, absolute amount range, direction
      (in/out) and target account; actions: category tag, other tags, payee; name, priority,
      enabled. *As built:* migration `00007` (`categorization_rules`, `categorization_rule_tags`,
      `import_line_tags`); the tag, payee and account references carry no foreign key, so a
      deletion leaves the rule broken instead of blocked or dropped.
- [x] `internal/categorize` evaluates rules in priority order against a line plus its payee:
      first matching rule that sets the category wins; rules with only non-exclusive tags
      actions can set `continue` to let later rules add more. Pure Go with no Wails imports;
      deterministic; the exclusive-group rule of the *Category* group is respected (a rule can
      never produce two category tags). *As built:* the first matching rule stops the evaluation
      unless it is a continue rule (only tags of non-exclusive groups, no category, no payee:
      validated on save); in any exclusive group the earlier tag stays and a later one is
      dropped; the payee comes from the first rule that sets one. Text conditions match the raw
      description or its cleaned name; the payee condition sees the alias/name proposal.
- [x] Rules are applied in the review (S4): each line shows the tags the rules propose, marked as
      coming from a rule (with the rule's name), editable before confirming. Applied tags are
      written at split level on the counterpart split, through `internal/bookkeeping`. *As
      built:* "Regra: <nomes>" next to the chips until the tags are changed ("Escolhidas"); the
      single Tags field of the app (`TagPicker`) edits them; a rule's payee shows the badge
      "Regra". `Commit` writes only the tags it is sent (`WithTags`) and records them in
      `import_line_tags`, so the undo does not count them as a later categorization (the S5/S6
      compatibility note).
- [x] **Regras** tab: list with priority reordering (keyboard and buttons), enable/disable, create
      and edit in a dialog (conditions, actions, name), duplicate, delete (past transactions
      keep their tags), and a live preview that lists how many existing transactions and which
      last 10 lines would match. *As built:* up/down buttons and Alt+↑/↓ on the focused rule
      (↑/↓ move the focus, Enter edits; the new position is announced); a switch per rule;
      duplicate goes right after the original as "<nome> (cópia)"; the preview counts posted
      transactions with one Income/Expenses part, whatever their category.
- [x] "Aplicar às sem categoria": runs the enabled rules over existing uncategorized splits and
      shows the result before applying (batch edit semantics, one DB transaction). *As built:*
      transactions with exactly one Income/Expenses part; only tags are added (an exclusive
      group's existing tag is kept) and the payee is set only when there is none; the apply
      re-evaluates inside the write and skips what was categorized meanwhile.
- [x] Rules whose tag, payee or account was deleted are shown as broken and skipped, not
      silently dropped. *As built:* badge "Quebrada" and the reason (a categoria, uma tag, o
      favorecido, a conta); the rule can be edited back into shape.
- [x] Tests: priority, first-match, `continue`, exclusive group conflicts, equals/contains
      case and accent folding (pt-BR: "Cafe" matches "Café"), amount ranges and direction, broken
      rules; E2E on mock bindings for create, reorder and apply.

**Dependencies:** M2-S6.

---

### M2-S8: History suggestions and rule from correction

> *Superseded in part by **M2-S11** (23/10/2026, tags only, one per tree): the suggestion is the single most likely tag (the rules' first tag, else the payee's or the description's history over every tag of Income/Expenses splits); the rule from correction carries the chosen tags. The criteria below are kept as history of what was built then.*

**As** the user, **I want** the app to suggest a category from what I did before and to offer a
rule when I correct it, **so that** it gets better with use without sending anything anywhere.

**Acceptance criteria**
- [x] `internal/categorize` suggests the category tag for a line from tagged history, in this
      order: (1) rules (S7), (2) the payee's most frequent category, (3) token similarity of the
      normalized description against tagged history, frequency-weighted. Local and
      deterministic; no network, no external AI service. *As built:* `categorize.Suggester`; the
      first source with evidence decides (a low payee suggestion is not overruled by the
      description); the description source compares the **cleaned name** when there is one (the
      Pix wording made every transfer look alike), weighted Jaccard with IDF weights; ties go to
      the category used most recently. The history is every Category-tagged Income/Expenses split
      of a posted transaction (`db.ListCategoryHistory`). Changing a line's payee in the review
      runs the rules and the history again for it (`ImportService.SuggestLine`), which closes the
      S7 open point; a rule's payee action is then not applied over the user's choice.
- [x] Each suggestion carries a confidence (`high`, `low`) from explicit, tested thresholds
      (number of supporting transactions and share of agreement). `high` is pre-filled in the
      review; `low` is shown as a suggestion the user accepts with one click, and is left
      uncategorized if ignored. *As built:* high = at least 3 supporting transactions and 80% of
      the evidence (for the description, 3 near-equal ones, similarity >= 0.8); evidence needs
      similarity >= 0.5. Pre-filled tags carry the badge "Sugerida" (tooltip "3 de 3 lançamentos
      deste favorecido..."); a low one shows "Sugestão" + the tag + "Usar" while the line has no
      category; accepting replaces nothing but a category.
- [x] Persisted suggestions: `import_lines` gains the suggested category and confidence (new
      migration), so S9 can list the ones the user did not resolve. *As built:* migration
      `00008` (`suggested_tag_id` with `ON DELETE SET NULL`, `suggestion_source`,
      `suggestion_confidence`), recorded on created lines for the payee the line really got.
- [x] **Rule from correction**: when the user changes a line's category (or accepts a low
      suggestion) in the review, a non-blocking prompt offers to create a rule, prefilled from
      the line (description condition from the cleaned name, the chosen tag, the payee) and
      editable before saving; dismissing it does not ask again for the same description in the
      same review. *As built:* the offer sits under the line ("Sempre colocar X em “nome”?",
      Criar regra / Agora não); the rule dialog opens with name and "contém" text from the
      cleaned name, the category, and the payee as the payee action when it already exists.
      Removing the category or going back to the proposal offers nothing. *Follow-up (23/10/2026):*
      once the rule is saved, the other lines of the open review are evaluated again with the
      whole rule set (`ImportService.SuggestLines`, one call for the lines that may change) and the
      ones it matches get its tags and payee, marked "Regra: <name>"; see the progress log.
- [x] Performance: suggestions for a 500-line file over a history of 50 000 transactions in under
      one second on the dev machine (benchmark kept in the tests, not a pass/fail gate in CI).
      *As built:* `BenchmarkPlanSuggestions` (whole `Plan` over a SQLite ledger with 50 000
      synthetic categorized transactions): about 0.27 s; `BenchmarkSuggest500Over50k` (pure
      part): about 0.1 s.
- [x] Tests: ordering of the sources, ties, accent and case folding, history with only one
      example (low), conflicting history (low), exclusive group respected; E2E on mock bindings
      for accepting a suggestion and creating a rule from a correction.

**Dependencies:** M2-S7.

---

### M2-S9: "To review" list

> *Superseded in part by **M2-S11** (23/10/2026, tags only, one per tree): the list (and its count, the Início card and the register filter) is posted transactions with an Income/Expenses split that has no tags at all; a transaction with only, say, a "work" tag no longer appears; accepting or picking writes tags through `SetTags`. The criteria below are kept as history of what was built then.*

**As** the user, **I want** a list of what still needs my attention after an import, **so that**
nothing stays uncategorized by accident.

**Acceptance criteria**
- [x] A **A revisar** list shows posted transactions with a split on `Income`/`Expenses` and no
      tag from the *Category* group (the uncategorized query from `technical-decisions.md`),
      newest first, with the unresolved low-confidence suggestion from S8 next to each one when
      there is one. *As built:* a fourth tab of Importar (`#/importar?aba=revisar`, with the count
      on the tab). One row per **transaction** (a transaction with two uncategorized parts counts
      once; its amount is the sum of those parts, money out negative), `db.ListToReview` /
      `bookkeeping.ReviewList` / `ReviewService`. Suggestions: (1) the one recorded on the import
      line that created the transaction, offered only when `low` (a recorded `high` one was
      pre-filled, so a transaction still uncategorized had it cleared on purpose and it is not
      offered again; having a recorded suggestion settles it, the history is not consulted);
      (2) otherwise (manual entries, imports before there was history, a deleted suggested tag)
      the same rules and history are run **live** over the transaction as it is now
      (`Categorizer.Categorize`, once per page), any confidence. The row says why ("Sugerida
      quando o lançamento foi importado", the S8 payee/history texts, "Uma regra coloca esta
      categoria").
- [x] Per row: accept the suggestion, pick a category, or open the transaction details; multi
      selection with the batch-edit behavior of M1-S9 (set the category for all selected).
      *As built:* "Usar" accepts, "Escolher categoria" opens the single category picker (it can
      create the category), "Detalhes" opens the details dialog (a saved edit reloads the list);
      selection like the register (click, Shift, Space, arrows, Ctrl+A, Esc, checkboxes, total in
      the bar); the bar offers "Usar as sugestões (N)" (each selected row with its own suggestion,
      one write) and "Escolher categoria" for all. Writes go through `bookkeeping.SetCategories`:
      one DB transaction, one `change_counter` bump, the tag goes on the uncategorized
      Income/Expenses parts only, a transaction categorized meanwhile is skipped, and unknown or
      non-Category tags and non-posted transactions are refused before anything is written.
      "Selecionar os N" selects the whole filtered list beyond the loaded 100 rows.
- [x] Filters by account, import batch and period; the count is shown in the list header.
      *As built:* account (real accounts), import (active batches) and De/Até dates, "Limpar
      filtros"; the header reads "N lançamentos para revisar" and, with filters, "N de M (com os
      filtros)". Links can open it filtered (`conta`, `importacao`, `de`, `ate`; `reviewPath`).
- [x] Início (M1-S12) shows the number of items to review with a link to the list, hidden when
      zero; the register offers the same filter ("Sem categoria") if it does not exist yet.
      *As built:* the "Sem categoria" card of Início gets the primary link "Revisar agora" (hidden
      when the count is zero, where the card keeps saying "Tudo categorizado"); the older link to
      the register of the account with the most entries stays beside it. The register's "Só sem
      categoria" filter already existed (M1-S7). The Início count is now of transactions
      (`UncategorizedCount` = `ReviewCount`), so it always equals the list.
- [x] Accepting or choosing a category offers the rule-from-correction prompt of S8. *As built:*
      the prompt is now the shared `RuleOffer.svelte` (also used by the import review), shown
      above the list because the corrected row leaves it; it appears after one row is accepted or
      picked, and after a batch only when every row reads the same (same cleaned name), so the
      rule means what the user did; "Agora não" and "Criar regra" stop it for that description
      until the screen is left.
- [x] Forecast entries never appear (they do not count in realized figures). *As built:* the
      query requires `status = 'posted'`; tested, and `SetCategories` refuses forecasts.
- [x] Tests: the query against ledgers with splits of mixed states, forecast exclusion, count
      matching the list; E2E on mock bindings for accepting, batch categorizing and the Início
      link. *As built:* `bookkeeping/review_test.go` (mixed states: categorized, uncategorized,
      transfer, only a non-category tag, two-part transaction, forecast; count = list = Início =
      register filter; each filter and paging; recorded low / recorded high / live suggestions;
      `SetCategories` all-or-none, skip, counter), `services/review_test.go`, `lib/review.test.ts`,
      `e2e/review.spec.ts` (Início link hidden then shown, accept with the rule offer, pick on one
      row, filters, Ctrl+A, batch suggestions, batch category).

**Dependencies:** M2-S8.

---

### M2-S10: Transfers between my own accounts in the import review *(requested addition, 22/10/2026)*

**As** the user, **I want** to say, on a line of the import review, that the money came from or went
to another of my own accounts (a Pix from one of my banks to another, which the statement shows as
"Transferência recebida pelo Pix - <my own name> - <other bank>"), **so that** it becomes a transfer
between my accounts instead of an income or expense with a payee named after me.

Requested while reviewing the import screen, after S1 to S9 were built.

**Acceptance criteria**
- [x] Each line that will be created offers "Transferência de outra conta" (money in) or
      "Transferência para outra conta" (money out). It opens a picker labelled like the transfer
      form, **Veio de** for money in and **Foi para** for money out, listing the same accounts the
      transfer form lists (open, visible, non-placeholder assets and liabilities, grouped "O que eu
      tenho" / "O que eu devo"), never the target account itself. *As built:* the choice shows
      "Veio de: <conta>" with a "Transferência" badge, "Trocar" and "Não é transferência", and a
      hint that the line has no payee and no tags (no category since M2-S11); the summary counts the transfers.
- [x] Choosing an account hides and does not send the line's payee, tags, "Lembrar para próximas
      importações", the history suggestion and the rule-from-correction offer; "Não é
      transferência" (or "Cancelar" before picking) brings back what the line had. Rules and
      suggestions never put a payee or category over the chosen account (nothing is recomputed
      for the line, and nothing of it is sent).
- [x] Commit creates a balanced two-split transfer between the target account and the chosen one
      (the line's signed amount on the target, the opposite on the other account), in the same
      single write transaction as the rest of the batch, one `change_counter` bump, outcome
      `created`, no payee, no tags, no recorded suggestion; the chosen account is recorded on the
      import line (migration `00009`, `import_lines.assigned_counterpart_account_id`).
- [x] Refusals are typed and name the line and the account: the target account itself
      (`import_counterpart_same_account`), missing (`import_counterpart_not_found`), not an asset
      or liability (`import_counterpart_not_real`), a group (`import_counterpart_placeholder`),
      closed (`import_counterpart_closed`), or combined with a payee or tags on the same line
      (`import_counterpart_with_category`, renamed `import_counterpart_with_payee_or_tags` in M2-S11; refused rather than ignored); nothing is written. Lines
      that are not created ignore the choice, like payees and tags. *Currency:* accounts carry no
      currency yet (the ledger is BRL only), so there is no currency mismatch to refuse.
- [x] Importing the other bank's statement afterwards does not create the movement again: its line
      is a **possible duplicate** of the transfer (S3: the transfer did not come from an import
      into that account; same amount, date within 3 days), skipped by default. Verified with both
      sides imported (Go and E2E); the S3 logic needed no change. The `link` action does not
      apply (the transfer has no Income/Expenses side to move).
- [x] Undo (S5) deletes such a transfer cleanly, and the "changed since the import" check compares
      with what the import assigned: the chosen account is not a later transfer; moving that side
      to yet another account counts as transferred, turning it into an income or expense counts
      as edited.
- [x] Transfers never count as income or expense and never appear in **A revisar** (S9); the
      integrity check passes.
- [x] Tests: `internal/importers/counterpart_test.go` (both directions, header and tags, recorded
      line, change counter, re-import, skipped line, income/expense totals, to-review list, the
      other bank's file, undo untouched / moved / made an income, every refusal with its line and
      account), `services/import_counterpart_test.go` (the Nubank sample plus the synthetic
      `testdata/importers/ofx/other-bank-account.ofx`, register of the other account, undo
      preview), `lib/importing.test.ts`, `lib/errors.test.ts`, and `e2e/import-counterpart.spec.ts`
      on mock bindings (choose the account on the Pix line, undo and redo the choice, confirm, both
      registers show the transfer, the other bank's file leaves its side out; "Foi para" on money
      out and cancelling before picking).

*Follow-up idea (not built):* a rule or alias action that proposes the other account
automatically for recurring transfers between the user's own accounts (for example "description
contains MARIA TESTE DA SILVA and the bank is BANCO EXEMPLO → transfer with Banco Exemplo"), so the
review starts with the choice made, as payees and categories already do. Also open: when the
other bank's file was imported **first** (its side already an income or expense there), choosing
the account on the second file still creates a new transfer; the user then has two movements on
the other account and must delete the first by hand. Linking it instead (like `link` for card
payments) needs a way to find it without a shared FITID.

**Dependencies:** M2-S4, M2-S5, M2-S9.

---

### M2-S11: Tags only, one per tree *(requested change, 23/10/2026)*

**As** the user, **I want** one simple idea, tags (in trees), instead of categories, tags and
exclusive tag groups, **so that** classifying spending is not confusing.

The user decided (binding): categories and exclusive tag groups are removed; everything is a tag;
a tag may have a parent; a split carries any number of tags, except that two tags of the same
tree (same root ancestor: the whole tree, not only the direct line) never go together; tags of
different trees combine freely. "Uncategorized" becomes "has no tags". No data-preserving
migration (no real ledger in use), only the minimum so existing data does not break the rule.

**Acceptance criteria**
- [x] Migration `00010` drops `tag_groups`, `tags.group_id`, `split_tags.group_id` /
      `exclusive_group` (and the exclusivity index) and `categorization_rules.category_tag_id`
      (its value joins the rule's tags). No earlier migration is edited. Minimum clean-up only: a
      later duplicate top-level name gets " (<group name>)"; a split, import line record, import
      link record or rule with two tags of one tree keeps the deepest, then the lowest id. Tag ids
      and the `AUTOINCREMENT` high-water mark survive (rules and import records point at ids
      without foreign keys).
- [x] Domain rule "at most one tag per tree per split" in `internal/bookkeeping`, validated first,
      with the typed error `tag_same_tree` (params `tag_id`, `other_tag_id`, `root_tag_id`) on
      every write path that sets tags: entry create and edit, split editor (create and update),
      `ReplaceSplitTags`, batch edit (`batch_tag_same_tree` naming the transactions when an added
      tag meets a kept tag of its tree), import commit, rules apply, to-review `SetTags`.
- [x] Moving a tag into another tree is refused while splits would end up with two tags of one
      tree (`tag_move_conflicts`, params `tag_id`, `parent_id`, `splits`); moves inside a tree or to
      the top level always work.
- [x] Integrity check reports splits with two tags of one tree (`split_tags_same_tree`).
- [x] Rules: actions are a list of tags (at most one per tree, `rule_tag_same_tree` on save) and a
      payee; priority order, first match stops unless continue (continue rules add tags, no payee);
      on a tree conflict the earlier tag wins and the later one is dropped; broken-rule semantics
      unchanged (`category_tag_missing` gone, a deleted tag is `tag_missing`).
- [x] Suggestions: the single most likely tag per line, same sources and thresholds (rules' first
      tag, payee history, description similarity), history = the tags of posted Income/Expenses
      splits; a transaction with several tags counts once in the totals. `import_lines.suggested_*`
      unchanged.
- [x] "No tags" semantics for the to-review list, its count, the Início card (`untaggedCount`...)
      and the register filter (`untagged`); accept-suggestion, pick tags and batch flows write
      through `SetTags` / `SetTagsEach` (one or more tags per transaction).
- [x] Import: tags recorded in `import_line_tags` still drive the undo's comparison (count renamed
      `retagged`); an undo restoring a linked split's tags keeps one per tree.
- [x] Service contract documented in `technical-decisions.md` (*Tags*, "Service contract after
      M2-S11") for the frontend.
- [x] Tests (Go): one-per-tree refusals on each write path, siblings and cousins refused,
      different trees allowed, many tags per split, move conflicts, integrity check, rules conflict
      resolution, no-tags review semantics, suggestions over multi-tag history, migration `00010`
      on a ledger built with 00001-00009 holding groups, a category rule and conflicting splits.
- [x] Frontend: Tags screen without groups (one tree list), one multi-tag field everywhere
      sending `tagIds`, pickers that block a second tag of a tree (`rootId` on every
      `TagRef`/`TagNode`), batch edit without category, review "Adicionar tags", rules dialog with
      tags only, PT-BR messages for the new codes, mocks and E2E updated. *As built:*
      `TagPicker` takes the tag tree (default `tagState.tree`), disables the rows of an already
      used tree ("mesma árvore de X", `aria-disabled`) and shows "Só uma tag por árvore: já tem
      “X”" when one is chosen anyway; to swap, the user removes the old chip (batch edit: "Tirar
      tags" in the same edit). Tags screen: one card with the tree, create, subtag, rename, color
      (including "Sem cor"), move, hide, delete; **no merge** (the service has none). Register:
      "Tags" column shows every tag plus "Sem tags", filter "Só sem tags" (`?sem-tags=1`). Início
      card "Sem tags". Review list: "Adicionar tags" + "Salvar" per row, "Adicionar tags" for the
      selection, "Usar" adds the suggested tag, the rule offer carries the chosen tags. Rules: tags
      only, continue allowed with any tags and no payee. Import review: one tag field, a low
      suggestion is offered while the line has no tag of its tree. Mock bindings (`mocks/*`) and
      `lib/errors.ts` follow the new contract; dead messages removed.
- [x] Create a tag inside a tree from the shared tag field *(requested, 23/10/2026)*. *As built:*
      when the typed text is not an existing tag, `TagPicker` (`allowCreate`) offers "Criar “X”"
      (new top-level tag) and "Criar dentro de uma tag…"; the second opens a **parent step** in the
      same list (title "Criar “X” dentro de qual tag?", searchable by name or path, indented tree,
      nested tags at any depth, rows where the name is already taken are disabled "já tem “X”").
      A typed path (`Casa > Mercado`, also `›` or no spaces) offers one line, "Criar “Casa >
      Mercado”", that creates the names that do not exist yet, each inside the previous one (a
      missing parent is created too; the line says "cria N tags novas"); a path that exists, or
      one still ending in a separator, offers nothing. If the split already holds a tag of the
      target tree the pick does **not** create yet: a **confirmation step** says so in PT-BR
      (more specific: "Você já escolheu “A”. A nova tag “B” é mais específica…"; otherwise "Só cabe
      uma tag por árvore…") with "Trocar e criar" / "Voltar"; afterwards a notice says what left.
      Nothing is created while typing, only on that explicit pick or confirmation. The new tag is
      created by `TagService.CreateTag` (top-level gets the automatic color), the tree is
      refreshed and the tag selected in the field that opened the picker; in the review list and
      batch edit it joins the picker's selection as usual. Tags made in the import review persist
      even if the import is cancelled (same as the top-level tags created there before; payees
      are chosen by name or id and not created by the picker). Pure logic in `lib/tags.ts`
      (`parseTypedPath`, `planPath`, `childNamed`, `creationSwap`, `searchText`, `newPath`). No
      Go change; mocks already enforce the rules. Typed errors reuse the existing translations.

**Dependencies:** M1-S7, M2-S7, M2-S8, M2-S9.

---

### M2-S12: Mercado Pago account statement importer (CSV) *(requested addition, 23/10/2026)*

**As** the user, **I want** to import the account statement CSV that Mercado Pago generates,
**so that** my Mercado Pago account is in the ledger without typing, with the same review,
deduplication and undo as the OFX files.

Requested after analysing real Mercado Pago files (kept in the git-ignored `local/samples/`):
Mercado Pago has no OFX export, so the generic importer cannot read it. Format findings are in
`technical-decisions.md` (*Mercado Pago sources*). The statement is generated on the Mercado Pago
site/app (Saldos e extratos > Gerar extrato da conta); the vendor limits a file to about 31 days.

**Acceptance criteria**
- [x] New subpackage `internal/importers/mercadopago` (statement CSV), registered as its own
      source, account kinds bank and wallet (S1 `AccountKinds`). `Detect` by the movements header
      `RELEASE_DATE;TRANSACTION_TYPE;REFERENCE_ID;TRANSACTION_NET_AMOUNT;PARTIAL_BALANCE` and the
      summary header on line 1, with confidence; files of other sources are not claimed.
- [x] Parsing: ASCII, no BOM, `;` separated, LF and CRLF tolerated. Line 1 is
      `INITIAL_BALANCE;CREDITS;DEBITS;FINAL_BALANCE`, line 2 its values, line 3 empty, line 4 the
      movements header, then one movement per line. Dates `DD-MM-YYYY` (no time). Amounts with a
      decimal comma, signed (minus for outflows); the parser accepts both `1234,56` and
      `1.234,56` (separate unit tests, since no value of 1,000 or more was seen in a real file).
      Amounts become `int64` centavos, never floats.
- [x] `TRANSACTION_TYPE` is kept as the raw description (it carries the counterparty name for
      Pix; the trailing space is dealt with by the fingerprint normalization). `REFERENCE_ID`
      (12 to 13 digits) is the external ID, but it was unique only within the sample, so global
      uniqueness is **not** assumed: deduplication keeps the S3 rules (key with date and amount,
      fingerprint with occurrence index otherwise).
- [x] `StatementInfo`: period = min and max `RELEASE_DATE` (the CSV has no explicit period);
      statement balance and date = `FINAL_BALANCE` at the last movement date; no external account
      identifier in the file (none is set; the remembered target account of S3/S4 is the only
      link).
- [x] Integrity checks, all run before anything is returned: (a) initial balance + sum of
      movements = final balance; (b) credits + debits = sum of movements; (c) the
      `PARTIAL_BALANCE` chain (first line = initial + its amount, each next line = previous + its
      amount). **Decision:** a mismatch **blocks the import** with a typed error that names the
      line and the check, because a broken chain means the file was mis-parsed; it is not
      downgraded to a warning in the review.
- [x] An empty period (summary only, zero movements) yields the existing "no transactions" typed
      error.
- [x] XLSX and PDF versions of the same statement carry identical data (the XLSX stores every
      cell as text, the PDF is a rendering) and are **out of scope**: only CSV.
- [x] S6 cleaning rules get Mercado Pago entries, data-driven (a table line each, no new code
      path): `Pix enviado <name>` and `Pix recebido <name>` (presumed, not yet seen in a real
      file) yield the counterparty name; `Rendimentos` is own-account income with **no payee**
      (tagged by rule or suggestion). Tests on the synthetic fixture.
- [x] Synthetic fixture `testdata/importers/mercadopago/account-statement.csv` (invented names
      and amounts, same structure): a Pix out and a Pix in, a `Rendimentos` line, a refund-like
      line and a card-payment-like line (the latter is used by M2-S13). Amounts of 1,000 or more
      with and without the thousands separator are covered in separate unit tests.
- [x] Wiring through the existing registry (`Detect` by header) and `ImportService`, with no
      special case in the flow; PT-BR messages in `lib/errors.ts` for the new error codes
      (integrity mismatch with line and check, malformed header, line, amount or date); mock
      bindings read the fixture.
- [x] Tests: table-driven Go tests on the fixture (lines, period, balances, signs, each of the
      three integrity checks failing on a tampered copy, empty period, CRLF, both thousands
      formats, `Detect` against OFX and unrelated files); an end-to-end `Plan`/`Commit` with an
      idempotent re-import; Playwright E2E on mock bindings importing the fixture (review,
      payees, commit).

**As built (23/10/2026)**
- `internal/importers/mercadopago` registers source `mercadopago` ("Mercado Pago"). `AccountKinds`
  returns only `KindBank`: the importers package has no wallet kind, and the target-account check
  (bank or savings asset) is the one OFX bank statements use, so a Mercado Pago account is created
  as a checking account.
- `Detect`: summary header on line 1 gives 80, plus the movements header on line 4 gives 95; BOM
  and CRLF tolerated. A description may contain `;` (the last three columns are read from the end).
- Typed errors (params): `mercadopago_invalid_header` (line), `mercadopago_invalid_line` (line),
  `mercadopago_invalid_date` (line, value), `mercadopago_invalid_amount` (line, field, value),
  `mercadopago_integrity` (check = `balance_chain` | `initial_final` | `credits_debits`, line,
  expected, found in centavos; the two summary checks report line 2). The balance chain is checked
  line by line while reading, then the two summary checks; an empty period returns the existing
  `import_no_lines` from `Parse` (after the summary checks), so the file is refused when read.
- S6 table: `Pix enviado`, `Pix recebido`, `Estorno|Devolução [de] Pix enviado|recebido` (refund,
  counterparty as payee), `Rendimentos` (new kind `yield`, no payee) and `Pagamento de|da fatura ...`
  (internal, no payee), ported to `mocks/payeeCleaning.ts`. The refund and card payment wordings are
  presumed, like Pix received.
- The mock bindings parse the same CSV with the same checks and codes; the file picker pattern now
  includes `*.csv`; the drop text, picker filter and "unknown format" messages mention the CSV.
  `errors.ts` and `pt-BR.json` have the new codes (the integrity message differs per check).
- Fixture `testdata/importers/mercadopago/account-statement.csv` (8 lines, 2026-03-02 to 03-21):
  yield x2, Pix out x2, Pix in, Pix refund, and the card-payment-like line `Pagamento de fatura do
  cartao` of R$ 650,00 on 15/03 (for the M2-S13 pair test). Amounts of 1,000 or more, both
  thousands formats, CRLF/BOM and every error path are inline unit tests.
- Tests: `mercadopago_test.go` (table-driven), `internal/importers/mercadopago_import_test.go`
  (Plan/Commit and idempotent re-import), cleaning rows in `payees_test.go`, `errors.test.ts`, and
  Playwright `e2e/import-mercadopago.spec.ts` (review, payees, commit, re-import, integrity refusal,
  empty period).

**Dependencies:** M2-S1 to M2-S10.

---

### M2-S13: Mercado Pago credit card statement importer (PDF) *(requested addition, 23/10/2026)*

**As** the user, **I want** to import the credit card invoice PDF that Mercado Pago generates,
**so that** the card's purchases, installments and payments are in the ledger without typing.

Requested after analysing a real invoice (7 pages, kept in the git-ignored `local/samples/`).
Mercado Pago offers the invoice only as PDF; the file is text-based (no images, no OCR needed).
Format findings are in `technical-decisions.md` (*Mercado Pago sources*).

**Acceptance criteria**
- [x] **Spike first (library choice).** A PDF reading library in Go is needed (candidates:
      `ledongthuc/pdf`, `pdfcpu`; the `pdftotext` binary is **not acceptable**: not portable).
      Pick the one that, on a **synthetic PDF with the same layout**, reproduces one movement per
      line (`DD/MM <description> R$ <value>`) in content order, or exposes positioned text so rows
      can be rebuilt. Record the choice, its justification and the rejected candidates in
      `technical-decisions.md` and in its approved dependencies (AGENTS.md: a dependency needs
      justification and a document update). The other criteria start after this one.
- [x] New subpackage `internal/importers/mercadopago` (invoice PDF), registered as its own
      source, account kind credit card. `Detect` by the PDF signature plus markers of the layout
      (the card header and the "Total da fatura" text). The target account must be a card
      account: the S3 wrong-kind rule applies as is.
- [x] Row reconstruction: with raw content-order extraction each movement is one line
      `DD/MM <description> R$ <value>`, but default extraction emits the columns (Data |
      Movimentação | Valor em R$) as separate blocks; the parser rebuilds rows by position or by
      content order, and the result must not depend on the block order.
- [x] Sections per card: header `Cartão Visa [************NNNN]`; the last 4 digits are the
      **external account identifier**. Physical and virtual cards may share one invoice and map
      to the same account (the lines of every section go into one statement).
- [x] Header and summary fields read: Fechamento da fatura, Próximo fechamento, Vencimento,
      Total da fatura de <month>, Limite total / utilizado / disponível, Resumo da fatura
      (Pagamentos e créditos devolvidos, Juros do mês anterior, Multas por atraso) and the
      per-card totals. The fixed explanatory text about rotativo, IOF and installment rates is
      ignored. Statement period and balance come from the closing date and the total.
- [x] **Year inference:** transaction dates have no year; the year comes from the closing date,
      and a month after the closing month belongs to the previous year (a December purchase on a
      January invoice). Table-driven tests around the year boundary.
- [x] **Direction and validation:** amounts carry no sign in the text. Direction is inferred from
      the description (payments such as "Pagamento da fatura de <month>/<year>", reversals,
      "estorno" and "devolução" are credits; the rest are debits), and the result is
      **validated**: purchases + charges - payments and credits must equal "Total da fatura". A
      mismatch **blocks the import** with a typed error naming the totals (the same policy as
      the CSV balance chain in M2-S12); nothing is imported on a guess.
- [x] No `FITID` in the file: lines are identified by the fingerprint with the occurrence index
      (S1), so identical purchases on the same day do not collapse and a re-import is idempotent.
- [x] Installments appear inside the description ("Parcela X de Y"): kept raw; parsing is M4-S3.
- [x] **Charges decision** (juros, IOF including international, multa): decide whether they are
      lines of the invoice or only summary fields, implement accordingly and document the
      decision in `technical-decisions.md`. Charges that are lines are imported as ordinary
      debit lines; summary-only charges take part in the total validation and are shown in the
      review as information, never invented as lines.
- [x] S6 cleaning rules get the invoice wordings (data-driven table lines); the payment line
      yields no payee (own-money movement).
- [x] **Payment pair:** the invoice's payment line is linked to the bank-side payment through the
      existing S3 transfer-pair logic, exercised in a test with the card-payment-like line of the
      M2-S12 CSV fixture (account side and card side), for the linked and not linked outcomes and
      the undo.
- [x] Fixture: a **synthetic PDF generated for the tests** with the same layout (never the real
      invoice), with its generator or a documented way to regenerate it, in
      `testdata/importers/mercadopago/`. Real PDFs stay in the git-ignored `local/`.
- [x] Wiring through the registry and `ImportService` (file as bytes); PT-BR messages for the new
      error codes (unreadable PDF, layout not recognized, total mismatch, invalid date or
      amount); mock bindings read a pre-extracted form of the synthetic invoice; Playwright E2E
      importing the fixture (card account, payment linked as a transfer).
- [x] Tests: table-driven Go tests on the synthetic PDF (lines, directions, year inference,
      total validation failing on a tampered copy, two card sections on one account, installment
      text kept, fingerprints with repeated purchases, idempotent re-import, wrong-kind target)
      and the payment pair test above.

**As built, backend (23/10/2026)**
- Spike: `github.com/ledongthuc/pdf` (pinned `v0.0.0-20250511090121-5959a4027728`, BSD-3-Clause,
  pure Go, no dependencies of its own) exposes every glyph with its position; rows are rebuilt by
  baseline. `pdfcpu` was rejected (no text extraction, only raw content streams); details and other
  rejected candidates in `technical-decisions.md` (*Backend stack*).
- Same package `internal/importers/mercadopago` (`card.go`, `cardtext.go`), second importer
  `mercadopago-card` ("Mercado Pago"), account kind credit card, registered from `init` (the
  service's existing blank import covers it). `Detect`: 95 (both markers and a card header), 60
  (both markers), 10 (any other PDF, so `Parse` reports why it cannot read it), 0 (not a PDF).
- Finding that refines the validation criterion: "Total da fatura de <month>" is the **previous**
  invoice's total; the checks are, in order, `card_total` (each section's lines = its `Total`),
  `credits` (credit lines = Pagamentos e créditos devolvidos), `debits` (debit lines = Consumos +
  the charges that are lines), `summary` (previous total − payments and credits + Consumos +
  charges = Total). Statement balance = −Total at the closing date.
- Charges decision: a summary charge is a line when the debit lines beyond Consumos account for it
  (subset of tarifas, juros, multas), else **summary-only** (validated, not imported, returned in
  `StatementInfo.CardInvoice.SummaryOnlyCharges` for the review). Direction rules, year rule and
  all codes are in `technical-decisions.md` (*Card invoice importer as built*).
- Error codes: `mercadopago_card_unreadable` (reason `not_pdf` | `encrypted` | `corrupt`),
  `mercadopago_card_no_text`, `mercadopago_card_layout` (missing `markers` | `closing_date` |
  `total`), `mercadopago_card_invalid_date` (page, row, value; or field, value for a header date),
  `mercadopago_card_invalid_amount` (page, row, value), `mercadopago_card_integrity` (check,
  expected, found; card for `card_total`); zero movements give `import_no_lines`.
- Service contract: `StatementInfo.cardInvoice` (`ImportCardInvoice` or null) with the summary,
  limits, cards and summary-only charges; nothing else changed.
- Payment pair: the S3 logic needed a change, since the files share no `FITID`. A line cleaned as
  `internal` (the invoice payment) now also pairs with an opposite-amount `internal` line imported
  into another account within 3 days (`db.FindCreatedImportLinesElsewhereByDate`); linked, not
  linked, undo, both import orders, the date window and a non-payment line are tested.
- S6: refund (`Estorno|Devolução|Reembolso <name>`), bare `IOF ...` (no payee) and the new kind
  `charge` (juros, multa, encargos, tarifa, anuidade; no payee); ` Parcela X de Y` is removed from
  payee names. Ported to `mocks/payeeCleaning.ts` (see *As built, frontend*).
- Fixtures `card-invoice.pdf` and `card-invoice-year-boundary.pdf`, generated by
  `cardfixture_test.go` (`-update` rewrites them; a test fails if they drift).
- Tests: `card_test.go` (fixture lines and summary, column-block vs row order, year boundary,
  `inferDate`, direction table, each integrity check on a tampered copy, charges as lines or
  summary-only, every error code, boilerplate ignored, row builder, `Detect`), cleaning rows in
  `payees_test.go`, `internal/importers/mercadopago_card_import_test.go` (Plan/Commit, idempotent
  re-import, wrong kind, payment pair) and `services/import_mercadopago_card_test.go`.

**As built, frontend, mocks and E2E (23/10/2026)**
- PT-BR messages and `lib/errors.ts` translators for the six codes (the reason, missing part, row
  and page, the failing check and its amounts through `formatBRL` are in the text; the integrity
  message names the check: card total with the card's last digits, credits, debits or the summary);
  Vitest cases in `errors.test.ts`.
- `STATEMENT_PATTERN` is now `*.ofx;*.qfx;*.csv;*.pdf`; the drop text and the dialog filter list
  the PDF invoice.
- Review (`ImportFlow.svelte`): for a card invoice (`plan.statement.cardInvoice`) a second card
  "Resumo da fatura" under the summary shows the closing and due dates, the invoice total, the
  previous invoice, one line per card (last digits, lines, printed total) and, when present, an
  info note ("Encargos só no resumo da fatura") listing the summary-only charges. It is
  informative, never blocks, and never creates lines. Existing components and the `note--info`
  variant only; no new badge.
- Mocks: `mocks/imports.ts` recognises a PDF by its header and, for the synthetic invoice, returns
  the statement the Go importer yields for `card-invoice.pdf` (13 lines, two cards, the interest as
  summary-only), emulating the file-level errors (encrypted, corrupt, no text, layout markers and
  total) and the **summary** integrity check only (the printed total against the lines'); the
  other three checks are covered by the Go tests. The own-money payment pairing (opposite amount,
  `internal` kind, within 3 days, no common `FITID`) is ported, and `mocks/payeeCleaning.ts` has the
  new cleaning rows (refund, bare IOF, `charge`, ` Parcela X de Y` removed from names).
- E2E `e2e/import-mercadopago-card.spec.ts` (mock bindings): the CSV statement imported first, then
  the invoice into a card account: summary block, summary-only interest, payment shown as "Pagamento
  já importado" and linked as a transfer, payees, commit, re-import all duplicates; no bank-side
  payment leaves the payment as a new line; a tampered total is refused naming the summary check;
  an unreadable and an encrypted PDF say why.

**Dependencies:** M2-S1 to M2-S10 and, for the payment pair test, M2-S12.

---

### M2-S14: Set or adjust an account's opening balance *(requested addition, 23/10/2026)*

**As** the user, **I want** an easy way to set or fix an account's opening balance at any time,
even when I gave none when creating the account (or it was wrong), **so that** the balance matches
the bank without inventing a fake income or expense.

**Acceptance criteria**
- [x] "Ajustar saldo inicial" is reachable from the account row in Contas, from the register header
      and from a quiet note next to the register balance of an account without an opening
      balance (it disappears once one is set; no modal, no nagging).
- [x] The dialog shows the current opening balance (or that there is none), takes the amount with
      the create dialog's field and sign convention (what you have; what you owe for cards and
      loans) and a date (default: the entry's date, else the day before the earliest entry, else
      today; editable), and previews "O saldo atual passa de X para Y".
- [x] An existing opening entry is updated in place (amount and date, one write, `change_counter`
      bumped once, no duplicate); without one it is created exactly as account creation does; zero
      removes it after a confirmation that says so.
- [x] The entry stays an opening balance (Equity counterpart): not in "A revisar", not income or
      spending in the Home figures, not seen by rules or suggestions, and never offered as a possible
      duplicate of a statement line. Works with many entries and imports and with a date later than
      other entries (balance as of a date stays consistent; forecasts never count).
- [x] Refusals with typed errors: reconciled entry (`opening_balance_reconciled`), closed account,
      group, root, account that is not real, invalid date or amount. Future dates follow the create
      flow (allowed).
- [x] Import interplay: the M2-S3 balance comparison uses the adjusted value; import undo is not
      affected by the opening entry (both tested). "Adjust from the import warning" is an idea, not
      built.
- [x] Backend: `bookkeeping.GetOpeningBalance`/`SetOpeningBalance`, `AccountService.OpeningBalance`/
      `SetOpeningBalance`; table-driven Go tests (create, update, date, zero, signs of asset, card and
      loan, refusals, cleared mark, not income or expense, balance on date, import comparison, undo,
      duplicates); integrity check green.
- [x] Frontend: `OpeningBalanceDialog.svelte`, entry points, mock bindings with the same rules,
      `errors.ts` + `pt-BR.json`, Vitest for `lib/opening.ts`, Playwright E2E on mock bindings (set
      on an account created without one, change amount, change date, zero removes, both entry
      points, keyboard only, hint appearing and disappearing, card sign, reconciled refusal).

**Requested addition: negative opening balance (23/10/2026)**
- [x] The opening balance accepts a negative value, when creating an account and when adjusting
      it: an overdrawn bank account ("no vermelho"), or a card/loan with a credit in the user's favor
      (positive = what was owed, negative = credit). Natural terms; asset holds it as a debit,
      liability as a credit, so the raw splits are `-x` / `+x` for a negative asset and `+x` / `-x`
      for a negative card or loan.
- [x] The amount stays positive digits (`MoneyInput` is digits-only everywhere; a typed minus is
      dropped) and the direction is an explicit choice, in the two opening-balance dialogs only:
      `fp-segment` group "A conta começou:", asset accounts "Com saldo" / "No vermelho", cards and
      loans "Devendo" / "Com crédito a meu favor", default the usual one, hidden while the amount is
      empty or zero. The dialog converts to the signed natural amount for the service; the adjust
      dialog opens on the magnitude with the direction preselected. Storage and the service contract
      are unchanged (origin and destination swapped for a negative amount).
- [x] One-line hint under the direction control explains the unusual option ("No vermelho": started
      below zero; "Com crédito a meu favor": overpaid); the preview, the "nothing changed" detection,
      zero-removes and the create flow work with the converted signed amount.
- [x] Go: no change needed in the core (range check was already symmetric); new table-driven tests
      for asset, investment, card and loan (creation, adjustment across zero, same value unchanged,
      late create, zero removes, raw signs, `AccountBalanceOn`, integrity, limits on the negative
      side) and an importer test of the balance comparison with a negative opening balance. The mock
      `Create` gained the same range check as the core.
- [x] Tests: Vitest (`toNatural`/`fromNatural`, opening helpers with negatives); Playwright
      `e2e/opening-balance-negative.spec.ts` (create "No vermelho", adjust to negative and back,
      keyboard-only flow through amount and direction, card credit preview, control absent for
      empty/zero, a typed minus rejected everywhere).

**As built (23/10/2026)**
- Reuses the creation model (no schema change): the opening entry is the posted two-split
  transaction between the account and the Equity account with `subtype = 'opening_balances'`, found
  by shape (`db.FindOpeningEntry`, earliest by date and id). Contract and UX decisions are in
  `technical-decisions.md` (*Opening balance adjustment*).
- `db.ListManualCandidates` (and the mock import backend) skip transactions touching the opening
  balances account: without it an opening balance with the same date and amount as a statement line
  showed as a possible duplicate (the new importer test failed before the change).
- Reconciled entries are refused outright (no "confirm to un-reconcile" path, unlike the register's
  edit); cleared ones go back to not cleared when the amount changes.

**Dependencies:** M1-S4, M1-S11, M2-S3, M2-S5.

---

### M2 definition of done

A month of real Nubank statements (checking account and credit card) is imported with the
generic OFX importer, with no double-counting on overlapping files, most lines tagged by
rules or suggestions, the rest in the to-review list, and any import undoable as a whole.
Mercado Pago account statements (CSV, M2-S12) and credit card invoices (PDF, M2-S13) import
through their own importers with the same guarantees. Verification with real files is done by
the user locally; no real statement enters the repository (real samples live in the git-ignored
`local/samples/`).

**Met (23/10/2026).** The user tested M2 locally with real import data and reported it works. The
user did not list which sources or flows were exercised, so this does not say that every importer
(Nubank OFX, Mercado Pago CSV and PDF) or every M2 screen was checked in the real window. Real
files stay in the git-ignored `local/samples/`; nothing from them is in the repository. M1-S1's
Linux build check is still open.

## M3: Sync

**Goal:** move one ledger safely between two machines through a folder that a cloud client keeps
in sync, with two actions the user triggers, **Receber** (folder → this computer) and **Enviar**
(this computer → folder), never losing a change or overwriting one silently.

**Model (decided by the user, 24/10/2026; mechanics in `technical-decisions.md`, *Sync*).**
Execution is always local: the ledger database stays in the data folder and the app works on it.
Sync copies the whole ledger between that database and **one encrypted file** in the ledger's sync
folder. Nothing is automatic or silent: no session lock, no manifest, no merge, no background or
on-open sync. The only prompt the app raises by itself is the ask-on-close dialog (M3-S8).

**Builds on:** the registry `ledgers.json` and the session holder (M1-S3); `Session.Snapshot` and
`backups/<ledger_id>/` with a window of 30 per kind (`before-undo`, M2-S5); `db.Backup`
(`VACUUM INTO`); `db.Inspect` (read-only identity and schema version, `schema_too_new`,
`not_a_ledger`); `meta.change_counter`, bumped once by every bookkeeping write;
`bookkeeping.CheckIntegrity`; the open password hash in `meta` (M1-S13), which travels inside the
ledger; `config.DataDir()`; the injected native dialog of `FileService` (M2-S4). Not there yet and
added by these stories: `filippo.io/age` and `zalando/go-keyring` in `go.mod`, a folder picker, a
way to read `change_counter` from the session and from a file, `Manager.StoreBackup`, and backups
of the kinds below.

**Dependency order:** S1 → S2 → S3 → S4 → S5 → S7 → S8, with S6 independent.
- **S1 first:** every other story reads the per-ledger settings and the state it computes. The state
  needs only file hashes, so S1 is tested with plain bytes in the folder before any encryption exists.
- **S2 before S3:** a receive needs a real encrypted file to receive, and S2 brings the encryption
  and a minimal type-the-passphrase dialog (a send cannot encrypt without one).
- **S4 after S2 and S3:** its two choices are a send and a receive with a backup and a hash check
  added.
- **S5 after S2** (it extends the S2 dialog); placed after S4 so the "changed on the other computer"
  path can be tested through a real receive.
- **S7 after S3 and S5:** adding a ledger here is a receive into a new file, with the full
  passphrase dialog.
- **S8 after S2 and S4:** "Enviar" in the close dialog is the normal send, which can end in the
  both-changed choice.
- **S6 independent:** S2 to S4 write their backups through the existing `Session.Snapshot` and a new
  `Manager.StoreBackup`, so they do not wait for it. S6 adds the list, restore, `before-restore`,
  `before-migration` and one retention rule; its `before-migration` part closes a gap that exists
  today and can ship at any point.

### M3 shared rules (apply to every story)

**Words in the UI (PT-BR, Paraglide, keys `sync_*`):** "livro", "pasta de sincronização",
"frase-senha", "cópia de segurança", "Receber", "Enviar", "Manter a minha", "Usar a da pasta",
"Perguntar ao fechar". Never "banco de dados", "snapshot", "hash", "manifesto", "lock", "sync",
"push", "pull", "migração", "esquema", nor any accounting term ("débito", "crédito", "lançamento",
"partida"). Every failure message says what happened, whether anything changed on this computer
(usually "Nada foi alterado neste computador") and what to do next. Examples:
`sync_remote_incomplete`: "O arquivo na pasta ainda não chegou inteiro. O programa da nuvem
provavelmente ainda está sincronizando. Tente de novo em alguns minutos. Nada foi alterado neste
computador." `sync_schema_too_new`: "A versão na pasta foi salva por um FinancePlus mais novo.
Atualize o app neste computador para receber." `sync_remote_changed`: "A pasta tem uma versão
deste livro que este computador ainda não recebeu. Receba primeiro."

**Typed errors (stable codes, params; the Go core returns no text):** `sync_not_configured`,
`sync_folder_unavailable`, `sync_folder_not_writable`, `sync_folder_inside_data`,
`sync_folder_used_by_ledger` (`ledger_name`), `sync_folder_other_ledger`,
`sync_folder_several_ledgers`, `sync_remote_missing`, `sync_remote_changed`,
`sync_remote_changed_again`, `sync_local_changes`, `sync_both_changed`, `sync_remote_incomplete`,
`sync_passphrase_wrong`, `sync_passphrase_too_short` / `sync_passphrase_too_long` (`min`, `max`),
`sync_schema_too_new` (`found`, `supported`), `sync_ledger_mismatch`, `sync_remote_corrupt`
(`count` when it comes from the integrity check), `sync_replace_failed`, `sync_ledger_already_here`
(`ledger_name`), `keyring_unavailable`, `backup_other_ledger`, `backup_unreadable`. Each has a
PT-BR message and an `errors.ts` translation; the passphrase never appears in params or logs.

**Per-machine sync state** (per ledger, in that ledger's `ledgers.json` entry, never in the ledger
database, so a snapshot never carries one machine's state to another): `folder`, `askOnClose`
(default `true`), `syncedRemoteHash` (SHA-256 of the whole encrypted file as this machine last sent
or received it; empty when never synced here), `syncedChangeCounter` (the `meta.change_counter` of
the snapshot that was sent or received, not the counter after later writes), `lastSyncAt` (display
only). No machine name or ID. A registry without the block (or rebuilt by scanning) means sync is
off for that ledger.

**The folder file:** `<ledger_id>.fpl.age` (the ledger's UUID, so the file identifies its ledger
without the passphrase and shows nothing readable, not even the ledger name). A ledger's folder
holds exactly one such file; other files (a cloud client's conflicted copies, notes, partial
uploads of the app) are ignored. A `*.fpl.age` named for another UUID marks the folder as another
ledger's.

**Detection:** remote changed ⇔ the SHA-256 of the folder file now differs from
`syncedRemoteHash`; local changed ⇔ the ledger's current `meta.change_counter` differs from
`syncedChangeCounter`. The local database file is never hashed (its bytes change on open and
checkpoint) and age encryption is randomized, so equal content never means equal files. Timestamps
never decide; the folder file's modified time is shown for information only.

| Local changed | Folder file | State (chip text) | Receber | Enviar |
|---|---|---|---|---|
| no | same hash | `in_sync` "Sincronizado" | nothing to do | nothing to do (writes nothing) |
| yes | same hash | `local_changes` "Alterações não enviadas" | refused `sync_local_changes` | sends |
| no | different hash | `remote_changed` "Versão diferente na pasta" | receives (backup first) | refused `sync_remote_changed` |
| yes | different hash | `both_changed` "Mudou nos dois lados" | opens the choice (S4) | opens the choice (S4) |
| never synced here | none | `not_sent` "Ainda não enviado" | refused `sync_remote_missing` | first send |
| never synced here | this ledger's file | `both_changed` | opens the choice | opens the choice |
| synced before | none | `remote_missing` "Cópia não encontrada na pasta" | refused `sync_remote_missing` | sends after a confirmation |
| any | another ledger's file | `folder_other_ledger` "Pasta de outro livro" | refused `sync_folder_other_ledger` | refused `sync_folder_other_ledger` |
| any | folder missing or unreadable | `folder_unavailable` "Pasta indisponível" | refused `sync_folder_unavailable` | refused `sync_folder_unavailable` |
| (sync off) | — | `off` "Sincronização desligada" | — | — |

Found only when receiving (the state stays as it was, the stored hash is **not** updated, nothing
local changes): incomplete or tampered file (`sync_remote_incomplete`: the authenticated decryption
fails, which is how a half-synced file shows up), wrong passphrase (`sync_passphrase_wrong`), file
from a newer app (`sync_schema_too_new`), a file whose ledger inside is another one
(`sync_ledger_mismatch`), a file that decrypts but is not a sound ledger (`sync_remote_corrupt`).

**Invariants:** plaintext ledger bytes never go into the sync folder (snapshots and decrypted copies
live in `<dataDir>/tmp/`, removed on success, on failure and, for leftovers of a crash, on the next
start); the database never lives inside a sync folder and a sync folder is never inside the data
folder; the folder file is only ever replaced by renaming a fully written temporary file in the same
folder; nothing local is replaced before the received copy has been decrypted, inspected, migrated
if older and integrity-checked in `<dataDir>/tmp/`; a local backup is written before every replace,
a failure after it puts it back, and no stale `-wal`/`-shm` survives a replace; the stored hash and
counter change only after a completed send or receive; a ledger's folder is never another ledger's
folder on this machine; the passphrase is never logged, never in an error's params, never in
`ledgers.json`, the database or the sync folder.

**Two-machine Go test harness** (used by S1 to S8): `internal/sync` tests build two machines as two
temp data folders (each with its own `ledgers.Manager`, registry and injected clock) and give each
its own temp view of the sync folder, plus a "cloud" helper that propagates files from one view to
the other on demand and can hold a file back, deliver it truncated (zero bytes, header only, cut in
the payload), flip bytes, delete it, or add a conflicted copy next to it. Keyring through
`keyring.MockInit()` / `MockInitWithError`; the age scrypt work factor lowered in tests. Every test
that writes ends with the integrity check on both machines and a scan proving no file in either
folder view starts with the SQLite header (`SQLite format 3\0`) and `<dataDir>/tmp/` is empty.

---

### M3-S1: Sync settings per ledger and status

**As** the user, **I want** to turn sync on for one livro, point it to a folder and always see
whether this computer and the folder are in step, **so that** I know when to send or receive.

**Acceptance criteria**
- [x] `ledgers.json` entries gain an optional `sync` block with the per-machine state above; a
      registry without it loads unchanged and round-trips; `Disable` removes the block and never
      touches the folder's files. Tests.
- [x] `internal/sync` (no Wails imports): `FileName(ledgerID)` returns `<ledger_id>.fpl.age`;
      `ValidateFolder` refuses, with typed codes: missing or unreadable (`sync_folder_unavailable`),
      not writable (a probe file is created and removed: `sync_folder_not_writable`), inside the
      data folder or containing it (`sync_folder_inside_data`), equal to or nested with another
      ledger's folder on this machine (`sync_folder_used_by_ledger`), holding another ledger's file
      (`sync_folder_other_ledger`). A folder holding this ledger's file is accepted (state
      `both_changed` until the user chooses). Table-driven tests for every case.
- [x] A way to read the current `meta.change_counter` of the open ledger (`Session.ChangeCounter`),
      used only for the state.
- [x] `sync.Status` needs no passphrase and decrypts nothing: it streams the folder file through
      SHA-256 and returns the state of the table, the folder file's modified time, the number of
      local changes since the last sync (`change_counter - syncedChangeCounter`, when synced here)
      and `lastSyncAt`. Tests for every row on two machines (the folder files written as plain bytes
      by the harness; detection does not depend on their content), including a conflicted copy next
      to the file (ignored) and a changed modified time with the same bytes (still `in_sync`).
- [x] `services.SyncService` registered in `main.go`: `Settings`, `Configure(folder)`, `Disable`,
      `SetAskOnClose(bool)`, `Status`; `FileService.PickFolder(title)` with the dialog function
      injected from `main.go` (services keep no Wails import).
- [x] Screen "Sincronização" (`#/sincronizacao`) for the open livro: off by default; choose the
      folder; a short explanation (the folder is kept in sync by your cloud program, the livro itself
      stays on this computer, the copy in the folder is protected by a frase-senha, nothing happens
      until you press Receber or Enviar); the state, the last sync and the folder file's modified
      time ("Arquivo na pasta modificado em …", information only); "Perguntar ao fechar" (on);
      disable with a confirmation saying the folder's file stays where it is.
- [x] The state chip is always visible for a synced livro in the ledger header / sidebar, uses
      existing badge variants only, opens the screen, and is refreshed on open, after every sync
      action, after every write (through the account refresh that nearly every write already
      does) and on window focus and route change.
- [x] Mock bindings `frontend/src/mocks/sync.ts` (in-memory folder with a test hook to set the
      remote and local state) mirror the validation codes; PT-BR messages and `errors.ts`
      translations for every code; Vitest for the state-to-chip helper.
- [x] Playwright on mock bindings (bundled Chromium): configure, each refusal message, the chip in
      every state, disable.

**Out of scope:** sending and receiving (S2, S3), the passphrase (S2, S5), watching the folder in the
background (the state is read on the events above).

**Dependencies:** M1-S3, M2-S4.

---

### M3-S2: Send (Enviar), with encryption

**As** the user, **I want** to send the current state of my livro to its sync folder, encrypted,
**so that** my other computer can receive it and the cloud provider sees nothing readable.

**Acceptance criteria**
- [ ] `filippo.io/age` added to `go.mod` at a pinned version, recorded in `technical-decisions.md`;
      passphrase (scrypt) recipient and identity only; no crypto of our own.
- [ ] `sync.Send` refuses before writing anything: `sync_not_configured`,
      `sync_folder_unavailable`, `sync_folder_other_ledger`, `sync_remote_changed` (folder file hash
      differs from `syncedRemoteHash`), `sync_both_changed`, `sync_remote_missing` unless the user
      confirmed (state `remote_missing`). In `in_sync` it returns `in_sync` and writes nothing.
- [ ] Steps, in order: `VACUUM INTO` snapshot to `<dataDir>/tmp/` with the ledger left open; read
      the snapshot's own `change_counter`; encrypt it, streaming, to
      `<folder>/<file>.<random>.partial` while hashing the ciphertext; flush and close; **re-hash the
      folder file right before the rename** and refuse with `sync_remote_changed` if it no longer
      matches; rename over `<file>`; remove the plaintext snapshot; store `syncedRemoteHash` (hash of
      the file written), `syncedChangeCounter` (the snapshot's counter) and `lastSyncAt`.
- [ ] Any failure removes this send's `.partial` and the plaintext snapshot and leaves the folder
      file and the stored state as they were. `.partial` files left by a crash are removed by the
      next send when their modified time is more than one hour old (cleanup only, never a state
      decision); younger ones are left alone.
- [ ] Minimal passphrase dialog (S5 completes it): asked on every send. First send of the livro to
      this folder: typed twice, 8 to 256 characters, with the loss statement "Sem a frase-senha, a
      cópia na pasta não pode ser aberta por ninguém, nem por você. O livro neste computador
      continua acessível." Later sends: typed once and checked against the current folder file's
      header before anything is written (`sync_passphrase_wrong`); with no folder file
      (`remote_missing`) it is typed twice as on the first send. The service receives it per
      call and keeps nothing.
- [ ] `SyncService.Send(passphrase, confirmMissing)`; "Enviar" on the sync screen (busy state,
      other sync actions disabled while it runs); toast "Livro enviado para a pasta"; translated
      failures.
- [ ] Go tests on two machines: first send into an empty folder (one file with the right name; it
      decrypts to the same accounts, transactions and `change_counter`); second send after a change;
      send with nothing changed writes nothing (same bytes); refused when the other machine sent
      after this one's last sync, with nothing written; the folder file changed between the first
      check and the rename (hook) → refused, folder holds the other machine's file; **interrupted
      send** (fault injected after the `.partial` is written and before the rename; and a crash
      leaving a `.partial`) → the previous folder file is intact and the other machine still
      receives it; old `.partial` cleaned, young one kept; folder removed mid-send → error, state
      unchanged; wrong passphrase on a later send → nothing written; a write landing after the
      snapshot leaves the state `local_changes` (the stored counter is the snapshot's);
      `remote_missing` sends only with the confirmation; the passphrase absent from the log file and
      `ledgers.json`.
- [ ] Mock bindings and Playwright: first send with the double entry and the mismatch message, the
      chip turning "Sincronizado", the `sync_remote_changed` refusal, the missing-file confirmation.

**Out of scope:** receiving (S3), remembering or changing the passphrase (S5), sending on close (S8).

**Dependencies:** M3-S1.

---

### M3-S3: Receive (Receber), verified, backup first

**As** the user, **I want** to replace my local livro with the version in the folder only after it
has been checked, **so that** I continue where I stopped on the other computer and a bad or
half-synced file never reaches my data.

**Acceptance criteria**
- [ ] `sync.Receive` returns `in_sync` (nothing to do) or `received`, or refuses with
      `sync_not_configured`, `sync_folder_unavailable`, `sync_folder_other_ledger`,
      `sync_remote_missing`, `sync_local_changes`, `sync_both_changed` (until S4 routes it to the
      choice).
- [ ] Verification on a local copy, before anything is replaced: copy the folder file to
      `<dataDir>/tmp/` while hashing it (what is verified is exactly what was hashed); decrypt the
      copy into `<dataDir>/tmp/`; an unparsable header, a failed payload authentication or an
      unexpected end of file → `sync_remote_incomplete`; no matching passphrase →
      `sync_passphrase_wrong`; `db.Inspect` → `sync_schema_too_new` (`found`, `supported`) or, for
      `not_a_ledger`, `sync_remote_corrupt`; a `ledger_id` other than the open ledger's →
      `sync_ledger_mismatch`; an older schema is migrated on the temp copy; integrity issues →
      `sync_remote_corrupt` (`count`). Any refusal leaves the local ledger and the stored hash and
      counter untouched and removes the temp files.
- [ ] Replace: `Session.Snapshot("before-pull")`; close the session; no `-wal`/`-shm` of the old file
      left; rename the verified copy over `ledgers/<ledger_id>.db`; reopen without asking the open
      password again in this session; a failure after the backup puts it back
      (`sync_replace_failed`). Then store the copy's hash, the received `change_counter` and
      `lastSyncAt`.
- [ ] If the received ledger's open password hash differs from the current one (set, changed or
      removed on the other computer), a notice says it applies from the next time the livro is
      opened.
- [ ] After a receive the state is `in_sync`, the services read the new database through the session
      holder, and the frontend reloads the current screen (event `ledger.replaced`).
- [ ] "Receber" on the sync screen; toast "Livro recebido da pasta. A versão anterior deste
      computador foi guardada como cópia de segurança."; "Tentar de novo" on
      `sync_remote_incomplete`.
- [ ] Go tests on two machines: A sends, B receives (same accounts, transactions, tags, payees and
      `change_counter`; B's `before-pull` backup exists; B is `in_sync`); nothing to receive; only
      local changed → refused; both changed → refused, nothing touched; **half-synced or truncated
      file** (zero bytes, header only, cut in the payload, one flipped byte) → `sync_remote_incomplete`
      with the stored hash unchanged, then the full file arrives and the receive succeeds; wrong
      passphrase; **schema newer than the app** (fixture with a higher version) refused before
      replacing; older schema migrated; **another ledger's file** renamed to this ledger's name →
      `sync_ledger_mismatch`; a valid age file that is not SQLite → `sync_remote_corrupt`; failure
      injected at the rename restores the local file; a stale `-wal` before the replace leaves only
      the received data; B's clock two days behind changes nothing (hash, not time); folder
      unreachable → refused; different open password → notice flag set.
- [ ] Mock bindings and Playwright: remote changed → receive → data on screen changes and the toast
      shows; incomplete → message, retry succeeds after the mock completes; wrong passphrase; schema
      too new; open password notice.

**Out of scope:** the both-changed choice (S4), receiving automatically (never: M3 has no automatic
sync).

**Dependencies:** M3-S2.

---

### M3-S4: State and the both-changed choice

**As** the user, when the livro changed here and in the folder since the last sync, **I want** to
choose which version stays, with the other one kept as a copy, **so that** nothing is merged or lost
silently.

**Acceptance criteria**
- [ ] In `both_changed`, "Enviar" and "Receber" open the choice screen (`#/sincronizacao/escolher`)
      instead of failing. It shows only what is cheap and certain: when the folder file was last
      modified, and how many changes were saved on this computer since the last sync
      (`change_counter - syncedChangeCounter`) or "Este computador ainda não sincronizou este livro
      com esta pasta" when never synced here. No transaction-level comparison. Text: "O FinancePlus
      não junta as duas versões."
- [ ] `sync.Choice` returns that information plus the folder file hash it was computed from; both
      choices take that hash and refuse with `sync_remote_changed_again` (back to the screen with
      fresh information) if the folder file changed meanwhile.
- [ ] "Manter a minha": confirmation naming the version set aside; the folder's current file is
      copied byte for byte to `backups/<ledger_id>/<stamp>-discarded-remote.fpl.age`
      (`Manager.StoreBackup`, no decryption needed, so it works even for a file that does not
      decrypt); then the S2 send runs against the hash from the screen.
- [ ] "Usar a da pasta": confirmation naming the version set aside; `Session.Snapshot("discarded-local")`
      (instead of `before-pull`), then the S3 receive with all its checks; a failed check leaves both
      sides untouched.
- [ ] "Cancelar" is always possible: nothing changes, the chip stays "Mudou nos dois lados", and the
      livro keeps working on this computer.
- [ ] Both confirmations say where the set-aside version is kept ("fica guardada nas cópias de
      segurança deste livro"). Keyboard reachable; works on narrow windows.
- [ ] Go tests on two machines: both change → the information is right (count and modified time);
      keep mine → the `discarded-remote` file equals the previous folder file's bytes, the folder now
      decrypts to A's data, A is `in_sync`, B then sees `remote_changed`; use the folder's → the
      `discarded-local` backup holds A's previous data, local equals the folder's, `in_sync`; the
      folder file changes between screen and choice → both choices refused, nothing changed;
      **never synced here with this ledger's file** → `both_changed` and each choice works; a folder
      file that never decrypts can still be replaced by "Manter a minha" and is kept as a backup.
- [ ] Mock bindings and Playwright: both choices with their confirmations, cancel, the race message.

**Out of scope:** merging, picking transactions from either side, a diff of the two versions.

**Dependencies:** M3-S2, M3-S3.

---

### M3-S5: Passphrase (remember, change, loss warning)

**As** the user, **I want** to choose whether this computer remembers the livro's frase-senha and to
change it, **so that** syncing is convenient without the frase-senha ever being stored in the open.

**Acceptance criteria**
- [ ] `zalando/go-keyring` added to `go.mod` at a pinned version, recorded in
      `technical-decisions.md`. `internal/config` keyring wrapper (service `FinancePlus`, account
      `sync:<ledger_id>`): remember, recall, forget; one entry per ledger per machine; nothing stored
      anywhere else.
- [ ] The passphrase dialog gains "Lembrar neste computador" (off by default), stored only after the
      passphrase worked (a send or a receive succeeded with it). A remembered passphrase is used
      without asking.
- [ ] A remembered passphrase that fails with `sync_passphrase_wrong` makes the dialog ask again with
      "A frase-senha pode ter sido trocada no outro computador. Digite a frase-senha atual."; the
      entry is replaced only after a successful decryption with the new one.
- [ ] Keyring unavailable (`keyring_unavailable`): the option is disabled with "Este computador não
      oferece um cofre de senhas; a frase-senha será pedida a cada vez." Sync still works.
- [ ] "Trocar a frase-senha" on the sync screen: the current one (checked against the folder file),
      the new one twice (8 to 256 characters), then a send with the new one as part of the same flow
      (even with no local change), so nothing has to hold the new passphrase until later. Allowed in
      `in_sync` and `local_changes`; in other states refused with that state's code. The remembered
      entry follows only after the send succeeds. The other computer finds out on its next receive
      (previous criterion).
- [ ] The loss statement is shown on the first send, in the change dialog and on the sync screen.
- [ ] "Esquecer neste computador"; disabling sync and deleting the livro clear the entry.
- [ ] Go tests with `keyring.MockInit()` and `MockInitWithError`: remember / recall / forget; two
      ledgers never share or overwrite an entry; unavailable keyring; change on A, B with the old
      remembered one gets `sync_passphrase_wrong` and its entry is kept, with the new one receives and
      the entry is replaced; a change refused in `remote_changed`; the passphrase absent from the log,
      `ledgers.json`, the database and the sync folder.
- [ ] Mock bindings and Playwright: remember then send without a dialog, changed on the other
      computer, keyring unavailable text, change flow, forget.

**Out of scope:** recovering a lost frase-senha (impossible by design), key files.

**Dependencies:** M3-S2 (and M3-S3 for the changed-elsewhere path).

---

### M3-S6: Local backups and restore

**As** the user, **I want** to see the automatic copies of my livro on this computer and go back to
one, **so that** a wrong receive, choice or import can always be undone.

**Acceptance criteria**
- [ ] Backup kinds, each with its own window of the newest **30**: `before-undo` (exists),
      `before-pull`, `discarded-local`, `discarded-remote` (`.fpl.age`, the folder file as it was),
      `before-restore`, `before-migration`. Pruning counts `.db` and `.fpl.age` files of a kind
      together. A deleted ledger's final backup is never pruned. Backups never live in a sync folder.
- [ ] `before-migration`: when `db.Inspect` reports a schema older than the app, `Session.Open`
      writes a `VACUUM INTO` copy from a connection that does not migrate, before `db.Open` migrates
      (today it migrates without one).
- [ ] The open livro's backups are listed newest first with the kind label, time (from the name)
      and size; for `.db`, a read-only `db.Inspect` adds the schema version, transaction count and
      latest transaction date; an unreadable file is listed as "não pôde ser lida" and cannot be
      restored (`backup_unreadable`).
- [ ] Restore: refuses another ledger's file (`backup_other_ledger`), a newer schema
      (`schema_too_new`) and a non-ledger (`not_a_ledger`); a `.fpl.age` backup asks for the
      frase-senha and is decrypted into `<dataDir>/tmp/`; otherwise writes `before-restore`, migrates
      and checks the copy in `<dataDir>/tmp/`, replaces as in S3, and sets `change_counter` to the
      previous local value + 1 (so sync sees a local change); the pre-restore file is put back on any
      failure; the backup file itself is never changed. A different open password gets the S3 notice.
- [ ] Configurações > "Cópias de segurança deste livro" with PT-BR labels ("Antes de desfazer uma
      importação", "Antes de receber da pasta", "Versão deste computador deixada de lado", "Versão
      da pasta deixada de lado", "Antes de restaurar", "Antes de atualizar o livro"), restore with a
      confirmation naming the date and saying the current state is kept as a copy first.
- [ ] Go tests: windows per kind independent, mixed extensions pruned together; `before-migration`
      only for an older schema; restore round trip (balances back); `.fpl.age` restore with the
      right and a wrong passphrase; refusals; failure injection puts the file back; after a restore
      on a synced ledger the state is `local_changes` (or `both_changed` if the folder changed).
- [ ] Mock bindings and Playwright: list, restore with confirmation, refusal message.

**Out of scope:** deleting or exporting backups from the app, backups while the app is closed, daily
backups.

**Dependencies:** M2-S5. Labels for kinds written by M3-S3 and M3-S4 show once those exist.

---

### M3-S7: Add an existing ledger from a sync folder

**As** the user on a second computer, **I want** to add a livro that already lives in a sync folder,
**so that** I can work on it here without recreating anything.

**Acceptance criteria**
- [ ] Ledger picker: "Adicionar de uma pasta de sincronização" → folder dialog → the folder must hold
      exactly one `<uuid>.fpl.age` (none: `sync_remote_missing`; several: `sync_folder_several_ledgers`)
      and pass the S1 folder rules → a UUID already registered here is refused
      (`sync_ledger_already_here`) with an offer to open that livro → passphrase (S5 dialog,
      "Lembrar neste computador" available) → the S3 verification into `<dataDir>/tmp/` (the
      `ledger_id` inside must equal the file name's) → moved to `ledgers/<ledger_id>.db` with the
      **same `ledger_id`** → registry entry with the sync block (folder, hash, received counter) →
      state `in_sync` → open (the open password asked if it has one).
- [ ] A name already used by another livro here gets " (2)" (names stay unique ignoring case).
- [ ] Nothing is left behind on failure (no ledger file, no registry entry, `<dataDir>/tmp/` empty).
- [ ] Go tests: A creates and sends, B adds (same ID and data, `in_sync`), then B changes and sends
      and A receives; adding twice refused; wrong passphrase; truncated file; newer schema; file
      name and inner `ledger_id` differ; several ledgers' files; name clash.
- [ ] Mock bindings and Playwright: add, wrong passphrase, already here.

**Dependencies:** M3-S3, M3-S5.

---

### M3-S8: Ask on close

**As** the user, **I want** the app to ask whether to send my changes when I close the livro,
switch to another or quit, **so that** I do not leave the other computer behind by forgetting to
send.

**Acceptance criteria**
- [ ] `sync.ShouldAskOnClose` is a pure decision (table-driven tests): ask only when sync is
      configured for the livro, "Perguntar ao fechar" is on and local changed
      (`change_counter != syncedChangeCounter`, so `local_changes`, `both_changed`, and a livro never
      sent here); never when sync is off, the folder is not configured or nothing changed. A folder
      problem does not suppress the question; it shows up as the send's error.
- [ ] Triggers: closing the livro, switching to another and quitting the app. Quitting: the Wails
      shell (`main.go`, thin) hands the window-close request to the frontend, which closes the
      window once the user has decided; a send in progress finishes before the app exits.
- [ ] Dialog "Enviar as alterações deste livro para a pasta antes de fechar?" with "Enviar",
      "Fechar sem enviar" and "Cancelar". Never silent; "Cancelar" leaves everything open.
- [ ] "Enviar" runs the normal S2 send: the passphrase dialog when not remembered, the S4 choice
      screen in `both_changed` (cancelling there cancels the close). If the send fails, the window
      stays open with the plain-language error and offers "Fechar mesmo assim" and "Cancelar".
- [ ] Opening a synced livro only shows its state; nothing is received or sent automatically.
- [ ] "Perguntar ao fechar" (S1 setting, on by default) turns the dialog off for that livro on this
      computer.
- [ ] Go tests: the decision table; a two-machine cycle through the services (A changes, close with
      send; B receives, changes, close with send; A receives) ends with both `in_sync`.
- [ ] Mock bindings and Playwright: close and switch with and without changes, cancel, send that
      fails then "Fechar mesmo assim", quit simulated through the mock close event, setting off.

**Out of scope:** sending automatically, in the background or on a timer; receiving on open.

**Dependencies:** M3-S2, M3-S4 (and M3-S5 for the remembered passphrase path).

---

### M3 definition of done

The user moves one real livro between two computers through their cloud folder at least once in each
direction (Enviar on one, Receber on the other), adds it on the second computer with S7, forces one
"Mudou nos dois lados" and resolves it by choice, sees the ask-on-close dialog after a change, and
restores one backup, with no change lost and nothing readable leaving the machine (the folder holds
only the encrypted file). Checked by the user locally in the real Wails window on both computers; the
automated coverage is the two-machine Go tests (normal send and receive, both changed, never-synced
cases, half-synced or truncated file, wrong passphrase, schema newer than the app, another ledger's
file, interrupted send, folder unreachable, refusal to send over a changed folder) and Playwright on
mock bindings.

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
- **M5-S4:** Spending by tag tree (chosen trees) with drill-down.
- **M5-S5:** Spending by tag across trees, with overlap notice.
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
| 22/10/2026 | **M2 re-scoped to OFX only and fully detailed (S1 to S9).** Source-specific importers (Nubank CSV, Mercado Pago, Santander) dropped from M2 and reopened only if real files need them; import flow split into pipeline (S3) and screen (S4); suggestions and rule-from-correction merged (S8); installment parsing moved to M4-S3. Anonymized Nubank account and card fixtures added in `testdata/importers/ofx/`; format findings recorded in `technical-decisions.md`. M1-S15 live-window check ticked (confirmed by the user). | Docs only; nothing implemented yet. M1-S1 still lacks the Linux build check. |
| 22/10/2026 | **M2-S1 import foundations done.** New `internal/importers` (`Importer` interface, registry with ordered `List` and `Detect`, `StatementLine`, `StatementInfo`, `Statement`, `NormalizeDescription`, `Fingerprint`, `Fingerprints` with the in-file occurrence index; fingerprint value pinned in a test). Migration `00003_import.sql`: `import_batches`, `import_lines` and `transactions.import_batch_id` (it did not exist yet, added here with `ON DELETE RESTRICT`). `internal/db/imports.go`: insert/list/get/find functions; writes take a `db.Tx` (a `*sql.Tx` only), so nothing is written outside a DB transaction by construction. Integrity check gained `orphan_import_batch` and `orphan_import_line`. | Verified: `go vet ./...` and `go test ./...` pass, including registry, fingerprint, constraints, rollback, integrity corruption cases and migration of a version-2 ledger with data. Not verified: no importer implementation yet (S2), so the registry is only exercised with stubs; no frontend touched. |
| 22/10/2026 | **M2-S2 OFX parser done.** `internal/importers/ofx` (stdlib tolerant scanner, registers `ofx`; `ofxgo` and `x/text` dropped, recorded in technical-decisions). Detect by first bytes with confidence; encodings, SGML/XML, bank and card statements, dates, centavos, verbatim memo, repeated FITIDs kept, vendor blocks ignored, six typed error codes with `tag`/`line`/`value`. `StatementInfo` gained `BankID`, `BranchID`, `AccountType`. | Verified: `go vet ./...` and `go test ./...` pass; table-driven tests on both Nubank samples (22 lines/total 647.40; 43 lines/total -1,483.90, 38 distinct FITIDs, balances, periods, first/last) plus synthetic cases (XML 2.x, cp1252 and latin1 bytes, CRLF, BOM, unclosed tags, no DTSTART, invalid amount/date, FITID repeats, UTF-16, multiple statements). Not verified: real exports from other banks (Mercado Pago, Santander); the importer is registered by import of the package, but nothing imports it yet (S3/S4 wire it in); no frontend. |
| 22/10/2026 | **M2-S3 import pipeline done (Go side).** `importers.Plan` / `Commit` (`internal/importers/pipeline.go`): statuses `new`, `duplicate`, `possible_duplicate`, `transfer_pair`; exact duplicates against the account's `created` import lines, by (`FITID`, date, amount) counted per occurrence in the file, or by fingerprint without a `FITID`; possible duplicates against posted transactions of the account not created by an import into it (same amount, ±3 days, closest first, each claimed once; forecasts ignored), skipped by default; transfer pairs by `FITID` and opposite amount in another account, linkable (the earlier transaction's Income/Expenses split moves to the target account, tags dropped). `Commit` re-plans inside one write transaction (`bookkeeping.WriteImport`, with `PostImported` and `LinkTransfer`), records every line with its outcome, sets `import_batch_id`, remembers the external account ID, and returns the balance check. Migration `00004` (`import_account_refs`, index on `import_lines.external_id`). `services.ImportService` (`Read`, `Plan`, `Commit`, file as bytes; blank import of the `ofx` package) registered in `main.go`. | Verified: `go vet ./...` and `go test ./...` pass; table-driven tests cover sample import and idempotent re-import, occurrence index with and without repeated `FITID`s, the overlapping-period golden test on both samples, possible duplicates (±3/4 days, sign, forecast, force in), transfer pairs (linked and not, and a payment already turned into a transfer), wrong-kind/closed/placeholder/non-real/missing targets, atomic rollback on a failing line, invalid decisions and stale plans; integrity check at the end of every test. Not done: frontend mock bindings and PT-BR messages for the `import_*` codes (moved to S4); not run in the app window. |
| 22/10/2026 | **M2-S4 import flow and review screen done.** Importar screen with tabs Importar / Histórico / Regras (the last two placeholders; the tab lives in `?aba=` so the toast can link to it; the flow stays mounted across tabs). Flow in `ImportFlow.svelte`: drop or native dialog (new `services.FileService.PickStatement`, the dialog itself injected from `main.go` so `services/` has no Wails import; the webview's HTML5 drop gives the bytes, `EnableFileDrop` stays off) → `ImportService.Read` → target account (suggested from the remembered ID, right-kind accounts first, other kinds behind a confirmation) → `Plan` → review (summary with counts per status as filters, in/out totals of what will be created, period, balance check as information, same-file note; table newest first with include checkbox, status badges `Nova` / `Duplicada` / `Possível duplicada` / `Pagamento já importado`, duplicates locked, "Vincular como transferência" on transfer pairs, row selection with total and register keyboard behavior, narrow layout as small cards via a container query) → `Commit` → register filtered to the batch (`RegisterQuery.ImportBatchID`, `?importacao=`), toast with a link to the history. `errors.ts` translates all `import_*`, `importer_*`, `ofx_*` and `file_*` codes (PT-BR messages; params such as tag, line and value shown). Mock bindings: `ImportService` (OFX reader plus the S3 rules, in `mocks/imports.ts`) and `FileService` (reads `window.__mockPickedFile`). Pure helpers in `lib/importing.ts`. Wails bindings are generated, not committed (`frontend/bindings/` is git-ignored): `task check` runs `wails3 generate bindings`. | Verified: `task check`, `task test` (167 Vitest tests, new ones for `importing.ts`, the import errors and the batch register link), `task e2e` (63 Playwright tests on bundled Chromium, 10 new in `import.spec.ts`: account sample, same file again (all duplicates, locked), card sample with the payment linked as a transfer and not linked, possible duplicate forced in, row selection and bulk actions, cancel, native-dialog path, unreadable and broken files with the offending tag and value, no account of the right kind, 960x600 / 640 / 1024 / 1440 without sideways overflow), `go vet ./...`, `go test ./...` (new `files_test.go` and a register-by-batch check), and the screen checked visually in the browser on the mock bindings at 960x600, 1440x800 and 640x800. Not verified: the native file dialog and the real WebView2 drag and drop inside the Wails window (only the mock hook and synthetic drop events), and the screen against the real Go service in a running app. Not done by design: undo and history (S5), payees from the description (S6), rules (S7). |
| 22/10/2026 | **M2-S5 import history and undo done.** Migration `00005_import_undo.sql`: `import_batches.undone_at`, `import_line_links` (moved split and its previous account) and `import_line_link_tags` (its previous tags), written by `importers.Commit` when a line is linked (`ImportWriter.LinkTransfer` now returns the pre-link state). `bookkeeping.PreviewUndo` / `CheckUndo` / `UndoImport` (`internal/bookkeeping/import_undo.go`): one write transaction that deletes the batch's transactions, reverts its transfer links (account and tags back, reconcile state reset), clears the lines' transaction links, marks the batch undone and bumps `change_counter` once, with the integrity check before commit; refusals `import_batch_not_found`, `import_batch_already_undone`, `import_undo_linked_later`, `import_undo_reconciled`, `import_undo_needs_confirmation` (counts edited / categorized / transferred / link_changed), `import_undo_integrity`. Dedup queries, transfer-pair lookup, manual candidates and the same-file note ignore undone batches; new integrity issue `undone_import_transaction`. `ledgers.Session.Snapshot(kind)` (VACUUM INTO into the backups folder, rolling window of 30 per kind). `ImportService.History` / `Batch` / `UndoPreview` / `Undo` (refusals checked, then snapshot, then undo). Frontend: Histórico tab (`ImportHistory.svelte`: list, batch detail with line outcomes and register links) and `ImportUndoDialog.svelte` (what is deleted and reverted, blocked reasons with a link to the later import, changed-entries list with an "Entendi" checkbox, the payees/tags/rules note); mock bindings mirror the rules; `errors.ts` translates the new codes; the import toast opens the new batch. | Verified: `go vet ./...`, `go test -count=1 ./...` (new `internal/importers/undo_test.go`: balances and counter restored, once only, missing batch, re-import after undo, reconciled refusal with no write, warnings and confirmation, link revert with and without a recorded link, later-link refusal, changed and reconciled links; `services/import_history_test.go` with the snapshot file and no snapshot on refusal; `ledgers/snapshot_test.go` rolling window; integrity case), `task check`, `task test` (Vitest 172), `task e2e` (69 Playwright tests, 6 new in `import-history.spec.ts`; the import e2e helpers moved to `e2e/helpers.ts`), and the tab looked at in the browser on mock bindings (list, batch, dialog, undone state at 800x600). Not verified: undo against the real Go service in a running Wails window, and restoring from the snapshot (restore is M3-S7). "Edited" is a field comparison with the line, so when S6/S7 set payees or categories during the import the comparison must account for them. |
| 22/10/2026 | **M2-S6 payees from the raw description done.** Migration `00006_payee_aliases.sql` (`payee_aliases`, `import_lines.assigned_payee_id`). `internal/importers`: `CleanDescription` (data table of regexes, masked document only), `ResolveAlias` (deterministic overlap order), a payee proposal on every `PlannedLine`, `PayeeChoices` / `WithPayees` for `Commit` (variadic option, existing callers unchanged; `Remember` saves an `equals` alias on the cleaned name, or repoints the existing one). `bookkeeping`: `MatchKey`, alias CRUD, `ImportWriter.ResolvePayee` / `RememberAlias`, payee delete/merge now handle aliases and the assigned-payee records; **`planUndo` now compares the transaction's payee with `import_lines.assigned_payee_id`, so a payee given by the import no longer counts as an edit** (the compatibility note from S5; S7 should record rule-assigned categories the same way). Services: `PayeeService.ListAliases` / `CreateAlias` / `UpdateAlias` / `DeleteAlias`, `ImportPlanLine.payee`, `ImportCommitRequest.payees`. Frontend: payee line with origin badge, `PayeeField` to change it and the remember checkbox in the review (`ImportFlow.svelte`, helpers in `importing.ts`); alias list and `PayeeAliasDialog.svelte` in Favorecidos; mock bindings port the cleaning and alias rules (`mocks/payeeCleaning.ts`); `errors.ts` translates the `payee_alias_*` codes. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new: `internal/importers/payees_test.go` with the cleaning table, shuffled alias overlaps, proposals on both Nubank fixtures, commit with and without remember, alias repoint, out-of-range choice, undo preview after payees assigned / changed / removed / merged; `bookkeeping/payee_aliases_test.go`; `services` end-to-end), `task check`, `task test` (Vitest), `task e2e` (73 Playwright tests, 4 new in `payee-aliases.spec.ts`: proposals on both samples, create / reuse / edit / delete an alias from the review and Favorecidos, no remember, empty payee), and the review looked at in the browser on mock bindings (1100x900). Not verified: the cleaning rules against real Nubank exports beyond the two synthetic samples, other banks' wordings, and the flow in a running Wails window. Open: the payee column makes review rows taller (about 3 lines), which is fine for 43 lines but a compact mode may be wanted for long statements. |
| 22/10/2026 | **M2-S7 categorization rules engine and rules screen done.** Migration `00007` (`categorization_rules`, `categorization_rule_tags`, `import_line_tags`; tag/payee/account references without foreign keys so deletions leave rules broken). New pure package `internal/categorize` (`Matches`, `Evaluate`, `Problems`, `MayContinue`). `internal/bookkeeping/rules.go`: rule CRUD with typed `rule_*` errors, `MoveRule` / `DuplicateRule` / `SetRuleEnabled` (priorities kept 1..N), `PreviewRule`, `PreviewApplyRules` / `ApplyRules` (one write transaction), `ImportWriter.PostImported` writes the line's tags on the counterpart split; `planUndo` compares the transaction's tags with `import_line_tags`. `importers.Plan` proposes tags and a rule payee per line, `Commit` takes `WithTags`; `importers.RuleTexts` gives the cleaned name to the rules. `services.RuleService` (List, Create, Update, Duplicate, Delete, SetEnabled, Move, Preview, PreviewApply, ApplyToUncategorized), registered in `main.go`; `ImportPlanLine.rules`, `ImportCommitRequest.tags`, payee source `rule`. Frontend: Regras tab (`Rules.svelte`, `RuleDialog.svelte` with live preview, `RulesApplyDialog.svelte`), tags per line in the review (`ImportFlow.svelte`), helpers `lib/rules.ts` and in `lib/importing.ts`, mock bindings (`mocks/rules.ts`, wired into the mock ledger and imports), `errors.ts` translations for the `rule_*` codes. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new `internal/categorize/categorize_test.go`: matching table with case/accent folding, priority and ties, first match, continue, exclusive conflicts with shuffled rules, broken rules, determinism; `bookkeeping/rules_test.go`: validation codes, ordering/duplicate/delete, broken after deleting tag/payee/account, preview, apply with change counter once and integrity; `importers/rules_test.go`: proposals on the Nubank account sample, rule payee, commit with tags and undo not warning until tags change, invalid tags refused with nothing written; `services/rules_test.go`), `task check`, `task test` (Vitest 185), `task e2e` (77 Playwright tests, 4 new in `rules.spec.ts`: create and review proposal with an edit, reorder by buttons and Alt+arrows / disable / duplicate / delete / edit, preview and apply to uncategorized, broken rule after deleting its tag), and the Regras tab and rule dialog looked at in the browser on mock bindings (1024x768). Not verified: the flow against the real Go service in a running Wails window; rules are evaluated at plan time with the proposed payee, so changing a line's payee in the review does not re-run the rules (open point for S8); the counterpart-account action of the original sketch is not built. |
| 22/10/2026 | **M2-S8 history suggestions and rule from correction done.** Migration `00008_import_suggestions.sql` (`import_lines.suggested_tag_id`, `suggestion_source`, `suggestion_confidence`). `internal/categorize/suggest.go`: `Suggester` (rules, then the payee's history, then token similarity of the cleaned name, frequency-weighted), `Tokens`, `SuggestionText`, explicit thresholds; `internal/categorize/synth` (deterministic synthetic history and lines, invented names only). `db.ListCategoryHistory`, `bookkeeping.LoadCategorizer`; `importers.Plan` gives each line a `Suggestion`, `Commit` records it for the payee the line really got, `importers.CategorizeLine`. Services: `ImportPlanLine.suggestion` / `cleanedName`, `ImportService.SuggestLine`. Frontend: high suggestions pre-filled with the badge "Sugerida", low ones offered with "Usar", a payee change re-runs rules and history for the line, the rule offer after a correction ("Criar regra" opens `RuleDialog` with the new `initial` form; "Agora não" stops it for that description), helpers in `lib/importing.ts`, mock port `mocks/suggestions.ts` wired into the mock imports. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new `categorize/suggest_test.go`: tokens, source order, payee thresholds 1/2/3 and 80%, ties by recency, case and accent folding, lookalikes low, common tokens, Category group only, cleaned names, determinism; `importers/suggestions_test.go`: source order on the card sample, suggestions recorded with the final payee, accepted suggestions do not make the undo warn, deleting the tag clears them, `CategorizeLine` follows the payee; `services/suggestions_test.go`), benchmarks run by hand (`BenchmarkPlanSuggestions` about 0.27 s for 500 lines over 50 000 transactions, `BenchmarkSuggest500Over50k` about 0.1 s), `task check`, `task test` (Vitest 192, new helper and mock-parity tests), `task e2e` (78 Playwright tests, new `e2e/suggestions.spec.ts`: offer dismissed and not repeated, high pre-filled, low accepted, rule created from the prefilled dialog, payee change re-suggests), and the review and rule dialog looked at in the browser on mock bindings (1100x900). Not verified: suggestion quality on real statements (only synthetic history), and the flow in a running Wails window against the Go service. Open: the offer names one category, so a rule with other tags must be edited in the dialog (the open point about the review not being re-planned after a rule is created from it was closed on 23/10/2026, see the later row). |
| 22/10/2026 | **M2-S9 "To review" list done; with it all nine M2 stories (S1 to S9) are built.** `db.ListToReview` / `ListToReviewIDs` (one row per posted transaction with an uncategorized Income/Expenses part; filters account, import batch, period; recorded suggestion joined from `import_lines`), `bookkeeping.ReviewList` (recorded low suggestion, else live rules and history), `ReviewCount` (now also `UncategorizedCount`, so Início, the list and the register filter agree), `SetCategories` (one write transaction, uncategorized parts only, all-or-none validation). `services.ReviewService` (List, SelectAll, Count, SetCategory, SetCategories), registered in `main.go`; no migration. Frontend: the **A revisar** tab of Importar (`Review.svelte`, helpers `lib/review.ts`, tab count in `lib/review.svelte.ts`), the rule prompt extracted to `RuleOffer.svelte` and shared with `ImportFlow.svelte`, the "Revisar agora" link on the Início card, mock bindings (`mocks/review.ts`, plus `recorded` / `suggestFor` from the import mock). No new error codes (the batch and tag ones already translate). | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new `bookkeeping/review_test.go`, `services/review_test.go`), `task check` (0 errors), `task test` (Vitest 199, new `lib/review.test.ts`), `task e2e` (81 on bundled Chromium, new `e2e/review.spec.ts`), and the list and the Início card looked at in the browser on mock bindings (wide and 700 px). Not verified: no live Wails window, no real statements; the list over a very large uncategorized history was not benchmarked (the page query is paged and indexed on the transaction, the live suggestions load the history once per page). **M2 definition of done still needs the user's check with a month of real Nubank statements, locally.** |
| 22/10/2026 | **M2-S10 transfers between my own accounts in the import review done (requested addition).** Migration `00009` (`import_lines.assigned_counterpart_account_id`, `ON DELETE SET NULL`). `bookkeeping.ImportedLine.CounterpartAccountID` / `CheckCounterpart` and six `import_counterpart_*` errors; `importers.CounterpartChoices` / `WithCounterparts` (two-split transfer in the same write transaction, no payee, no tags, no suggestion, recorded on the line); undo compares with the recorded account; `ImportCommitRequest.counterparts` (`{index, accountId}`). Review: "Transferência de/para outra conta" per line, picker "Veio de" / "Foi para" with the transfer form's accounts, payee/tags/remember/suggestion/rule offer hidden and not sent while chosen, summary line; mock bindings, `errors.ts`, PT-BR messages. Synthetic fixture `testdata/importers/ofx/other-bank-account.ofx`. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...`, `task check`, `task test`, `task e2e` (83 tests) pass; the review line looked at in a browser on mock bindings (960+ wide and 375 wide). The other bank's side is recognized by the existing possible-duplicate rule (no S3 change). Not verified: the Wails app with real statements; the reverse order (other bank imported first) is a documented gap; the rule/alias follow-up is not built. |
| 23/10/2026 | **M2-S11 tags only, one per tree: backend and docs done (requested change).** Migration `00010_tags_only.sql` (`NO TRANSACTION`, foreign keys off around an explicit transaction to rebuild `tags` and `split_tags`; drops `tag_groups`, the group columns and `categorization_rules.category_tag_id`; minimum clean-up of names and same-tree pairs). `bookkeeping`: `checkTagSet` / `tag_same_tree` on every tag write path, `MoveTag` refuses cross-tree conflicts (`tag_move_conflicts`), integrity issue `split_tags_same_tree`, `SetTags` replaces `SetCategories` (`review_no_tags`), `Untagged`/`UntaggedCount`, batch edit without category (`batch_tag_same_tree`), rules as tag lists (`rule_tag_same_tree`), undo count `retagged`; `categorize`: `TagFact{RootID}`, earlier tag of a tree wins, `Suggestion.TagID` over a per-split history (`db.ListTagHistory`); services renamed per *Tags* in `technical-decisions.md`; AGENTS.md domain rules and `project.md` concepts rewritten. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` all pass, including the new tests (one-per-tree refusals on entries, splits, batch, import commit, rules save/apply and review; siblings and cousins; move conflicts; integrity; multi-tag suggestions; migration from a version-9 ledger with groups and conflicting splits, ids and sequence kept, foreign keys back on). Not done here: the frontend (bindings, screens, mocks, i18n, E2E) is stale until the follow-up; `task check`, Vitest and Playwright were not run. Not verified with a real ledger (none in use). |
| 23/10/2026 | **M2-S11 frontend done (requested change); the story is complete.** Bindings regenerated (`task check`); `lib/tags.ts` (`rootId` helpers: `treeConflict`, `addToSelection`, `swapInSelection`, `firstTreeClash`), `tagState.tree`; `TagPicker` rewritten for one tree with the one-tag-per-tree block and hint; Tags screen as one tree (`TagGroupDialog` removed); QuickEntry, details/split editor, batch edit (add/remove tags only), register ("Tags" column, "Só sem tags", `?sem-tags=1`), Início card, review list ("Adicionar tags", `SetTags`/`SetTagsEach`), rules (tags only), import review (single suggested tag, offer with the chosen tags), undo count `retagged`; `lib/errors.ts` and `pt-BR.json` (no "categoria" left; group and exclusive messages removed). Mock bindings rewritten: tree rule like Go (`tag_same_tree`, `tag_move_conflicts`, `batch_tag_same_tree`, `rule_tag_same_tree`, `review_no_tags`), untagged semantics, rules where the earlier tag of a tree wins, suggestions over a multi-tag history counting a transaction once in the totals. Tests: Vitest for the tree helpers, rules, batch, importing, register, splits, errors and the suggester; Playwright specs updated (tags, tags-edit, splits, batch, home, review, rules, suggestions) with new cases: second tag of a tree blocked in the picker, trees combine, a transaction with several tags shows all of them, batch swap by remove plus add, move conflict, review row with several tags. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...`, `task check` (0 errors, 0 warnings), `task test`, `task e2e` all pass; looked at the Tags screen, the quick-entry tags field, the review line and the A revisar list in the browser on mock bindings. Not verified: the real app (Wails window) with real bindings; no merge-tags operation exists (not in the service contract). |
| 23/10/2026 | **Mercado Pago sources analysed; M2-S12 and M2-S13 added (requested addition).** Real files from the user (account statement in CSV, XLSX and PDF; credit card invoice in PDF) were inspected locally: Mercado Pago has no OFX, so two source-specific importers were scoped (account statement CSV, card invoice PDF) with acceptance criteria, the integrity-check policy (a broken balance chain or invoice total blocks the import with a typed error), the PDF library spike and the payment-pair test. Format findings recorded in `technical-decisions.md` (*Mercado Pago sources*, with a changelog row); M2 scope paragraph, dependency order and definition of done updated. | Docs only; nothing implemented. Verified: only the formats described, from one account statement and one invoice (no Pix received, bill or card payments, refunds, transfers or amounts of 1,000 or more in the statement; no invoice with international charges or installments checked). The real files stay in `local/samples/` and none of their values are in the repository. |
| 23/10/2026 | **M2-S12 done (Mercado Pago account statement CSV importer).** New `mercadopago` importer with header detection, the three integrity checks (blocking, typed errors naming the line), S6 cleaning entries, synthetic fixture, mock bindings, PT-BR messages and E2E; see the story's *As built*. | Verified: `gofmt`, `go vet`, `go test ./...`, `task check`, `task test` and `task e2e` pass. The parser was also run **locally only** against a real export in `local/samples/` (detected, parsed, all three checks passed; nothing from it was copied anywhere). Not verified: Pix received, refund and card-payment wordings, amounts of 1,000 or more and CRLF in a real file (presumed, covered by synthetic tests only); the app was not run in the real Wails shell. |
| 23/10/2026 | **M2-S13 backend done (Mercado Pago card invoice PDF importer); frontend open.** Spike chose `github.com/ledongthuc/pdf` (recorded with the rejected candidates); new `mercadopago-card` importer (row rebuilding by position, year inference, direction rules, charges as lines or summary-only, four blocking integrity checks, typed errors), `StatementInfo.cardInvoice` in the service, transfer pairs extended to own-money lines without a common `FITID`, S6 card-invoice entries, generated synthetic PDF fixtures; see the story's *As built, backend*. | Verified: `gofmt -l .` empty, `go vet ./...` and `go test -count=1 ./...` pass. The parser was also run **locally only** against the real invoice in `local/samples/` (detected with 95, parsed, every integrity check passed, all movements read and the card digits found; nothing from it was copied anywhere, the throwaway test was deleted). Not verified: invoices with non-zero charges, international purchases, refunds, several cards or a year boundary in a real file (synthetic only); the payment pair against a real bank-side file; frontend, mocks, PT-BR messages and E2E not done (next step); `task check`/`task e2e` not run. |
| 23/10/2026 | **M2-S13 frontend done (Mercado Pago card invoice PDF importer, mocks, E2E); story complete.** PT-BR messages and translators for the six card codes, `*.pdf` in the file picker pattern and drop texts, the invoice summary block and the informative summary-only charges note in the review, mock bindings reading the synthetic invoice with the own-money payment pairing and the ported cleaning rows, and the E2E spec; see *As built, frontend, mocks and E2E*. | Verified: `task check` (0 errors, 0 warnings), `task test` (208 Vitest tests), `task e2e` (94 tests on Playwright's bundled Chromium, 4 new), `gofmt`, `go vet`, `go test`; the review screen with an invoice was looked at once in the browser on the mock bindings. Not verified: the real Wails window with a real PDF and the native file dialog (the filter now includes `*.pdf`); the mock emulates only the summary integrity check and the file-level errors (the Go tests cover all four checks); layouts other than the synthetic invoice. |
| 23/10/2026 | **Rule created from the import review now reaches the other lines of the same review (M2-S8 follow-up).** Root cause: the review kept the plan's per-line proposals and nothing re-ran the rules after `RuleService.Create`, so a new rule only counted from the next `Plan`. Fix: `importers.CategorizeLines` and `ImportService.SuggestLines` (rules and history loaded once; answers per line with the tags, the suggestion and the payee a rule sets); `RuleDialog` `onsaved` in `ImportFlow.svelte` calls `linesToReevaluate` (which lines to send) and `applyReevaluation` (merge) from `lib/importing.ts`. Rules: only lines that will be created as ordinary entries (not duplicates, left out, linked or transfers) and are not the source line; tags still equal to the automatic proposal (none, a history suggestion, an older rule) are replaced by the new proposal (a rule's tag replaces an automatic one of the same tree; tags the user chose never change, and a user choice equal to the proposal counts as automatic); a payee the user did not change takes the payee a rule sets, one the user chose stays (decided per field, so a line with an edited payee but automatic tags still gets the tags); eligibility is checked again when the answer arrives. Feedback: a success toast "Regra aplicada em N outras linhas desta importação" (singular/plural), nothing extra when no other line changed (the "Regra criada" toast stands); the offer stays dismissed for the same description. "A revisar" (`Review.svelte`): its rows' suggestions are computed live from rules and history on every list read, so the dialog's `onsaved` now reloads the list and rows pick up the new rule as a suggestion; the rule tags nothing there by itself. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...` (new `services/suggest_lines_test.go`: order and indexes, no rule then rule, tags, suggestion source, rule payee with name, non-matching line, same answer as `SuggestLine`, empty request, no ledger), `task check` (0 errors, 0 warnings), `task test` (Vitest 216: 9 new cases for which lines are sent, precedence, tree replacement, chosen tags kept, payee rule, stale state, no match), `task e2e` (97 Playwright tests, new `rule-reevaluate.spec.ts`: account sample, edited line untouched and count toast, plural count and no repeated offer, no toast without matches). Not verified: the real Wails window against the Go service; the flow was not looked at by eye in the browser pane beyond the E2E run; "A revisar" has no new E2E (reload on `onsaved` only). Open: the rules see the payee a line has when the rule is saved, not the one a rule payee will give it (a payee-condition rule may match only after the payee is applied). |
| 23/10/2026 | **Page no longer scrolls out of the window (layout bug).** Root cause: visually hidden `.fp-sr` elements (`position: absolute`, no positioned ancestor) inside the scrolling `<main>` anchored to the viewport, so a long review (the card invoice) made the whole document scrollable (measured on the mock bindings: `documentElement.scrollHeight` 712 vs `clientHeight` 600 at 960x600, 946 vs 800 at 640x800 at 1.5x; `window.scrollBy` moved the page; no horizontal document overflow reproduced in Chromium). Fix: `html`/`body` are `overflow: hidden` + `overscroll-behavior: none`, `.shell` is `height: 100%` + `overflow: hidden`, `main` is `position: relative` + `overscroll-behavior: contain`. New `e2e/layout.spec.ts` (five window sizes/scale factors 1280x720@1, 1600x900@1.25, 1920x1080@1.5, 960x600@1, 640x800@1.5): no document/body scroll, `<main>` has no horizontal overflow, `window.scrollBy` is a no-op, the review action stays inside the window, on Início, Contas, Favorecidos, Importar (empty, review, Histórico, Regras) and the Register. Verified: the new E2E fails without the fix at the small sizes and passes with it, plus the full suites. **Not verified:** the real Wails WebView2 window and a touchpad (rubber-band/overscroll was only reasoned from the CSS, not exercised). |
| 23/10/2026 | **Tag field: create a tag inside a tree (requested change).** `TagPicker` offers "Criar dentro de uma tag…" (parent step with search and paths, any depth) and typed paths (`Casa > Mercado`, missing segments created), with an explicit swap confirmation when the split already has a tag of the target tree; wording in PT-BR, notice after the swap; `lib/tags.ts` pure helpers; messages `tag_picker_*`. Used everywhere the field allows creating (quick entry and edit, details, batch edit, review list, rule dialog, import review lines). | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...`, `task check` (0 errors, 0 warnings), `task test` (new Vitest cases for path parsing, path planning, swap decision), `task e2e` (new `tags-create-inside.spec.ts`: import review line, register edit with swap and Voltar, typed paths, top-level creation, keyboard-only flow; existing specs unchanged); looked at the list and confirmation in the browser on mock bindings. Not verified: the real Wails window with real bindings; the picker on narrow widths beyond the existing layout. |
| 23/10/2026 | M2-S14 added and done (requested addition): set or adjust an account's opening balance from Contas, the register header and a quiet register note; `bookkeeping.SetOpeningBalance`/`GetOpeningBalance` and `AccountService` methods over the creation model; opening balances no longer offered as possible duplicates of statement lines. | Verified: `go test ./...` (lifecycle, signs, refusals, cleared mark, not income/expense, balance on date, import comparison, undo, duplicates), Vitest (`lib/opening.ts`, errors), Playwright on mock bindings (`e2e/opening-balance.spec.ts`), `task check`; dialog looked at in Chromium on mock bindings. Not verified: the real Wails window. |
| 23/10/2026 | M2-S14 extended (requested addition): the opening balance accepts negative values (overdrawn account, card or loan credit) when creating and when adjusting; first built with a signed `MoneyInput` (superseded by the next row). | Verified: `go test ./...` (new negative tests for asset, investment, card, loan; import comparison), `go vet`, `gofmt`, Vitest, `task check` (0 errors, 0 warnings), Playwright on mock bindings (`e2e/opening-balance-negative.spec.ts` plus the whole suite); dialog looked at in Chromium on mock bindings. Not verified: the real Wails window. |
| 23/10/2026 | M2-S14 negative opening balance reworked (user decision): no minus typing; an explicit direction choice ("Com saldo"/"No vermelho", "Devendo"/"Com crédito a meu favor") in both dialogs, `MoneyInput` back to digits-only, `toNatural`/`fromNatural` helpers; service contract and Go tests unchanged. | Verified: `gofmt -l .` empty, `go vet ./...`, `go test -count=1 ./...`, `task check` (0 errors, 0 warnings), `task test`, `task e2e` (rewritten `opening-balance-negative.spec.ts` plus the whole suite); adjust dialog looked at in Chromium on mock bindings. Not verified: the real Wails window; narrow widths beyond the existing layout. |
| 23/10/2026 | M2-S14 negative opening balance made visible (requested UX change): "No vermelho" / "Com crédito a meu favor" show the amount field in the negative tone with a `−R$` prefix and a hidden PT-BR description, the selected option and the preview amounts in the negative color; presentation only, input stays digits-only. | Verified: `gofmt -l .` empty, `go vet`, `go test -count=1 ./...`, `task check` (0 errors, 0 warnings), `task test` (Vitest, incl. `previewParts`), `task e2e` (new test: tone hook, prefix, description, reset on Com saldo / cleared amount, light and dark, card variant, no console errors), screenshots of create/adjust/card in both themes reviewed. Not verified: a real Wails window. |
| 23/10/2026 | **Import screen: accepted types and a details list (requested UX change):** the Importar drop zone says only `Formatos aceitos: OFX, QFX, CSV e PDF.` and a "Ver detalhes" button opens the list of every supported source (OFX for Nubank and other banks, Mercado Pago account statement CSV, Mercado Pago card invoice PDF) with file types, the account kind each imports and a tip. Both come from `ImportService.Sources()`. Verified: Go tests (registry normalization and order, service lists the three sources), Vitest on the format helpers, Playwright on mock bindings (zone text, details content, Esc and keyboard, focus returns), screenshots in light and dark. Not verified: the real Wails window and the native file dialog filter. |
| 23/10/2026 | **M2 verified by the user; definition of done met.** The user tested the imports with real data locally and reported they work. | Docs only. The user did not say which sources were exercised, so no per-importer claim is recorded. Real files stay in the git-ignored `local/samples/`; no real data entered the repository. Not claimed: the M1-S1 Linux build check (still open) or any flow beyond what the user reported. |
| 23/10/2026 | **M3 (Sync) detailed:** goal, scope, dependency order, shared rules (UI words, machine-local sync state, what "changed" means, decision table, invariants, two-machine test harness), stories S1 to S9 with acceptance criteria and a definition of done. S9 (add from a sync folder) kept from the outline because a second machine needs it; S2 carries a minimal passphrase dialog because sending cannot encrypt without one. Open questions SQ1 to SQ9 added to `project.md`; affected criteria marked *pending SQn*. Sync mechanics refined in `technical-decisions.md` (changelog row). | Docs only; nothing implemented. |
| 24/10/2026 | **M3 simplified (user decision):** sync is two user-triggered actions, Receber and Enviar, over one encrypted file `<ledger_id>.fpl.age` per ledger folder; no session lock (old S4 dropped), no manifest, no automatic sync, no merge. Stories rewritten as S1 settings and status, S2 send with encryption, S3 receive (verification, backup first, schema check), S4 state and the both-changed choice, S5 passphrase, S6 local backups and restore, S7 add from a sync folder, S8 ask on close (added by the user); order S1 → S2 → S3 → S4 → S5 → S7 → S8, S6 independent. Shared rules rewritten (decision table with edge states, per-machine state in `ledgers.json`, invariants, two-machine harness); definition of done updated. Open questions SQ1 to SQ9 resolved in `project.md`; `technical-decisions.md` *Sync* and *Backups* rewritten (changelog row). | Docs only; nothing implemented. |
| 24/10/2026 | **M3-S1 sync settings per ledger and status done.** `ledgers.Entry` gains the optional `sync` block (`folder`, `askOnClose`, `syncedRemoteHash`, `syncedChangeCounter`, `lastSyncAt`) with `Manager.SyncOf` / `SetSync` / `UpdateSync` / `SyncFolders` and `Session.ChangeCounter`; a registry without the block loads unchanged and rename keeps it. New `internal/sync` (no Wails imports): `FileName`, `Syncer.ValidateFolder` (unavailable, inside the data folder or containing it, used by another ledger with `ledger_name`, another ledger's file, several ledgers' files, not writable by probe file), `Configure` (a new folder starts with no sync history, the same folder keeps it), `Disable` (never touches the folder), `SetAskOnClose`, and `Status` (streams the folder file through SHA-256, decrypts nothing; every row of the state table; files not named `<uuid>.fpl.age` are ignored). `services.SyncService` (`Settings`, `Configure`, `Disable`, `SetAskOnClose`, `Status`) registered in `main.go`; `FileService.PickFolder` with the dialog injected like `PickStatement`. Screen `#/sincronizacao` (a route outside the sidebar list, so Ctrl+1..8 are unchanged) and the `SyncChip` under the ledger name in the sidebar (text in the full form, icon with the text as its name in the rail), refreshed on open, after sync actions, after account refreshes, on window focus and on route change. PT-BR messages and `errors.ts` translations for the seven `sync_*` folder codes (the other codes come with their stories). Mock `frontend/src/mocks/sync.ts` (folder names pick the outcome; `window.__mockSync.set` and `window.__mockPickedFolder` are the test hooks). | Verified: `go vet`, `go test ./...` (new: `internal/sync` table tests for every folder refusal and every state row, two machines with independent state, registry round trip; `services` test), `task check` (0 errors), Vitest (269, with the chip helper and the date-time formatter), Playwright on bundled Chromium (131, 13 new in `sync.spec.ts`). **Not verified:** the app in a real Wails window (native folder dialog, the window `focus` event) and a real cloud folder; the not-writable Go test is skipped on Windows (directory permission bits are not enforced there), so that branch was exercised on no platform in this run; the status is not yet refreshed by writes that do not refresh the accounts. |
