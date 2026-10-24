# FinancePlus: Project Scope

> Project context document. Source of truth for product scope, concepts and phasing.
> Technology choices live in `docs/technical-decisions.md`.
> Last updated: 22/10/2026

## Vision

A personal finance desktop app with the rigor of double-entry bookkeeping (as in GnuCash)
and an interface that a non-accountant can use every day without thinking about debits and
credits. It runs locally, keeps the data on the user's machine, and can move its database
between machines through a cloud-synced folder (Google Drive Desktop or similar).

## Users and context

- **One developer; one or more people, each with their own ledgers.** The main case is the
  user plus a family member whose finances the user also manages (or who uses the app
  themselves, on the same machine or on their own through sync). No user accounts or roles:
  separation happens at ledger level.
- Used on more than one machine (Windows, Linux, macOS), **one machine at a time per ledger**.
- Initially private/personal. Opening the source later is possible, so avoid decisions that
  would make that hard (no committed secrets, no personal data in fixtures).

## Goals

1. Every transaction is balanced double-entry; balances and reports are always derivable
   from the splits.
2. Day-to-day entry and review are faster and clearer than in GnuCash.
3. Importing bank and credit card statements is the main input path, with deduplication and
   automatic tagging that improves with use.
4. Planning: monthly budgets, recurring transactions, credit card statements and installments,
   and a projected cash flow.
5. Visual insight through dashboards and charts.
6. Safe sync between machines through a cloud folder, with encryption and explicit handling of
   divergence.

## Non-goals (for now)

- Multi-currency UI (the data model stays ready for it; BRL only in the app).
- Investment tracking with securities, quantities and prices. Investments are plain asset
  accounts with contributions, withdrawals and manual balance adjustments.
- Direct bank integrations (Open Finance APIs, scraping). Input is files exported by the user.
- User accounts, roles or permissions; mobile app, web/server version.
- Anything crossing ledgers: transfers between ledgers, consolidated views, shared tags, rules
  or payees. Ledgers are **fully independent**.
- Real-time or concurrent multi-machine editing / automatic merge.
- Tax reports (IRPF) and business accounting.

## Core concepts

### Ledgers

- The app manages **several independent ledgers** (books). Each ledger has its own accounts,
  tags, rules, budgets, history and sync settings, stored in **its own database file**.
