# M1: Ledger core

> Completed milestone, archived from [`backlog.md`](../backlog.md). One criterion is still open: the Linux build check of M1-S1.
> Story IDs (for example `M1-S3`) stay valid; the progress log lives in [`../progress-log.md`](../progress-log.md).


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

