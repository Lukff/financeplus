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
- Built for personal use; the source repository is public (M11-S1) under the MIT license (M11-S5):
  no committed secrets, no personal data in fixtures or screenshots.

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

- Currencies other than BRL and USD in the UI, rates fetched online, and exchange gain/loss
  accounting (M9 adds USD accounts; the model takes any ISO code).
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
- **Optional password** per ledger, kept only in each machine's OS keyring, for when another person
  uses the same machine; each machine chooses whether opening asks for it. On open it is a **UI lock
  only**: it stops the ledger from being opened through the app, but the file on disk is not
  encrypted. The UI states this when the password is set. From M6 the same password encrypts the
  ledger's sync file. (Each person using their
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
  to the **next business day** when it falls on a weekend (bill due dates, salary). Business days
  are Monday to Friday; holidays are not considered (they vary by city and state, and no built-in
  list could stay right; decided in T5).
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
- For each synced ledger the user configures a **sync folder** (e.g. inside a cloud client's
  synced folder). The folder holds **one encrypted file** for that ledger. Sync is **manual**, two
  actions the user triggers:
  - **Receber:** the file in the folder replaces the local database, only after it has been
    decrypted and checked, and after a local backup.
  - **Enviar:** a consistent copy of the local database is encrypted and written to the folder.
- **Nothing is automatic or silent.** Opening a ledger only shows its sync state (always visible).
  The one prompt is **on close**: quitting, closing or switching a synced ledger with changes not
  sent asks "Enviar", "Fechar sem enviar" or "Cancelar" (can be turned off per ledger).
- **No lock:** nothing stops the ledger from being open on two machines. The app detects what
  changed on each side (the folder file versus what this machine last sent or received, and the
  local change counter) and never sends over a version it has not seen.
- **Encryption:** the file in the cloud folder is encrypted with a per-ledger passphrase. The
  cloud provider never sees the data in clear text, not even the ledger name. A half-synced file
  fails to decrypt and the app says the folder is probably still syncing.
- **Both changed:** if both the local database and the folder file changed since the last sync
  (e.g. forgot to send on one machine), the user chooses "manter a minha" or "usar a da pasta",
  seeing when the folder file was modified and how many changes were made here. Never merged; the
  version set aside is kept as a local backup.
- **Schema compatibility:** an older ledger from the folder is migrated on receive; one newer than
  the app is refused with a clear message (update the app first).

### 8. Cross-cutting

- **UI language:** PT-BR (default) and English, chosen in the app, with all strings externalized.
  Dates and amounts are formatted for the chosen language.
- Local automatic backups per ledger (before an import undo, a receive, a restore and a
  migration, and the version set aside in a both-changed choice), the newest 30 of each kind,
  restorable from settings.
- No telemetry. The only network access of the app's own is asking GitHub for the latest release,
  on opening (can be turned off) and on demand; it sends nothing about the user or the ledgers.

## MVP and milestones

The MVP includes all feature areas above. It is delivered in milestones, each usable on its
own:

