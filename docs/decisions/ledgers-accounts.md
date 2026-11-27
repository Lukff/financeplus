# Technical decisions: Ledgers, accounts and entries

> Part of [`technical-decisions.md`](../technical-decisions.md) (index, stack and core data model).
> Changes get a row in [`changelog.md`](changelog.md).

## Ledgers *(Decided: one file per ledger, fully independent; Proposed: mechanics)*

- Each ledger is **its own SQLite database**: `<appdata>/financeplus/ledgers/<ledger_id>.db`.
  The schema, migrations and every core package work on "the open database" and know nothing
  about other ledgers. **No `ledger_id` column in domain tables.**
- `ledger_id` is a UUID generated at creation and stored in the ledger's own `meta` table
  (with its display name), so a database file always identifies itself.
- **Registry:** machine-local `<appdata>/financeplus/ledgers.json` lists the known ledgers
  (ID, name, file, optional sync folder, last opened, sync state). It is a cache of what is on
  this machine: if lost, it can be rebuilt by scanning the `ledgers/` folder.
- **One ledger open at a time.** Switching closes the current connection (after the
  ask-on-close prompt of a synced ledger, see *Sync* in [`sync-backups.md`](sync-backups.md)) and opens the other. Wails services receive the open database from a single
  session holder, never a global `*sql.DB`.
- **Delete** a ledger: a final backup is written to the backups folder, then the file and its
  registry entry are removed; its keyring entry is cleared.
- **Ledger password (optional):** one per ledger, kept **only in this machine's OS keyring**; it
  opens the ledger and encrypts its sync file (*Passphrase: the ledger password* in
  [`sync-backups.md`](sync-backups.md)). **UI-only lock** on open: the database
  file is not encrypted; the UI says so. Local encryption at rest would require a different driver
  (SQLCipher) or whole-file encryption and is out of scope.

### Ledger password as built *(M6-S1, replaces the M1-S13 open password)*

