# Technical decisions: Importers

> Part of [`technical-decisions.md`](../technical-decisions.md) (index, stack and core data model).
> Changes get a row in [`changelog.md`](changelog.md).

## Importers

- **Interface** *(Proposed)*, in `internal/importers`:
  - `ID() string`, `DisplayName() string`, `AccountKinds()` (bank, credit_card)
  - `Detect(file) (confidence float, err)`: sniffs headers/structure to auto-pick the source
  - `Parse(file) ([]StatementLine, StatementInfo, error)`
  - `StatementLine`: date, amount (minor units, signed from the account's perspective), raw
    description, optional external ID (OFX `FITID`), optional installment info ("3/10"),
    optional balance.
- **Settings-driven importers** *(Decided, M10-S4, 01/12/2026)*: `Parse(data)` has no settings, which a
  generic CSV needs (the user's column mapping). An importer that needs them also implements
  `importers.Configurable`: `ParseWith(data, settings JSON)` and `Sniff(data)` (a guess of the settings, as
  JSON). Its plain `Parse` answers `csv_needs_mapping`. The service sends the settings with the file on
  every call (`ImportRequest.settings`, `profileId`), so the contract stays stateless. `StatementInfo` gains
  `ProfileID` (the saved mapping profile, 0 when none).
- **Registry**: each source registers itself; the UI lists registered sources. Adding a bank =
  one subpackage + fixtures in `testdata/importers/<source>/` + tests. Nothing else changes.
- **Sources in M2** *(Decided 22/10/2026; extended 23/10/2026)*: `ofx` (generic), with the Nubank
  export as the reference format, plus two Mercado Pago importers (account statement CSV and card
  invoice PDF) because Mercado Pago offers no OFX (see *Mercado Pago sources*). `nubank` CSV and
  `santander` are out of M2 and return as separate importers only if real files need more than
  the generic one.
- **Supported formats come from the registry** *(23/10/2026)*: every `Importer` also declares
  its `Extensions()` (lower case, no dot), and `Registry.Sources()` / `ImportService.Sources()`
  return the registered sources ordered by ID (ID, neutral name, extensions, account kinds). The
  import screen builds from that list its accepted-types line (`Formatos aceitos: OFX, QFX, CSV e
  PDF.`), the file picker filter and the "Ver detalhes" list of supported formats, so a new importer
  appears without editing a list in the UI. The friendly names and where-to-get-it tips of the
  shipped sources are PT-BR messages keyed by source ID (`imp_source_<id>_*`); an ID without
  messages falls back to its neutral name and shows no tip.
- **Deduplication** *(revised 22/10/2026 after the Nubank samples)*: `FITID` is **not unique**
  in practice, so it is never the sole key. With a `FITID` the key is (account, `FITID`, date,
  amount); without one it is the fingerprint
  `sha256(account, date, amount, normalized description, occurrence index)`. The occurrence
  index (position among otherwise identical lines in the file, in file order) distinguishes
  identical legitimate charges, and the fingerprint is stored on every `import_lines` row. A line
  with no exact match but a manual transaction in the same account (same amount, date within 3
  days) is a *possible duplicate*, skipped by default; the user may also **match** it to that entry
  (*Matching a possible duplicate*). An entry that another **source or CSV profile** imported into the
  account counts as such a candidate too (*Generic CSV importer*), so one period in two formats does not
  double.
- **Import pipeline** *(Decided, M2-S3)*: `importers.Plan` only reads; `importers.Commit` writes
  through `bookkeeping.WriteImport` (one DB transaction, one `change_counter` bump; transactions
  only via `PostImported` / `LinkTransfer`) and re-plans inside it, refusing with
  `import_plan_stale` if any line's classification changed. Line statuses: `new` (default
  create), `duplicate` (never created), `possible_duplicate` (default skip, may be forced or matched),
  `transfer_pair` (default create, may be linked or skipped). Exact duplicates compare with the
  account's `import_lines` whose outcome is `created`: lines sharing a (`FITID`, date, amount) key
  are matched by their occurrence in the file (the n-th is a duplicate only if the account has
  n+1 of them); lines without `FITID` by fingerprint. "Manual" for possible duplicates means *not
  created by an import of this same source (and, for a CSV, this same profile) into this account*
  (`db.SourceKey` = source and profile id; `db.ListManualCandidates` takes it) (posted only, net amount on the account, closest date
  then oldest, each transaction claimed by one line), so a payment that another account's import
  created and the user already turned into a transfer here is caught too. A line is classified in
  this order: exact duplicate, transfer pair by `FITID`, possible duplicate, transfer pair by date,
  new. Transfer pairs and links are in *Transfer pairs and links* below. Skipped
  possible duplicates keep a link to the entry they looked like. The balance check is raw
  centavos (the statement's own sign for banks and cards) on `DTASOF`, projected in `Plan` and
  measured in `Commit`; information only. Target accounts must be real, open, non-placeholder;
  bank statements expect an asset of subtype `bank`/`savings`, card statements a liability of
  subtype `credit_card`, otherwise `import_account_kind_mismatch` unless confirmed.
- **Matching a possible duplicate** *(Decided, M10-S3, 01/12/2026; migration `00026`)*: a
  `possible_duplicate` line also allows `match` (`importers.ActionMatch`; `ImportLineDecision.action`
  `"match"`), after `skip` (the default) and `create`. `Commit` records it with the outcome `matched`
  and `transaction_id` = the entry the line looked like (`MatchTransactionID`; the plan's
  `matchDate` / `matchDescription` show it in the review), counted in `import_batches.matched_count`
  and `ImportCommitResult.matched`. It writes nothing else: the entry keeps its date, description,
  payee, tags and reconcile state (a reconciled entry can be matched), and no split is marked
  `cleared`. Matching is atomic with the batch, and `Plan` is re-run inside the write transaction as
  for any decision, so an entry that stopped being the match makes the commit `import_plan_stale`.
  A `matched` line counts like a `created` one **while its transaction exists**: exact
  deduplication (`ListCreatedImportLines`) and the manual candidates (`ListManualCandidates`)
  include it, so the same file again is `duplicate` whatever happened to the entry (the line's own
  date, amount and fingerprint are compared, never the entry's), and the entry is no longer offered
  as a possible duplicate of another line of that account. Deleting the entry (`ON DELETE SET NULL`)
  or undoing the batch that created it clears the line's `transaction_id`, so the line comes back as
  new or as a possible duplicate. Transfer pairs and sides read only `created` lines, so a matched
  one is never the other side of a pair. The history counts `matched` apart from the created,
  linked, duplicate and skipped lines (summary `matched`, line outcome `matched`), and the register
  filtered to a batch also lists the entries it matched. The undo preview has `matched` (lines whose entry
  still exists) and the dialog says they only lose the link. State matrix (account X, line L, entry E):

  | Situation | Plan of L afterwards |
  |---|---|
  | L matched to E, the same file again | `duplicate` (match = E) |
  | E edited (date, amount, description, tags, payee) | `duplicate`, unchanged |
  | E deleted | `new`, or `possible_duplicate` of another entry |
  | Another line L2 with the amount of E, near its date | E is not offered to L2 |
  | The matching batch undone | line keeps outcome `matched` without a transaction; L is a `possible_duplicate` of E again; E untouched |
  | The batch that created E undone after the match | E deleted, link cleared, L comes back; the matching batch can still be undone (nothing to remove) |
  | E created by another account's import (a transfer) and matched from X | same rules; undo works in either order |

- **Generic CSV importer** *(Decided, M10-S4, 01/12/2026; migration `00027`)*: package
  `internal/importers/csvmap`, source `csv`, kinds bank and credit card, `Detect` confidence **10** for any
  text that reads as a table (two or more columns in at least 60% of the rows), so every dedicated importer
  (60 or more) wins a file it knows. The user confirms a **mapping** (`csvmap.Settings`, JSON): kind
  (`bank` / `credit_card`), delimiter (`,` `;` tab `|`), encoding (UTF-8 or Windows-1252, no BOM issue),
  rows to skip at the start and at the end, header or not, date column and format (`DD/MM/YYYY`,
  `DD-MM-YYYY`, `DD.MM.YYYY`, `DD/MM/YY`, `YYYY-MM-DD`, `YYYY/MM/DD`, `MM/DD/YYYY`), decimal and
  thousands separators, one or two description columns (joined with ` - `), the amount as one signed
  column (optionally inverted: a card statement writes purchases positive) or as separate in and out
  columns, and optionally time, identifier (kept as the line's external ID) and balance. Columns are
  0-based, `-1` is none. Amounts are read **without floats** into the minor units of the target account's
  currency (`currency.ParseMinor` after the separators are normalized; a sign before or after, after a space
  (`- 9,99`), in parentheses; `R$`/`$` dropped; more decimals than the currency only if zeros). A line that
  cannot be read **blocks** the import, naming it: `csv_invalid_line` (too few columns), `csv_invalid_date`,
  `csv_invalid_time`, `csv_invalid_amount` (param `field`: `amount`, `in`, `out`, `in_out`),
  `csv_invalid_balance` (all with `line`, the file line from 1, and `value`); `csv_invalid_settings`
  (`field`) for an incomplete mapping, `import_no_lines` for no rows. `Sniff` proposes the mapping (encoding by
  UTF-8 validity, the delimiter splitting most rows into the same number of columns, a title above the table
  skipped, the header by the absence of date- or number-like cells, columns by header words and by value
  shape, date format by parsing every sample, number format from the separators seen); it never guesses
  the kind or the inversion. **Profiles** (`import_profiles`: name unique ignoring case, mapping JSON,
  `layout_key`, `last_account_id` with `ON DELETE SET NULL`): `layout_key` is the header cells trimmed and
  lower-cased (or the column count when there is no header); `Read` suggests the first profile whose
  layout, read with the profile's own delimiter, encoding and skips, equals the file's, with its last
  target account, which `Commit` updates. `import_batches.profile_id` (`ON DELETE SET NULL`) records the
  profile; deleting one leaves the lines. Service: `Read` answers `needsMapping` + `mapping` (settings,
  matching profile id, profiles) for such a file; `ReadMapped({data, fileName, settings, profileId})`,
  `CSVPreview({data, settings})` (raw cells after the skips, the first lines read, or the `problem`
  as `{code, params}`: it never fails for a bad mapping), `Profiles`, `SaveProfile` (create with id 0 or
  replace; the header of `data` becomes the layout), `RenameProfile`, `DeleteProfile`; errors
  `import_profile_not_found`, `import_profile_name_empty`, `import_profile_name_taken`. `Plan` and
  `Commit` receive the settings in the request; the target account's currency sets the minor units.
  **Cross-source duplicates**: besides exact deduplication (the identifier equals the OFX `FITID` for
  the Nubank account CSV; the fingerprint for the card CSV, which has no identifier) a line with the same
  amount within 3 days of an entry another source or profile imported into the account is a
  *possible duplicate* (skip by default, matchable), so the same period in OFX and CSV, or in two CSV
  layouts, is not counted twice while a line of the same source and profile never flags its neighbours.
  Exact deduplication gained one fallback for this: a line **with** an identifier that matches no
  earlier identifier is a duplicate of an earlier line **without** one (a CSV with no ID column) when its
  fingerprint agrees, so the card's OFX after its CSV gives duplicates too (a line with an identifier never
  falls back onto another line that has a different one). The Nubank layouts are covered by synthetic fixtures in `testdata/importers/csv/` (account: `Data,
  Valor,Identificador,Descrição`, `DD/MM/YYYY`, decimal point, UUID identifier; card: `date,title,amount`,
  `YYYY-MM-DD`, decimal comma, purchases positive, credits as `- 9,99`). Out of scope: XLSX, QIF,
  multi-line transactions, a column naming the other account or tags.
- **Transfer pairs and links** *(Decided, M2-S3; widened by M10-S1, 29/11/2026)*: the **other
  side** of a line is a transaction of a `created` line of an active batch of another account, with
  the opposite amount, that `bookkeeping.TransferCounterpart` still accepts: posted, exactly two
  splits (one on that same account with the opposite quantity, one on Income/Expenses), the target
  account's currency, and not part of an installment plan. A line is `transfer_pair` when the other
  side has the same `FITID` (any date and description), or is dated within `PossibleDuplicateDays`
  (3) and **both** descriptions read as a money movement (`readsAsMovement` over the cleaning
  table): kind `internal`, `pix_out` on a negative amount or `pix_in` on a positive one. Refunds,
  purchases and boletos never do; there is no TED kind yet, since no real TED wording is known. A
  possible duplicate wins over a pair by date, whose default (create) would record again what the
  account already has. `PlannedLine.TransferSides` lists what a line can be linked to
  (`{transactionId, accountId, date, description}`, at most one per account): the pair's match
  first, then, whatever the descriptions, one per other account with an eligible side within the 3
  days, for any line that is not a duplicate. Pairs are assigned before these offers; both go by
  closest date, then oldest imported line, then file order, and a transaction belongs to one line.
  A line with a side also allows `link`; `ImportCommitRequest.links` is `[{index, transactionId}]`
  (`importers.WithLinks`) and names one of the line's sides (`import_transfer_not_eligible`
  otherwise). A pair linked without an entry takes its match; any other line without one is
  `import_invalid_decision`. Linking moves the Income/Expenses split to the target account and
  removes its tags and the transaction's payee, creates nothing, and records the line `created`
  pointing to the earlier transaction (a linked line is one whose transaction's `import_batch_id`
  is another batch). It counts apart from the new entries: `ImportCommitResult.created` leaves it
  out and `linked` has it, in the result as in the history summaries (there the stored
  `created_count` minus the batch's `import_line_links` rows, so the numbers survive an undo). The
  register filtered to a batch shows what it created and what it linked (the Review queue's batch
  filter keeps only what it created). In the review, the other side shows with its account, date and
  description: for a pair while no account is chosen, and for the account chosen in "Veio de" /
  "Foi para", where not linking creates the transfer anyway.
- **Statement currency** *(M9-S7)*: a statement is accepted when its currency (OFX `CURDEF`) is the
  target account's, or when it has none; any other is refused with `import_unsupported_currency`.
  The OFX parser reads amounts with the decimals of `CURDEF` (2 when absent). Line amounts are in
  the account's currency, so deduplication, forecast matching, the balance check and the undo
  compare `quantity`. In a foreign-currency account, `Plan` converts each line to the main currency
  with the newest rate on or before its date (`mainAmount`, `rateDate`), or leaves it empty;
  `ImportCommitRequest.mainAmounts` provides or overrides it, and `Commit` refuses a created line
  left without one (`import_missing_main_amount`). A transfer pair needs both accounts in the same
  currency.
- **Remembered external account** *(M2-S3, migration `00004`)*: `import_account_refs (source,
  account_id, external_account_id, updated_at)`, one row per source and account, upserted on
  every commit; the suggestion is the newest account with the file's identifier, unless closed
  or placeholder. `ON DELETE CASCADE` from accounts: it is a hint, not history.
- **Import service** *(M2-S3)*: `ImportService.Read(data, fileName)` (detect, parse, suggest the
  account), `Plan(ImportRequest)` and `Commit(ImportCommitRequest)`, file passed as bytes
  (base64 in JSON) with every call; stateless, like reconciliation. Decisions are
  `{index, action}` with actions `create` / `skip` / `link`. New error codes:
  `import_unknown_format`, `import_account_not_found`, `import_account_not_real`,
  `import_account_placeholder`, `import_account_closed`, `import_account_kind_mismatch`,
  `import_unsupported_currency`, `import_no_lines`, `import_invalid_line`,
  `import_invalid_decision`, `import_plan_stale`, `import_transfer_not_eligible` (and, with
  M2-S10, the `import_counterpart_*` codes below).
- **Import undo** *(Decided, M2-S5, migration `00005`)*: a batch is undone once, as a whole, by
  `bookkeeping.UndoImport` (one write transaction, one `change_counter` bump): the transactions
  with its `import_batch_id` are deleted, the transfer links it made are reverted (the moved split
  goes back to the account and tags recorded in `import_line_links` / `import_line_link_tags` at
  link time, or to the Income/Expenses root without tags when there is no record; the payee in
  `import_line_links.previous_payee_id` (migration `00024`) is restored only while the transaction
  has none, a merge repoints it and a deleted payee leaves it empty; older links kept their payee
  on the transaction), its lines stay
  with their outcomes and lose their transaction link (a `matched` line too: the entry it matched
  is never deleted or edited by the undo), and `import_batches.undone_at` is set.
  Deduplication, transfer pairs, manual candidates and the same-file note ignore lines of undone
  batches, so the same file imports again. Refused when a split of the batch (or the moved split
  of a link) is reconciled (`import_undo_reconciled`), or while a later active batch linked one of
  its transactions (`import_undo_linked_later`); warns, and needs `confirm`, when transactions were
  edited (header, amount or parts differ from the line), retagged (tags other than those the
  import gave, param `retagged`; it was `categorized` before M2-S11), turned into a
  transfer (other side on a real account other than the one the import chose, see below) or a
  link changed since
  (`import_undo_needs_confirmation`, counts as params). `ImportService.Undo` checks the refusals
  first, then writes the snapshot (`Session.Snapshot`, see *Backups* in [`sync-backups.md`](sync-backups.md)), then undoes; the integrity
  check runs inside the write transaction and any new issue rolls it back
  (`import_undo_integrity`). Payees, tags and rules are never removed. Integrity issue
  `undone_import_transaction` flags a transaction left in an undone batch. Service: `History`,
  `Batch(id)`, `UndoPreview(id)`, `Undo({batchId, confirm})`.
- **Transfers between the user's own accounts in the review** *(Decided, M2-S10, requested
  addition; migration `00009`)*: `ImportCommitRequest.counterparts` is `[{index, accountId}]`
  (`importers.CounterpartChoices` / `WithCounterparts`). A created line with one gets, through
  `ImportWriter.PostImported` (`ImportedLine.CounterpartAccountID`), a posted two-split transfer:
  the line's signed amount on the target account and the opposite on the chosen account (money
  came from it when positive, went to it when negative), no payee, no tags, and no recorded
  suggestion; same write transaction and single `change_counter` bump as the batch, outcome
  `created`, and the account recorded in `import_lines.assigned_counterpart_account_id`
  (`ON DELETE SET NULL`). `bookkeeping.CheckCounterpart` refuses the target account itself, a
  missing, non-real (not asset/liability), placeholder or closed account
  (`import_counterpart_same_account`, `_not_found`, `_not_real`, `_placeholder`, `_closed`);
  a payee (an id or a non-blank name) or tags for the same line are **refused**
  (`import_counterpart_with_payee_or_tags`; `import_counterpart_with_category` before M2-S11),
  never silently dropped; all carry `line` (from 1) and
  `account_id`. Lines that are not created ignore the choice, like payees and tags. A chosen
  account in another currency also takes the amount in its currency
  (`ImportCommitRequest.counterpartAmounts`, opposite sign to the line,
  `import_missing_counterpart_amount` when missing); between a foreign-currency account and a
  main-currency one, that amount is also the transfer's main amount and, when not given, comes from
  the line's. The review does not rely on that default: it starts the field with the line's converted
  value and, once the user empties it, counts the line as missing an amount and blocks "Importar",
  since the main-currency field is hidden there. The undo treats the recorded account as the import's own: another real account on that side
  counts as transferred, an Income/Expenses part as edited. The other bank's statement imported
  later finds the movement as a *possible duplicate* (the transfer is not an import into that
  account), skipped by default; `link` does not apply (no Income/Expenses side to move). When the
  other bank was imported first, its entry is linked instead (*Transfer pairs and links*). The
  review lists, for the picker, the accounts of the transfer form (open, visible, non-placeholder assets and liabilities, never the
  target), labelled "Veio de" / "Foi para"; while a line has an account, its payee, tags,
  "remember", suggestion and rule offer are hidden and not sent, and removing the account brings
  them back.
- **Proposed other account** *(Decided, M10-S2, 29/11/2026)*: `PlannedLine.Transfer`
  (`ImportPlanLine.transfer`: `{accountId, source, ruleId, ruleName}`) is set only on a `new` line
  with a non-zero amount that matches no forecast; the line's payee, tags and suggestion stay what
  it gets as an ordinary entry. Source `rule`: a transfer rule wins the line
  (`tags-categorization.md`) and the review **fills it in** ("Regra: <nome>"). Source `history`,
  only when no rule at all matches: the newest `created` line of an active batch of the account with
  the same description (folded) and direction, among those whose transaction still exists, whose
  transaction is **now** a two-split transfer between the account and an open, visible,
  non-placeholder account; the review only **offers** it ("Sugestão", "Usar"). Reading the
  transaction as it stands covers a chosen counterpart, a link made by either bank's import and a
  later edit, and an undone or deleted import stops counting. A proposal is never written by itself:
  `Commit` takes only `counterparts`. `SuggestLines` answers `transfer` too, for a rule created in
  the review; the caller applies it to eligible lines. An alias action proposing the account is not
  built.
- **Installment markers** ("Parcela 3/10") are kept in the raw description in M2 and parsed in
  M4-S3 (the importer is generic, so no per-source parsing).

### OFX as exported by Nubank *(pinned from anonymized samples, 22/10/2026)*

Fixtures: `testdata/importers/ofx/nubank-account.ofx` and `nubank-card.ofx` (invented data, real
structure). What the generic importer must handle:

- **OFX 1.02 SGML** with `OFXHEADER:100`, `DATA:OFXSGML`; leaf tags are closed here, but the
  parser must not depend on it. LF line endings, no BOM.
- **Two encodings in the same bank**: the account file is `ENCODING:UTF-8` / `CHARSET:NONE` with
  accents and `•` (masked document digits); the card file is `ENCODING:USASCII` /
  `CHARSET:1252`. Encoding comes from the header, UTF-8 assumed when absent, Windows-1252 as
  fallback.
- **Dates** `YYYYMMDDHHMMSS[-3:BRT]`, always midnight. The date part is the calendar date; no
  timezone conversion moves a line to another day.
- **Account file** (`STMTRS`): `BANKID` 0260, `BRANCHID`, `ACCTID` such as `0000001-1`,
  `ACCTTYPE=CHECKING`; ascending date order; positive `LEDGERBAL`; a non-standard `BALLIST` block
  to ignore. **Card file** (`CCSTMTRS`): no `BANKID`, `ACCTID` is a UUID; descending date order;
  purchases negative and payments/refunds positive; negative `LEDGERBAL` (amount owed).
- **`MEMO` carries all the meaning** and there is no `NAME`. Pix lines embed counterparty,
  document (masked) and bank (`Transferência enviada pelo Pix - NOME - ••• - BANCO (0260)
  Agência: 1 Conta: ...`), sometimes with runs of spaces. Card lines are merchant names, optionally
  with a ` - Parcela 2/6` suffix; IOF appears as `IOF de "X"` and `IOF de volta de X`.
- **`FITID` reuse**: IOF lines repeat the `FITID` of their purchase, a refund reused the `FITID`
  of an installment, and the **card payment has the same `FITID` in the account file
  ("Pagamento de fatura") and in the card file ("Pagamento recebido")**. The last one allows
  linking both sides as a transfer; the others forbid trusting `FITID` alone.
- **Identical repeated lines** (three tolls of 5,40) exist; they must not collapse.
- Interpreting the memo (payee, document, bank) belongs to M2-S6, not to the parser.
- **Payees from the description** *(M2-S6, as built)*: `importers.CleanDescription` reads a raw
  description with an ordered, data-driven table of regular expressions (`cleaningRules` in
  `internal/importers/cleaning.go`; supporting another wording is adding a line): the debit and
  boleto prefixes are stripped, a Pix memo yields counterparty name, **masked** document and bank
  (a document the file gives in full is dropped), `IOF de "X"`, `IOF de volta de X` and
  `Estorno de "X"` yield X, the installment suffix goes away, an all-caps name becomes title
  case, and own-money movements (Resgate RDB, Pagamento de fatura...) yield no name. The raw
  description is never altered. `Plan` proposes a payee per line: (1) the best matching alias,
  else (2) the payee that already has the cleaned name (`existing`), else (3) a `new` payee with
  that name; `PlannedLine.Payee` carries source, payee, the pattern "remember" would save and the
  Pix bank and masked document. Aliases are compared with `bookkeeping.MatchKey` (the fingerprint
  normalization plus removal of the installment suffix) against the raw description **and** the
  cleaned name, so one alias covers a purchase, its installments, its IOF and its refund. Overlaps
  resolve deterministically: `equals`, then `starts_with`, then `contains`; then the longer
  pattern; then the older alias (`importers.ResolveAlias`). Proposals are suggestions:
  `Commit` applies only the `PayeeChoices` it receives (existing payee by id, or a name that
  reuses or creates the payee), and with `Remember` saves an `equals` alias on the cleaned name
  (an existing alias of the same text is pointed at the new payee). Only lines that are created
  get a payee. `import_lines.assigned_payee_id` records it, so the undo's "edited since import"
  check (`planUndo`) counts only a payee that differs from the assigned one; the same field is
  where S7 should record rule-assigned tags. Deleting a payee deletes its aliases; merging
  moves them (and the assigned-payee records) to the surviving payee; deleting an alias never
  touches transactions.

#### Anticipated installments in the Nubank card OFX *(from a real file, 24/10/2026; fixture `nubank-card-anticipation.ofx` is invented)*

When the user anticipates installments in the app, the card file shows: **one debit per anticipated
installment, at full value, "<merchant> - Parcela n/N", dated the day of the anticipation** (so a
March installment can arrive in August), and the discount **apart**, as one credit per purchase,
"Desconto Antecipação <merchant>", with no installment marker and sometimes a truncated merchant
name. Two purchases of the same merchant anticipated the same day yield two discount credits that
the text alone cannot tell apart. Consequences for M4-S3 and M4-S7 are in the backlog; the
fixture only pins the shape (`TestNubankCardAnticipation`). The real file is kept in
`local/samples/` (git-ignored).

### Mercado Pago sources *(findings from real files, 23/10/2026; importers are M2-S12 and M2-S13)*

Mercado Pago does **not** offer OFX. The account statement is exported as CSV, XLSX or PDF
(Saldos e extratos > Gerar extrato da conta, about 31 days per file per the vendor), and the credit
card invoice only as PDF. Real samples stay in the git-ignored `local/samples/` (`.gitignore`
blocks `*.csv`, `*.xlsx` and `*.pdf` outside `testdata/`); fixtures are synthetic, in
`testdata/importers/mercadopago/`. Nothing below is a value from a real file.

**Account statement (CSV, M2-S12)**
- ASCII, no BOM, `;` separated, LF or CRLF. Line 1 `INITIAL_BALANCE;CREDITS;DEBITS;FINAL_BALANCE`,
  line 2 its values, line 3 empty, line 4
  `RELEASE_DATE;TRANSACTION_TYPE;REFERENCE_ID;TRANSACTION_NET_AMOUNT;PARTIAL_BALANCE`, then one
  movement per line.
- Dates `DD-MM-YYYY`, no time. Decimal comma; `TRANSACTION_NET_AMOUNT` is signed (minus for
  outflows). No thousands separator was seen, but no value of 1,000 or more was seen either: the
  parser accepts both `1234,56` and `1.234,56`.
- `REFERENCE_ID` has 12 to 13 digits and was unique within the sample; global uniqueness is not
  assumed (the `FITID` lesson of M2-S2): deduplication uses the M2-S3 rules.
- `TRANSACTION_TYPE` is free text with a trailing space and includes the counterparty name for
  Pix. Seen: `Rendimentos` and `Pix enviado <name>`. Not seen yet: Pix received, bill or card
  payments, refunds, transfers, amounts of 1,000 or more (covered by presumption and by tests on
  the synthetic fixture).
- No account identifier and no explicit period in the file: period = min and max `RELEASE_DATE`;
  statement balance = `FINAL_BALANCE` at the last movement date.
- Integrity checks (a failure **blocks the import** with a typed error naming the line): initial +
  sum of movements = final; credits + debits = sum; `PARTIAL_BALANCE` chain (first = initial +
  amount, then previous + amount). Zero movements yields the existing "no transactions" error.
- Error codes (M2-S12 as built): `mercadopago_invalid_header`, `_invalid_line`, `_invalid_date`,
  `_invalid_amount` and `mercadopago_integrity` (param `check`: `balance_chain`, `initial_final`,
  `credits_debits`). The source is registered as `mercadopago`; its account kind is bank (no wallet
  kind exists). Cleaning table: `Pix enviado/recebido <name>`, Pix refunds, `Rendimentos` (kind
  `yield`, no payee) and `Pagamento de/da fatura ...` (internal, no payee).
- The XLSX (every cell stored as text) and the PDF (a rendering) carry the same data as the CSV
  and are out of scope.

**Credit card invoice (PDF, M2-S13)**
- Text-based PDF (7 pages in the sample), no images, no OCR. With raw content-order extraction a
  movement is one line `DD/MM <description> R$ <value>`; default extraction emits the columns as
  separate blocks, so rows are rebuilt by position or content order.
- Sections per card: header `Cartão Visa [************NNNN]` (last 4 digits = external account
  identifier; physical and virtual cards can share an invoice and map to one account), columns
  Data | Movimentação | Valor em R$.
- Header and summary fields: Fechamento da fatura, Próximo fechamento, Vencimento, Total da fatura
  de <month>, Limite total / utilizado / disponível, Resumo da fatura (Pagamentos e créditos
  devolvidos, Juros do mês anterior, Multas por atraso), per-card totals, and fixed explanatory
  text about rotativo, IOF and installment rates (ignored).
- Hard parts: no year on transaction dates (inferred from the closing date; a December purchase on
  a January invoice belongs to the previous year); **no sign on amounts** (direction inferred from
  the description: payments, reversals, "estorno" and "devolução" are credits) and **validated**
  against the invoice total (purchases + charges - payments and credits = total; a mismatch blocks
  the import; as built, the total also carries the previous invoice's total, see *Card invoice
  importer as built*); no `FITID` (fingerprint with occurrence index); installments stay in the raw
  description ("Parcela X de Y", parsing is M4-S3); charges (juros, IOF, multa) as lines or
  summary-only are decided and documented by M2-S13.
- **PDF library** *(Decided 23/10/2026 by the M2-S13 spike)*: `github.com/ledongthuc/pdf`, see
  *Backend stack* (choice, version, license, rejected candidates).
- The invoice payment line is linked to the bank-side payment (M2-S12 fixture) with the transfer-pair
  logic of M2-S3, extended for files with no common `FITID` (see *Transfer pairs and links*).

**Card invoice importer as built (M2-S13, 23/10/2026)**
- Source `mercadopago-card` (display name "Mercado Pago", same package as the CSV importer), account
  kind credit card; the S3 wrong-kind rule applies as is.
- **Layout findings** (from the real invoice, checked locally; no values recorded): every glyph is
  its own text run (Type0 fonts), the space glyph decodes to U+FFFD, and rows rebuilt by baseline
  read `DD/MM <description> R$ <value>`. Page 1 holds the summary in two columns; the movements
  start under "Movimentações na fatura" with a block of payments (no card header) followed by the
  card sections, each `Cartão Visa [************NNNN]` + `Data Movimentações Valor em R$` repeated on
  every page it continues on, closed by `Total R$ <value>` (the section's debits minus credits).
  **"Total da fatura de <month>" in the summary is the previous invoice's total** (the month named
  is the previous one, the one the payment line pays); the invoice's own total is the summary's
  `Total R$`. The summary obeys: previous total − Pagamentos e créditos devolvidos + Consumos de
  DD/MM a DD/MM + Tarifas e encargos + Juros do mês anterior + Multas por atraso = Total.
  "Fechamento da fatura", "Próximo fechamento" and the limits are on a later page; "Vencimento:"
  heads every page.
- **Reading**: rows are grouped by baseline (tolerance 0.35 × font size) and ordered by X, a space
  is added for a gap wider than 0.25 × font size, U+FFFD reads as a space. A small state machine
  reads movements only inside movement tables (from a card or column header to the card's
  `Total`), and the summary total only between "Resumo da fatura" and its `Total`; labelled fields
  (first occurrence wins) are matched anywhere else, so the rates and a dated hint with an amount
  in the explanatory text are never lines. `Detect`: 0 for a non-PDF, 95 for both markers ("Resumo
  da fatura", "Movimentações na fatura") and a card header, 60 for both markers, 10 for any other
  PDF (also an unreadable one), so `Parse` explains why it cannot read it instead of "unknown
  format" (it is the only PDF importer).
- **Dates**: the year is the closing date's, or the year before for a month after the closing
  month; an impossible day (31/02) is an error. The period runs from "Consumos de DD/MM" (else the
  first line) to the closing date (or a later line); the statement balance is **minus the summary
  total at the closing date** (a card's debt is negative). The external account identifier is the
  first card section's last four digits; every section's lines go into one statement.
- **Direction rules** (amounts carry no sign), case-insensitive, accents optional; a credit lowers
  the card's debt (positive amount), everything else is a debit (purchases, installments
  "Parcela X de Y", IOF, juros, multa, tarifa, anuidade): description starts with `pagamento`
  (invoice payment, payment received) or `crédito` (issuer credit) or `cancelamento`; or contains
  the word `estorno`/`estornado(a)`, `devolução` or `reembolso`; or a minus is printed by the
  amount. The checks below catch a wrong guess (credits must equal "Pagamentos e créditos
  devolvidos").
- **Charges decision**: the summary charges (Tarifas e encargos, Juros do mês anterior, Multas por
  atraso) may or may not have lines (the sample had all three at zero; the IOF of an international
  purchase is expected as a line). The debit lines beyond "Consumos" must equal the sum of some of
  the three charges (combinations tried from none to all, fewer charges as lines first): those are
  ordinary debit lines; the rest are **summary-only**: validated, never invented as lines, and
  returned as information (`CardInvoice.SummaryOnlyCharges`) for the review. The ledger's card
  balance then differs from the statement balance by them (and by the previous invoice if it was
  never imported), which the balance check of the plan shows.
- **Integrity checks** (all before anything is returned; a failure blocks the import with
  `mercadopago_card_integrity`, params `check`, `expected`, `found` in centavos, plus `card` for
  `card_total`), in order: `card_total` (each section's lines, debits − credits, = its printed
  `Total`), `credits` (credit lines = Pagamentos e créditos devolvidos), `debits` (debit lines =
  Consumos + the charges that are lines; `expected` is Consumos + all three charges), `summary`
  (the summary equation above). Zero movements: `import_no_lines`.
- **Error codes** (params): `mercadopago_card_unreadable` (`reason` = `not_pdf` | `encrypted` |
  `corrupt`), `mercadopago_card_no_text` (no text layer; no OCR), `mercadopago_card_layout`
  (`missing` = `markers` | `closing_date` | `total`), `mercadopago_card_invalid_date` (`page`,
  `row`, `value` for a movement, where `row` is the rebuilt row on the page, top to bottom, from 1;
  `field` = `closing_date` | `next_closing_date` | `due_date` and `value` for a header date),
  `mercadopago_card_invalid_amount` (`page`, `row`, `value`), `mercadopago_card_integrity` (above).
- **Service contract**: `StatementInfo` (from `ImportService.Read` and `Plan`) gains
  `cardInvoice: ImportCardInvoice | null`, set only for this source: `closingDate`,
  `nextClosingDate`, `dueDate` (YYYY-MM-DD or empty), `total`, `previousTotal`,
  `paymentsAndCredits`, `purchases`, `fees`, `interest`, `lateFees` (positive centavos as printed),
  `limitTotal` / `limitUsed` / `limitAvailable` (centavos or null; the total is used + available
  when not printed with a value), `cards: {last4, total (centavos or null), lineCount}[]`,
  `summaryOnlyCharges: {kind: "fees" | "interest" | "late_fees", amount}[]`. Nothing else in the
  contract changed; the file is still sent as bytes.
- **Cleaning (S6)**, table lines: `Estorno|Devolução|Reembolso [de|da|do] <name>` (refund,
  merchant as payee), `IOF ...` without a quoted merchant (kind `iof`, no payee), `Juros|Multa|
  Encargo(s)|Tarifa|Anuidade ...` (new kind `charge`, no payee); the payment `Pagamento da fatura de
  <mês>/<ano>` was already `internal` (no payee). The installment suffix removed from a payee name
  now also covers ` Parcela X de Y`.
- **Fixtures**: `testdata/importers/mercadopago/card-invoice.pdf` (two cards, payment, refund,
  devolução, installment, IOF line, summary-only interest, repeated purchase, amount of 1,000 or
  more, a section continued on the next page, columns drawn as separate blocks, decoys in the
  explanatory text) and `card-invoice-year-boundary.pdf` (December purchases on a January invoice),
  written by the generator in `internal/importers/mercadopago/cardfixture_test.go` (minimal PDF
  writer, Courier, deterministic; `go test ./internal/importers/mercadopago -run
  TestCardFixturesAreUpToDate -update` rewrites them, and the test fails if they drift).