| Milestone | Content | Done when |
|---|---|---|
| **M1: Ledger core** | Ledger picker (create/open/switch, optional open password), account tree + guided creation, transaction forms, split view, registers, balances, reconciliation, i18n scaffolding | Can keep the books manually for a month |
| **M2: Import + tagging** | Importer interface and generic OFX importer (Nubank account and card as the reference format), Mercado Pago account statement (CSV) and card invoice (PDF) importers; review screen, dedup, batches/undo, payees from descriptions, rules, history suggestions, rule-from-correction, to-review list | A month of real statements imported with little manual work |
| **M3: Sync** | Sync folder config and state, manual send and receive of one encrypted file, both-changed choice, passphrase, schema check, local backups and restore, add from a sync folder, ask on close | Safely moving between two machines |
| **M4: Cards + recurrences** | Statements by cycle, statement payment, installments, scheduled transactions, recurrence detection, matching on import | Next months' statements and bills are visible ahead of time |
| **M5: Budgets + dashboards** | Monthly ceilings by tag (optionally narrowed by account), budget vs. realized, all charts, home dashboard | Monthly review done entirely in the app |
| **M6: One password per ledger** | One optional password per ledger, kept only in each machine's keyring, used to open the ledger and to encrypt its sync file; syncing without a password is an explicit choice (unencrypted file) | One secret per ledger to remember |
| **M7: One-off forecasts** | Forecast entries that happen once, created from Novo lançamento or Planejar › Avulsos, with fixed, estimated or unknown amount, grouped by tag, counted in every projection and kept apart from recurring bills; archived tags | An event's costs planned, followed and confirmed in the app |
| **M8: The app's own title bar** | A frameless window with a title bar drawn by the app in the Pomar look (ledger name, drag area, window controls with Snap Layouts), Windows first; macOS and Linux per platform | The window looks like FinancePlus, not like a native frame around it |
| **M9: Other currencies** | A main currency per ledger (BRL or USD) and accounts in the other one (value and quantity per split, rates recorded from entries or typed by hand, never fetched), spending and transfers with the real rate, every total in the ledger's main currency; statements in another currency imported | A dollar account in the same ledger as everything else, or a whole ledger kept in dollars |
| **M10: Import: transfers and more formats** | Pairing the two sides of a Pix or TED between own accounts, rules and history that propose the other account, matching a statement line to a recorded entry, a CSV importer with column mapping, more OFX files | A month of statements from every bank imported with no transfer counted twice |
| **M11: First release** | A `develop` to `main` branch flow, one version shown in the app, CI that runs the full validation on a clean machine, a version tag that builds the Windows and Linux executables into a draft GitHub release, and a README for newcomers | A tag on `main` gives a draft release the user ran on Windows and Linux |
| **M12: Installer and update path** | A check for a newer release on opening and on demand, a Windows installer, a Linux package, a spike on updating from inside the app, and a ledger that survives moving across versions | Someone installs the app, learns of a new version and moves to it without risk to their data |
| **M13: Profiles and computer settings** | Ledgers presented as profiles (name, color, icon), settings split between profile and computer, language and text size per computer | A person picks their profile on the start screen and sets language and text size for the computer |

Sync (M3) can be brought forward if real use on two machines starts before M2 ends.

## Open questions

- ~~Installment accounting~~: resolved on 24/10/2026: each installment is its own transaction in
  the statement month it is billed in (spending recognized per installment, as the bank bills).
  See `technical-decisions.md`.
- ~~Sample statement files for M2~~: resolved on 22/10/2026 for Nubank OFX (anonymized account
  and card fixtures in `testdata/importers/ofx/`). Mercado Pago and Santander samples are only
  needed if source-specific importers are brought back after M2.
- ~~Rename "livro" to something friendlier~~: resolved on 07/12/2026: the interface says "perfil"
  (`backlog.md`, *M13*).
- ~~Importing history from GnuCash~~: resolved on 28/11/2026: dropped, no one-time import.
- ~~UI component approach / visual identity~~: resolved on 21/10/2026 with the design system
  "FinancePlus Pomar" (see `technical-decisions.md`).

### Sync (M3): decided 24/10/2026

The open questions SQ1 to SQ9 of 23/10/2026 are closed by a simpler model the user chose (details
in `technical-decisions.md`, *Sync*; stories in `backlog/M3-sync.md`):

- **Model:** execution is local; sync is two manual actions, Receber and Enviar, over one encrypted
  file per ledger folder. No session lock (was SQ3: no takeover, expiry or read-only mode), no
  manifest, no merge, no automatic sync on open or in the background.
- **Encryption (was SQ1):** `filippo.io/age` with a per-ledger passphrase (scrypt), optionally
  remembered in the OS keyring.