- **Where it lives.** The password is in the OS keyring (`config.LedgerPasswords`, service
  `FinancePlus`, account `ledger:<ledger_id>`), handed to the manager as a `ledgers.Vault`
  (`Manager.SetVault`). Nothing about it is in the ledger database, its snapshots, the logs or the
  sync folder. `ledgers.json` records per ledger `hasPassword` and `askPassword` ("pedir senha para
  abrir nesta máquina", per machine, never synced); entries without them read as no password, ask
  off. `Entry.Locked` / `LedgerSummary.locked` is derived (`hasPassword && askPassword`) and never
  stored. A rebuilt registry marks a ledger as having a password (asked) when the keyring holds one.
  The Argon2id hash of M1-S13 is gone: migration `00022` drops `meta.open_password_hash`, and an old
  backup that still carries it restores fine (the key is ignored and dropped on open).
- **Rules:** a new password has 8 to 256 characters (`ledger_password_too_short` /
  `ledger_password_too_long`, params `min` / `max`); the current password is only compared, never
  checked against the rules, so a rule change cannot lock anyone out. `ledger_password_already_set`
  and `ledger_password_not_set` as before.
- **Set, change, remove, ask.** Set stores the password and turns asking on. Change and remove need
  the current password. Turning asking off lowers the lock, so it needs the current password;
  turning it on needs none. These operations write only the registry and the keyring: the ledger's
  change counter does not move, so sync does not see a change. For a ledger whose folder file exists
  the picker refuses set, change and remove (`ledger_password_synced`): those rewrite the folder file
  and happen on the Sync screen (*Passphrase: the ledger password* in
  [`sync-backups.md`](sync-backups.md)), which drops a removed password with `Session.DropPassword`.
- **Open.** With asking on, the typed password is compared with the keyring entry in constant time
  (`subtle.ConstantTimeCompare`); every failed check returns `ledger_password_invalid` with no
  params after the fixed 500 ms pause (`Manager.SetFailureDelay`). With asking off the ledger opens
  directly. The check runs before the file is opened or stamped.
- **Keyring entry missing** (OS reinstalled, vault cleared): the ledger opens and `Open` reports
  `passwordLost`. A never-synced ledger also loses its marker (nothing to check against, and the file
  is not encrypted anyway); a synced one keeps it, since the folder file can confirm the password at
  the next sync. Change, remove and turning asking off answer `ledger_password_lost`.
- **Keyring unavailable** (`keyring_unavailable`) while a ledger has a password: opening fails
  closed whatever the asking setting; setting a password is refused. A ledger without a password
  needs no keyring. On such a machine *(M6-S5)* the picker disables "Proteger com senha" and the set
  dialog and says why (`SyncService.VaultAvailable`); a synced ledger is added or received there
  without the marker, and its password is typed at every send, receive and add, never stored.
- **Delete** a ledger forgets its keyring entry.
- **Frontend** *(M6-S2)*: everything stays in the picker. "Novo livro" has an optional "Proteger com
  senha" checkbox that shows the two password fields; the ledger is created, protected and then
  opened (if the keyring refuses, it opens without a password and an error toast says so). The row
  menu's "Senha" opens the set dialog when the ledger has no password, otherwise a manage dialog with
  change / remove and the switch "Pedir a senha para abrir neste computador": switching it on applies
  at once, switching it off opens a dialog that asks for the current password. Ledgers asked here show
  a lock icon, and opening one asks for the password in a dialog (show/hide toggle, Enter submits, one
  generic error, field cleared and refocused). An open that reports `passwordLost` shows a toast that
  stays until closed: the password is no longer kept on this computer, set it again from the menu.

### Ledger mechanics as built *(M1-S3)*

- `internal/ledgers`: `Manager` (registry + files) and `Session` (the only holder of the open
  `*sql.DB`; services call `session.DB()` on every use and never keep a handle). Opening a ledger
  closes the previous one first.
- The data folder is `FinancePlus` under the OS local-data folder (`%LocalAppData%` on Windows);
  inside it: `ledgers.json`, `ledgers/<ledger_id>.db`, `backups/<ledger_id>/<timestamp>-deleted.db`,
  `financeplus.log`. The registry stores id, name and last-opened time; it is written atomically,
  entries whose file is gone are dropped, and a missing or unreadable registry is rebuilt by
  scanning `ledgers/` (files that are not ledgers, or newer than the app, are skipped, never touched).
- Names are trimmed, at most 80 characters, unique ignoring case. Rename writes the registry and the
  ledger's own `meta.display_name` and bumps `change_counter`. Delete needs the exact name typed and
  a closed ledger; the final backup is made with `VACUUM INTO` before any file is removed.
- Creating a ledger from the picker also opens it.
- Switching ledgers has a single control: the open ledger's button at the top of the sidebar
  (avatar with the initial when collapsed). The design system's footer "Trocar de livro" item was
  removed as redundant (design system updated the same day).
- The sidebar has a button at its foot to collapse or expand it (same action as Ctrl+B; full form
  shows "Recolher" with the shortcut, the rail shows an icon with the label in `aria-label` and
  `title`). The form is **only changed by the user**: no screen opens or closes the sidebar. It
  applies to every screen and is remembered between runs in `localStorage` (per-viewer
  convenience; the app works without it). The route `layout` (wide or work) now only sets content
  density (margins and title size).

### Accounts as built *(M1-S4)*

- **Kinds.** The user says what an account *is* (`checking`, `savings`, `cash`, `credit_card`,
  `investment`, `loan`, `receivable`, `income_source`); `bookkeeping.SuggestAccount` turns it into
  type, subtype and a place: a **group** (a placeholder account under the root, created on demand;
  `bank` holds checking and savings) or, for income sources, the `Income` root itself. The user can
  pick any parent of the same type instead.
- **Groups and the opening account are found by `subtype`**, not by name: groups are placeholders
  whose `subtype` is the group key (`bank`, `cash`, `credit_card`, ...); the Equity account that
  receives opening balances has `subtype = 'opening_balances'`. Renaming either does not lose it.
  Their display names are data in the user's language, so the **frontend supplies them** on creation
  (`groupName`, `openingAccountName`, `openingDescription`); the Go core stays free of user text.
- **Opening balance** is in natural terms (what you hold or owe) and only for asset and liability
  accounts. It is one transaction against the opening account, posted in the same database
  transaction as the account (and the group), with a single `change_counter` bump.
- **Natural signs.** `ListAccounts` returns the tree in order (roots fixed, children by name) with
  `balance` (own) and `total` (with descendants) already in natural terms: asset and expense as the
  raw sum, liability, income and equity negated. Forecast entries never count.
- **Rules.** Roots cannot be renamed, moved, hidden, marked placeholder, closed or deleted. A move
  keeps the type and refuses loops and name clashes; marking placeholder needs no splits; closing needs
  a zero balance for the account and everything below it, and all children closed; delete needs no
  splits and no children (no cascade). Names: trimmed, 80 characters, unique among siblings ignoring
  case. All operations run through one `inTx` helper that bumps `change_counter`.
- **Screen.** Plain view: "O que eu tenho" and "O que eu devo" with the tree inside; advanced mode
  adds the other roots with their accounting terms and the hint that what spending is for is told
  with tags (worded "categories are tags" before M2-S11). Hidden and
  closed accounts show only with "Mostrar ocultas e encerradas". One edit dialog covers rename, move,
  hide, placeholder, close and a separate delete confirmation.
- **Two deliberate simplifications of the design system** until a screen needs more: `Select` is a
  native `<select>` (no searchable combobox yet) and `MoneyInput` takes digits filling from the
  right but has no Saída/Entrada toggle (opening balances are non-negative). Both grow in M1-S5.

### Opening balance adjustment *(Decided, M2-S14)*

- **One mechanism, the creation one.** An account's opening balance is the transaction
  `CreateAccount` writes: posted, exactly **two splits**, one on the account and one on the Equity
  account with `subtype = 'opening_balances'`. Nothing marks it otherwise (no flag column, no
  migration); `db.FindOpeningEntry` finds it by that shape, the earliest by `(date, id)` if the user
  ever built a second one by hand in the advanced splits editor. Forecast entries are never one.
- **Contract.** `bookkeeping.GetOpeningBalance` / `AccountService.OpeningBalance(accountId)` →
  `OpeningBalanceView {accountId, exists, transactionId, amount, date, reconciled, earliestDate,
  balance}` (amount and balance in natural terms; `earliestDate` is the earliest *other* posted entry,
  `""` when none). `bookkeeping.SetOpeningBalance` / `AccountService.SetOpeningBalance({accountId,
  amount, date, openingDescription, openingAccountName})` → `{outcome, transactionId}` with outcome
  `created | updated | removed | unchanged`. Natural sign as on creation (asset: debit; liability,
  cards and loans included: credit).
- **Semantics.** One database transaction, one `change_counter` bump; **none** when nothing changes
  (the transaction is rolled back). An existing entry is **updated in place** (date in the header,
  amounts on both splits; description, time, notes kept), never duplicated; without one it is posted
  exactly as on creation (the opening balances account created on demand with the name the frontend
  sends); **zero deletes the entry**. An amount change sends a *cleared* account split back to not
  cleared, like any edit of figures; a date-only change keeps it. The date may be any valid day,
  later than other entries included: balance as of a date (`db.AccountBalanceOn`) counts the entry
  only from its date, so the M2-S3 import balance comparison picks up the adjusted value with no
  change. Future dates are allowed, as on creation.
- **Guard rails** (typed errors, checked before any write): root `root_account_fixed`; not a real
  account `opening_balance_not_allowed`; group `placeholder_account`; closed `account_closed`; bad
  date `invalid_date`; amount beyond `MaxAmount` `amount_out_of_range`; a **reconciled** entry
  `opening_balance_reconciled` (params `account_id`, `transaction_id`): no confirmation path, since
  changing a reconciled starting point would silently break the reconciled balance. Reading refuses
  only roots, missing and non-real accounts.
- **Not income or spending.** The Equity counterpart keeps it out of "A revisar", the untagged
  counts, the Home month figures, rules and history suggestions (all of them look at Income/Expenses
  splits only). New: `db.ListManualCandidates` skips transactions touching the opening balances
  account, so an opening balance is never offered as a **possible duplicate** of a statement line
  (same in the mock import backend). Import undo only touches what the batch created or linked, so it
  never touches the opening entry.
- **UX.** "Ajustar saldo inicial" from a flag icon button on each open, non-group real account row in
  Contas (rows without it keep a spacer so amounts stay aligned), from the register header (secondary
  button) and from a quiet note **inline next to the register's balance** while the account has no
  opening balance ("· sem saldo inicial. Informar saldo inicial", muted text with a text-link
  button; no modal, no dismiss state, no extra row, so the windowed list keeps its room; it
  disappears once set). The
  dialog shows the current opening balance ("Saldo inicial atual: R$ X em DD/MM/AAAA" or "Esta conta
  ainda não tem saldo inicial"), a digits-only `MoneyInput` plus a direction choice (natural terms, may be negative, label by type: "Quanto
  você tinha / devia nela?"), the date (default: the entry's date, else the day before the earliest
  entry, else today; pure helpers in `lib/opening.ts`) and a live preview "O saldo atual passa de X
  para Y" against the account's current balance (every posted entry, as in the tree). Save is
  disabled while nothing changes; an empty or zero amount on an existing entry asks first in a danger
  dialog ("Remover o saldo inicial…"). A reconciled entry shows an info note and no editable fields.
  Enter saves (Dialog convention); focus lands on the amount once the current value is loaded.
- **Negative opening balance** (explicit direction, never a typed minus). Amounts in the app are
  always typed as positive digits and the direction is an explicit choice (like "Gastei / Recebi /
  Transferi"), so `MoneyInput` stays digits-only everywhere (a typed or pasted minus is dropped)
  and has no signed mode. The two opening-balance dialogs (`NewAccountDialog`,
  `OpeningBalanceDialog`) show, once the amount is not empty or zero, an `OpeningDirection` field
  (`fp-segment` group "A conta começou:" plus a hint): asset accounts "Com saldo" (default) / "No
  vermelho", cards and loans "Devendo" (default) / "Com crédito a meu favor". The dialog converts
  with `toNatural(magnitude, direction)` (`lib/opening.ts`) to the signed natural amount the
  service takes, and `fromNatural` splits a stored value back into magnitude + direction when the
  adjust dialog opens; emptying the amount resets the choice to the default. The service and
  bookkeeping contract is unchanged: natural terms, asset positive = balance, card/loan positive =
  owed; storage stays two balanced splits, a negative amount being the same entry with origin and
  destination swapped (`openingDebit`). The Go core already accepted `[-MaxAmount, MaxAmount]`.
  Zero (or empty) has no direction and still removes an existing entry after confirmation.
- **Negative tone is presentation only** *(M2-S14)*. When the chosen direction yields a negative
  balance (asset "No vermelho", card/loan "Com crédito a meu favor": the app shows the stored
  natural amount, so the unusual option is the one that ends below zero), the two opening dialogs
  pass `tone="negative"` and a PT-BR `toneNote` to `MoneyInput`, and the unusual option of
  `OpeningDirection` gets the negative color on `--negative-soft` with a negative inset border. The
  tone only recolors the control (`data-tone="negative"`, `--negative` text and prefix on
  `--negative-soft`) and shows the prefix as `−R$` (U+2212); the input value stays the positive
  digits, no other `MoneyInput` changes, and the note is a visually hidden description linked by
  `aria-describedby` (color is never the only signal; the option text stays). The live preview
  colors any negative amount (`previewParts` in `lib/opening.ts` swaps markers in the translated
  message). Deliberate use of `--negative` outside alerts: the token usage says it does not paint
  ordinary expenses, and the Contas/Home balances stay in ink; this state is the unusual case the
  user asked to make unmistakable.

### Entries as built *(M1-S5)*

- `bookkeeping.PostEntry` is the form behind **Gastei, Recebi, Transferi**: a positive amount, a
  **From** and a **To**, always written as *debit To, credit From*. Expense: From is a real account
  (asset or liability), To an expense account (the `Expenses` root by default). Income: From is an
  income account (the `Income` root by default), To a real account. Transfer: two different real
  accounts. Closed accounts are refused, placeholders are refused by the shared write path. Paying
  with a card raises what is owed; transferring to a card lowers it, with no special cases.
- **QuickEntry** (`screens/QuickEntryDialog.svelte`) follows the design system: N from anywhere in
  an open ledger (G, R, T preselect the form), focus on the amount, Tab order amount, description,
  from, to, date; Enter saves; Ctrl+Enter saves and starts a clean form; Esc closes, and asks to
  discard when something was typed (a second Esc means "keep editing"). The Expenses and Income
  fields only appear when those roots have subaccounts. The last accounts used per ledger are
  remembered in the ledger as a personal preference (T13). Payee and category tag fields arrive with M1-S7
  and M1-S10; time and notes sit under "Mais detalhes". The Card form is M4.
- `Dialog` gained `hideActions`, `headerEnd` and `beforeCancel` (veto Esc, scrim and cancel) and an
  Esc fallback for when focus was lost inside the dialog.

### Personal preferences live in the ledger *(Decided 12/11/2026)*

A ledger works as a person's profile. Personal preferences are stored in the ledger (`meta`), so they
follow the profile to every machine through sync: theme, UI language (`locale`), content width, keyboard shortcuts, the Home
layout (already there), and remembered choices such as the last kind of quick entry or the account that
pays a card. What depends on the machine stays on the machine (`localStorage` or `internal/config`): the
sidebar collapsed or expanded, the open or closed account groups in Contas, window size, sync folder and per-machine sync state. The ledger picker runs
before any ledger is open, so it uses the theme and language last used on this machine. Writing a preference counts
as a change of the ledger only when the value really changes (as the Home layout does).

**How it is built (T13).** Keys live in `meta` as `pref.<key>`: `theme` (system, light, dark), `locale` (`pt-BR`, `en`), `content_width` (centered, full), `quick_entry.last_accounts` (JSON `{expense|income|transfer: {from, to}}`) `pay_from.<cardId>` (account id) `command_bar.recent` (JSON `{command|search: [id, …]}`, at most eight non-empty ids per mode; the ids are the frontend's) and `shortcuts` (JSON `{shortcutId: keySpec}`, only the changed keys, "" for none; specs are lowercase `ctrl+`/`alt+`/`shift+` in that order plus one key; at most 64). `bookkeeping.Preferences` lists them and `bookkeeping.SetPreference` validates (unknown key: `preference_unknown`; bad value: `preference_invalid`), stores the canonical text and bumps `change_counter` only when it differs. `PreferenceService.All/Set` expose them; the frontend `preferences` store loads them when a ledger opens or is received and each store (theme, locale, width, quick entry, pay statement) reads and writes through it. The picker uses the machine copies `financeplus.theme` and `financeplus.locale` (updated whenever a theme or language is applied). The values older builds kept in `localStorage` are copied once into a ledger that has no value and then removed (the theme copy stays). New preferences, such as shortcuts, add a key to the whitelist in Go and in `lib/preferences.ts`.

### Multi-currency in the core *(M9-S1)*

- **Main currency (`meta.currency`)**: chosen when creating a ledger (`db.CreateWithCurrency`, default `'BRL'`), fixed afterwards. Seeded root accounts get that currency; `Income`, `Expenses`, `Equity`, placeholder groups and `credit_card` accounts always count in it.
- **Foreign-currency accounts (`accounts.currency`)**: allowed for `checking`, `savings`, `cash`, `investment`, `receivable` and `loan` (`bookkeeping.AllowedForeignKind`), changeable via `SetAccountCurrency` only while the account has no splits (`account_currency_immutable`).
- **Splits (`splits.amount` and `splits.quantity`)**: migration `00023` adds `accounts.currency`, `splits.quantity` (backfilled from `amount`), three `NULL` triggers for posted `quantity`, drops `splits.currency`, and creates `prices`. Main-currency splits enforce `quantity = amount`; foreign-currency splits enforce non-zero `quantity` of the same sign as `amount` (both `nil` on unknown-amount forecasts). Opening balances on foreign accounts require the main-currency equivalent (`missing_main_amount`). `ListAccounts` sums only same-currency descendants; `SetAccountClosed` checks per-account `SUM(quantity)` (`SubtreeHasNonZeroBalance`); `BatchUpdate` refuses counterpart currency changes (`batch_counterpart_currency`).
- **ISO 4217 & `prices`**: `internal/currency` holds the known currency table (`BRL`, `USD`, `EUR`, `JPY`, `CLP`, `BHD`, etc.), minor-unit decimal parsing (`ParseMinor`, used by the OFX parser after resolving `CURDEF`), and `math/big` half-away-from-zero conversion (`Convert`) over reduced minor-unit ratios (`NewRatio`, `MinorRatioFromDecimal`). `prices` stores manual rates only (`num > 0, den > 0`); `db.ListPrices` / `LatestRateOnOrBefore` query a `UNION ALL` of `prices` and posted cross-currency `splits` (manual wins same-day ties).