- On startup the app shows the **ledger picker** (last opened ledger preselected): open,
  create, rename, delete (with confirmation and a backup kept), or **add an existing ledger
  from a sync folder** (e.g. on a second machine, or the family member's machine).
- One ledger is open at a time; switching is a single control, the open ledger's button at the top
  of the sidebar (it shows the ledger's name). There is no second "switch ledger" item.
- **Optional open password** per ledger, for when another person uses the same machine. It is
  a **UI lock only**: it stops the ledger from being opened through the app, but the file on
  disk is not encrypted. The UI states this when the password is set. (Each person using their
  own OS account is the stronger protection and needs nothing from the app.)

### Double-entry model

- **Account tree** with five root types: **Assets**, **Liabilities**, **Income**, **Expenses**,
  **Equity**. Accounts can be nested and can be marked as *placeholder* (grouping only, no
  direct splits).
- **Accounts represent real things:** bank accounts, credit cards, wallets, investments,
  loans. They answer "where is the money / what do I owe".
- **Income and Expenses are counterpart accounts, not categories.** Every expense still has a
  double-entry counterpart, so the money that leaves a bank account goes to `Expenses`; every
  income comes from `Income`. By default these two roots receive splits directly. A **few
  subaccounts** are allowed when they represent something real (e.g. `Income:Salary Company X`,
  `Income:Rent apartment`), never as a category tree.
- **Tags do the classification, and there is nothing else** (no categories, no tag groups:
  M2-S11). They answer "what was it for". Tags are attached at **split level** and are central to
  the app:
  - **Tag trees:** tags can be nested (`food > groceries`, `food > restaurants`); each top-level
    tag starts a tree. Reports and budgets on a tag include its descendants.
  - **One tag per tree on a split:** a split carries any number of tags, but at most one of each
    tree (never `food` and `food > groceries`, nor `food > groceries` and `food > restaurants`).
    Tags of different trees combine freely (`trip-chile-2026` on top of `food > restaurants`).
    So totals inside one tree never count the same spending twice; a breakdown chart uses one tree
    (or a few trees, with the overlap made explicit).
  - The book starts with no tags; the user creates the trees.
  - **Untagged is allowed but flagged:** an expense/income split without any tag needs review: it
    is highlighted in the import review, in the to-review list, the register's "Sem tags" filter
    and the Home card.
  - **Filters combine tags and accounts** (e.g. `food > *` paid with the Santander card in
    the last 3 months), across registers, reports and budgets.
- A **transaction** has a date, description, optional payee and notes, and two or more
  **splits**. Each split moves an amount into or out of one account. The sum of a
  transaction's splits is always zero.
- Splits have a reconciliation state (not reconciled / cleared / reconciled), as in GnuCash.

### Starting chart of accounts

The book starts with **only the five root accounts**. The user builds the structure around
real things (bank accounts, cards, wallets, loans, income sources). What spending is for is
told with tags (see above).

When creating an account, the app asks **what it is** (checking account, savings, cash/wallet,
credit card, investment, loan, receivable, income source...) and **suggests
where it belongs** in the tree and which account type/subtype to use. Examples:

| User says it is... | Suggested location | Type |
|---|---|---|
| Checking account at Nubank | `Assets:Bank:Nubank` | Asset / bank |
| Credit card Santander | `Liabilities:Credit Cards:Santander` | Liability / credit_card |
| Cash wallet | `Assets:Cash:Wallet` | Asset / cash |
| CDB / investment fund | `Assets:Investments:<name>` | Asset / investment |
| Car loan | `Liabilities:Loans:<name>` | Liability / loan |
| Salary from an employer (optional) | `Income:Salary <employer>` | Income |
| Supermarket, restaurants, transport... | No account: a tag (`food > groceries`) | Tag |

Suggestions only propose; the user can place the account anywhere. Opening balances are
recorded against `Equity:Opening Balances` (created on demand) and can be set, changed or
removed later from the account (M2-S14).

### Simple UI over double entry

- Daily entry happens through simple forms: **Expense**, **Income**, **Transfer**, plus
  **Credit card purchase** (with optional installments). Every form uses the same mental
  model: **from** (where the money came from) → **to** (where it went), plus amount, date and
  description. Each form produces a balanced transaction behind the scenes (one debit split,
  one credit split), so the user never has to think about the sign of a split.
- The double-entry view (all splits, with debit/credit or signed amounts per account) is
  **hidden by default but always available** in the transaction details panel, where splits
  can also be edited (advanced mode: split a purchase into several `Expenses` splits with
  different tags, etc.).
- In the simple forms the **tags** field is a first-class field next to from → to; in an
  Expense form the "to" side defaults to `Expenses` and is hidden unless subaccounts exist.
- Amounts are shown with natural signs for each account type (an expense shows as a positive
  spend; a card balance shows as amount owed).

## Feature areas

### 1. Ledger core

- Account tree management (create, rename, move, hide, placeholder, close).
- Guided account creation with location suggestions (see above).
- Transaction entry via simple forms, transaction details with split view/edit.
- Account registers (list of transactions per account) with running balance, search and
  filters (date range, amount, text, tag, reconciliation state).
- **Multi-selection in registers:** the **total of the selected transactions** is shown, and
  a **batch edit** can change account, date, description and payee, and add or remove tags, on
  all selected transactions at once (essential after an import).
- Optional **time** on transactions, used only to order entries within the same day (filled
  automatically when the statement provides it).
- Reconciliation against a statement balance.
- Payees (normalized merchant/counterparty names).

### 2. Import and tagging

- Import statement files for bank accounts and credit cards. **M2 supports OFX only**, through
  one **generic OFX importer** (any bank that exports OFX). The reference format is the Nubank
  export (checking account and credit card). Source-specific importers (Nubank CSV, Mercado Pago,
  Santander) are not in M2; they are reconsidered after real use, if a bank's files need more
  than the generic importer gives.
- **Modular importers:** each source is a self-contained module behind a common interface
  (detect + parse into normalized statement lines). Adding a new bank should mean adding one
  module and its test fixtures, with no changes elsewhere.
- Import flow: choose file → source auto-detected (overridable) → choose target account →
  **review screen** with each line's proposed tags, payee, duplicate status and
  matches with scheduled/forecast entries → confirm.
- **Deduplication** across imports (overlapping statement periods are common).
- Every import is recorded as an **import batch** and can be undone as a whole.
- **Automatic tagging**, in this order:
  1. **Explicit rules** (e.g. description contains `UBER` → tags `transport > ride apps` and,
     optionally, `work`; payee "Uber"), editable, with priority.
  2. **Suggestions from history** (the single most likely tag, from similar descriptions/payees
     already tagged), using local matching only. No external AI service.
  3. When the user corrects a tag during review, the app **offers to create a rule**
     from that correction.

### 3. Credit cards

- Card accounts have a **closing day** and **due day**.
- Transactions are grouped into **statements (faturas)** by cycle; the UI shows the open
  statement, closed statements, amounts and due dates.
- Paying a statement is a **transfer** from a bank account to the card liability, linked to
  the statement.
- **Installment purchases** (compras parceladas): registering a purchase in N installments
  creates the installment plan and the future installments as **forecast entries** assigned to
  future statements, so they appear in statement previews and in the cash flow projection.
  When a statement is imported, real lines are matched to the forecast installments.

### 4. Recurrences

- **Scheduled transactions:** user-defined recurring templates that generate **forecast
  entries**, with optional end date or occurrence count. Recurrence rules are expressive
  (semantics inherited from the earlier `finances-core` project):
  - specific days of the month, including counted from the end (`-1` = last day);
  - every N days;
  - weekdays (every Tuesday; Mondays and Wednesdays);
  - nth weekday of the month, from the start or the end (first Monday, last Friday);
  - restricted to some months (February and April) or every N months (quarterly, every 2
    years), anchored to a reference date.
- **Business-day adjustment**, per recurrence: keep the date, move to the **previous** or
  to the **next business day** when it falls on a weekend or holiday (bill due dates, salary).
  National holidays are built in; the user can add local ones.
- **Estimated or unknown amounts:** a forecast can have an estimated amount (variable bills
  like electricity) or no amount yet. The real value comes from the import or manual entry.
- **Detection from history:** the app spots repeated charges (subscriptions, bills, salary)
  by payee/description, regular interval and similar amount, and suggests turning them into a
  scheduled transaction (grouping the past occurrences under it).
- **Matching on import:** imported lines are matched to due forecast entries (amount tolerance,
  date window, payee). A matched forecast becomes the real transaction instead of creating a
  duplicate; unmatched overdue forecasts are flagged.

### 5. Budgets

- **Monthly ceilings** per **tag** (including its descendants), in any tree: `food`,
  `trip-chile-2026`. Optionally narrowed by account (e.g. `food` on the
  Santander card) using the same filter model as reports.
- Realized vs. planned per month, with progress indicators and overspending alerts in the UI.
- Copy last month's budget / set a default that repeats.
- Data model prepared for future envelope-style (zero-based, rollover) budgets, not implemented
  in the MVP.

### 6. Dashboards and charts

All MVP views:
- **Spending by tag tree** (the top-level tags of one or more trees chosen by the user, e.g.
  `food`, `home`, `transport`), per month, with drill-down through the tree. Within one tree a
  split counts once; across trees the overlap is made explicit.
- All views accept the combined tag + account filters.
- **Budget vs. realized**, current month and history.
- **Net worth** (assets minus liabilities) over time.
- **Projected cash flow:** future balance considering scheduled transactions, open/future card
  statements and installments.

A home dashboard combines summary cards (current balances, month spending, budget status,
upcoming bills/statements) with a selection of these charts.

### 7. Sync between machines

- Sync is **per ledger and optional**: a ledger can stay local only. Each synced ledger has
  **its own sync folder** (a subfolder of the same cloud, or another cloud entirely, such as
  the family member's Google Drive) and **its own passphrase**, so one ledger can be shared
  without exposing the others.
- While the app runs, the **local database is the source of truth**. It lives in a local app
  data folder, **never inside the cloud folder**.
- For each synced ledger the user configures a **sync folder** (e.g. inside Google Drive
  Desktop). Sync is **manual or at session start/end**:
  - **Pull** (on startup or on demand): if the folder holds a newer snapshot, it replaces the
    local database (after a local backup).
  - **Push** (on exit or on demand): a consistent snapshot of the local database is written to
    the folder.
- **One machine at a time:** a lock file in the sync folder records which machine holds the
  session. Opening on another machine while the lock is held shows a warning; taking over is
  possible with explicit confirmation.
- **Encryption:** the snapshot in the cloud folder is encrypted with a user passphrase. The
  cloud provider never sees the data in clear text.
- **Divergence:** if both the local database and the remote snapshot changed since the last
  sync (e.g. forgot to push on one machine), the app **blocks and asks the user to choose**,
  showing both versions (machine, last change date, number of transactions, latest
  transactions). The discarded version is kept as a backup file.
- **Schema compatibility:** an older remote database is migrated on pull; a database newer
  than the app is refused with a clear message (update the app first).

### 8. Cross-cutting

- **UI language:** PT-BR, with all strings externalized (i18n ready). Dates and amounts use
  Brazilian formatting.
- Local automatic backups per ledger (before pull/replace, before migrations, rolling daily).
- No telemetry, no network access except the user's own folders.

## MVP and milestones

The MVP includes all feature areas above. It is delivered in milestones, each usable on its
own:

| Milestone | Content | Done when |
|---|---|---|
| **M1: Ledger core** | Ledger picker (create/open/switch, optional open password), account tree + guided creation, transaction forms, split view, registers, balances, reconciliation, i18n scaffolding | Can keep the books manually for a month |
| **M2: Import + tagging** | Importer interface and generic OFX importer (Nubank account and card as the reference format), Mercado Pago account statement (CSV) and card invoice (PDF) importers; review screen, dedup, batches/undo, payees from descriptions, rules, history suggestions, rule-from-correction, to-review list | A month of real statements imported with little manual work |
| **M3: Sync** | Sync folder config, pull/push, lock, encryption, divergence handling, schema check, backups | Safely moving between two machines |
| **M4: Cards + recurrences** | Statements by cycle, statement payment, installments, scheduled transactions, recurrence detection, matching on import | Next months' statements and bills are visible ahead of time |
| **M5: Budgets + dashboards** | Monthly ceilings by tag (optionally narrowed by account), budget vs. realized, all charts, home dashboard | Monthly review done entirely in the app |

Sync (M3) can be brought forward if real use on two machines starts before M2 ends.

## Open questions

- **Installment accounting:** proposed model records each installment as its own transaction
  in its statement month (spending is recognized per installment, matching how the bank bills).
  The alternative is to record the whole purchase as a liability on the purchase date (stricter
  accrual). See `technical-decisions.md`. Confirm before M4.
- ~~Sample statement files for M2~~: resolved on 22/10/2026 for Nubank OFX (anonymized account
  and card fixtures in `testdata/importers/ofx/`). Mercado Pago and Santander samples are only
  needed if source-specific importers are brought back after M2.
- **Importing history from GnuCash:** not planned. Decide whether a one-time import is worth it.
- ~~UI component approach / visual identity~~: resolved on 21/10/2026 with the design system
  "FinancePlus Pomar" (see `technical-decisions.md`).

### Sync (M3), to decide before the story named

Each lists the options and the **recommended default**, which the M3 criteria in `backlog.md`
follow (marked *pending SQn*) until the user decides.

- **SQ1 Encryption key (S2, S6):** age with a passphrase (scrypt), or age key pairs (a key file
  per machine, copied by hand). **Default: passphrase**: nothing to copy between machines, works on
  the family member's computer; the cost is a slow derivation on each send and bring.
- **SQ2 What the folder shows in clear text (S2):** the whole manifest in clear (ledger name,
  transaction count, last transaction date, computer name), or only technical fields in clear
  with the ledger name and summary encrypted inside the manifest. **Default: encrypt the ledger
  name and summary**; the computer name stays in clear (the lock warning needs it before the
  passphrase).
- **SQ3 Lock staleness and takeover (S4):** no expiry and takeover always manual; automatic expiry
  after N hours; a heartbeat. Also whether a read-only mode is wanted (not in the app today).
  **Default: no expiry, manual takeover showing how long ago the lock was taken, "use without
  syncing now" instead of read-only.**
- **SQ4 When to send (S8):** manual only; manual plus a prompt on close and quit; automatic on
  close. **Default: manual plus the prompt** (Enviar / Fechar sem enviar / Cancelar), never silent.
- **SQ5 Bringing when only the folder changed (S3, S8):** replace automatically (local backup
  first, toast after), or ask every time. **Default: automatic**, since nothing local is at stake
  and the backup allows going back.
- **SQ6 Divergence screen (S5):** what it shows (proposed: computer, when, changes saved here since
  the last sync, account and transaction counts, latest transaction date, the 5 most recent
  transactions of each side) and whether the ledger stays editable until the user chooses.
  **Default: that content, and the ledger stays usable locally with sync blocked.**
- **SQ7 Backup retention (S7):** 30 per kind for every kind, or keep discarded sides
  (`discarded-local` / `discarded-remote`) without pruning, or by age (e.g. 90 days). **Default:
  30 per kind, discarded sides included.**
- **SQ8 Open password and sync (S3, S7, S9):** the hash travels in `meta` (decided), so a bring or
  restore can bring another password. Options: the new password applies from the next open, with a
  notice; or ask it right after the bring. **Default: next open, with a notice.**
- **SQ9 First setup on a folder that already has a snapshot (S1, S9):** another ledger's snapshot:
  refuse, or offer to add that ledger (S9). This ledger's snapshot with no sync record on this
  machine: treat as both changed (divergence screen), or trust the folder and bring it.
  **Default: refuse another ledger's folder and point to "Adicionar de uma pasta"; this ledger's
  folder goes to the divergence screen.**

## Changelog

| Date | Change |
|------|--------|
| 20/10/2026 | Initial version, consolidating the kickoff discussion. |
| 20/10/2026 | Ideas brought from earlier projects `financemin` and `finances-core`: from → to entry forms, batch edit and selection total, optional transaction time, expressive recurrence rules, forecasts with estimated/unknown amounts. Added business-day adjustment for recurrences. |
| 20/10/2026 | **Categorization moved from accounts to tags.** Accounts are real things; Income/Expenses are counterparts with few optional subaccounts; tags have a tree and groups (exclusive *Category* group); untagged allowed but flagged; filters combine tags and accounts. |
| 20/10/2026 | **Multiple independent ledgers** from M1: one database file per ledger, ledger picker, optional UI-only open password, per-ledger optional sync with its own folder and passphrase. Nothing crosses ledgers. |
| 21/10/2026 | Visual identity resolved: design system "FinancePlus Pomar". |
| 22/10/2026 | **M2 narrowed to OFX only.** One generic OFX importer with the Nubank export as reference format; Nubank CSV, Mercado Pago and Santander importers left out of M2 and reconsidered after real use. M2 backlog detailed in `backlog.md`. |
| 23/10/2026 | **Tags only, one per tree** (M2-S11). The category concept, tag groups and exclusive groups are removed: everything is a tag; tags form trees; a split takes any number of tags but at most one per tree. "Uncategorized" becomes "has no tags". Replaces the 20/10/2026 groups/Category model. |
| 23/10/2026 | **M2 done**: verified by the user with real files locally (Nubank OFX, Mercado Pago account statement CSV and card invoice PDF). **M3 detailed** in `backlog.md` (S1 to S9); sync open questions SQ1 to SQ9 added. |