- **Clear text in the folder (was SQ2):** nothing but the file name, which is the ledger's UUID.
- **When to send (was SQ4):** manual, plus the ask-on-close dialog (Enviar / Fechar sem enviar /
  Cancelar), on by default per ledger.
- **Only the folder changed (was SQ5):** the user presses Receber; nothing is received by itself.
- **Both changed (was SQ6):** "manter a minha" or "usar a da pasta", showing only the folder file's
  modified time and the number of local changes; the ledger stays usable meanwhile.
- **Backup retention (was SQ7):** 30 per kind, discarded versions included.
- **Open password (was SQ8):** ~~a received or restored ledger's open password applies from the next
  open, with a notice~~. Since M6-S1 the password lives in each machine's keyring and never travels
  with the ledger.
- **Folder that already holds a file (was SQ9):** another ledger's file is refused and points to
  "Adicionar de uma pasta"; this ledger's file with no sync record here counts as both changed.

No sync question is open.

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
| 24/10/2026 | **Sync simplified (user decision):** manual Receber and Enviar of one encrypted file per ledger folder, no session lock, no manifest, no automatic sync, a both-changed choice without merge, and a prompt to send on close. SQ1 to SQ9 closed. |
| 24/10/2026 | **M4 detailed** in `backlog.md` (S1 to S8). Installment accounting decided by the user: one transaction per installment, in its fatura. |
| 28/10/2026 | **M4 walked through by the user in the real Wails window** on a test livro with synthetic files; all S1 to S8 behave as built, holidays were dropped for a weekend-only adjustment, and the definition of done (real livro, real statements, real recurring items) is still open. Details in the `backlog.md` progress log. |
| 28/10/2026 | **M5 detailed** in `backlog.md` (S1 to S9, reordered so the shared report filters come second). Decisions are proposals to confirm per story: budgets by tag with a repeating default, realized from posted `Expenses` splits only, state thresholds 80% and 100%, drill-down ending in the register, projected cash flow counting a card statement once. | 
| 28/11/2026 | **M10 detailed** in `backlog.md` (S1 to S5: transfer pairs, rules that propose the other account, matching a possible duplicate, CSV with column mapping, more OFX files), from the GnuCash import study. **Importing a GnuCash book is dropped** (open question closed). |
| 01/12/2026 | **M11 detailed** in `backlog.md` (S1 to S6: branch flow, one version, CI, release from a tag, README, loose ends before the first tag), from the release priorities of 30/11/2026; installer and update path stay in *Ideas*. |
| 03/12/2026 | **M12 detailed** in `backlog.md` (S1 to S5: version check, Windows installer, Linux package, update from inside the app, ledgers across versions), from items 2 and 3 of the release priorities of 30/11/2026, which leave *Ideas*. Decisions are proposals to confirm per story. |
| 04/12/2026 | **M12 decisions confirmed** by the user, with one change: the check for a newer version also runs when the app opens and shows a notification inside the app. |
| 04/12/2026 | **Uninstalling may remove local data:** M12-S2 gains an option in the uninstaller, unmarked by default; without it everything is kept as before. |
| 04/12/2026 | **M12-S4 dropped** by the user after its spike: the app tells about a newer version and does not replace itself. |
| 04/12/2026 | **`0.2.0` published** with M12's installer, Linux package, new version notice and cross-version care. |
| 07/12/2026 | **`0.2.1` published**: a statement can be dragged onto the window on Windows and Linux, and the window resizes beside a scrollbar. |
| 07/12/2026 | **Next wave chosen** by the user: profiles, font size, computer and ledger settings apart, language per computer; then overlapping spending bars and another import review layout (`backlog.md`, *Ideas*). |
| 07/12/2026 | **M13 detailed** in `backlog.md` (S1 to S5): "perfil" with synced color and icon, text size and language per computer, two settings tabs. |
| 08/12/2026 | **`0.3.0` published**: import review in groups, what the spending bars share, profiles with color and icon, and the computer's settings apart from the profile's. |
