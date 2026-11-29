# GnuCash statement import study

> Reference study from the item in [backlog.md](backlog.md) (requested 13/11/2026), completed 28/11/2026
> and revised the same day against the GnuCash source (see *Sources and verification*).
> This document records findings and candidate stories for future prioritization; it is not committed scope.

## 1. GnuCash 5.x import architecture and supported formats

GnuCash separates statement importing into two layers: format-specific readers (`gnucash/import-export/{ofx,csv-imp,qif-imp,aqb}`) that parse files into provisional transactions and hand them off to a shared review and matching engine, the **Generic Import Transaction Matcher** (`import-backend.cpp` and `import-main-matcher`). (`qif-imp` also runs a dedicated pre-processor to map accounts, categories, and cross-file transfers before entering the matcher.)

| Format / Source | GnuCash module | Capabilities and behavior | Relevance to FinancePlus |
|---|---|---|---|
| **OFX / QFX** | `ofx` (via `libofx`) | Reads SGML (1.x) and XML (2.x); supports `STMTRS` (bank), `CCSTMTRS` (credit card), `INVSTMTRS` (investments), and multiple statements/accounts in one file. Stores `ACCTID` on the account and `FITID` (`online_id`) on the split. Combines `NAME` and `MEMO` when both carry distinct text. | **High** — primary bank/card export in Brazil and the US; our gaps vs. `libofx` show up in non-Nubank banks (see Candidate 2). |
| **CSV with column mapping** | `csv-imp` | Configurable assistant: delimiter (`,`, `;`, tab, fixed width), encoding, header/footer rows to skip, date format (`D-M-Y`, `Y-M-D`, `M-D-Y`), number format (`1.234,56` vs. `1,234.56`), single signed amount (`Amount` / `Amount (Negated)`) or paired `Deposit` / `Withdrawal`, optional columns (`Num`, `Notes`/`Memo`, `Transfer Account`, `Transaction ID`), multi-split mode, and saved named presets. | **Very high** — universal fallback for banks and brokerages that do not offer OFX or export poor OFX. |
| **QIF** | `qif-imp` | Legacy Quicken text format (`!Type:Bank`, `!Type:CCard`, `D`/`T`/`P`/`M`/`L`/`S`/`$`/`E` lines). No unique transaction ID, no currency declaration, ambiguous date formats. | **Low for statements** (rare in modern banks); **medium only for one-time migrations** from legacy software. |
| **MT940 / MT942** | `aqb` (AqBanking) | SWIFT text standard (`:60F:`, `:61:`, `:86:`, `:62F:`); MT940 is end-of-day, MT942 is intraday. Corporate/European legacy being phased out. | **Very low** — rarely offered to retail users in Brazil or the US. |
| **CAMT.053 / CAMT.052** | `aqb` (AqBanking) | ISO 20022 XML bank-to-customer statement formats, replacing MT940 across Europe/SEPA. Rich structured metadata (IBAN, end-to-end IDs, counterparty). | **Low today** — only relevant if an EU/SEPA account without OFX/CSV is ever needed. |
| **AqBanking online protocols** | `aqb` (AqBanking) | Direct online connections: FinTS/HBCI (Germany), EBICS (European corporate), OFX DirectConnect (mostly discontinued in the US), and legacy DTAUS. | **None / out of scope** — contradicts FinancePlus's offline-only, pure-Go, no-direct-bank-integration design. |

The file formats the `aqb` module reads are not listed in the GnuCash sources: it asks the AqBanking library for the available importers at run time.

## 2. Matching imported lines to transactions and accounts (vs. FinancePlus)

### Exact deduplication (`online_id`)

- **GnuCash:** Stores `FITID` (or equivalent external ID) in a hidden KVP slot (`online_id`) on the imported split. On re-import into the same account, a line whose `online_id` already exists on a split is dropped before the matcher shows it, with no message to the user. Formats without `online_id` (CSV, QIF) rely entirely on the heuristic matcher below.
- **FinancePlus (`internal/importers/pipeline.go`, [decisions/importers.md](decisions/importers.md)):** Stronger for files imported again in the same format:
  1. Never trusts `FITID` alone (banks like Nubank reuse `FITID` across purchases, IOF lines, and refunds); deduplicates by `(FITID, date, amount)` plus in-file occurrence index.
  2. For ID-less files, computes `sha256(account, date, amount, normalized description, occurrence index)` so identical same-day charges do not collapse.
  3. Surfaces duplicate counts in the review screen instead of dropping silently, and supports whole-batch undo (`UndoImport`).
- **Not covered across formats:** the same period imported as two different files whose IDs or descriptions differ (OFX, then an ID-less CSV) matches neither key, and `possible_duplicate` does not catch it either, because `db.ListManualCandidates` leaves out transactions an import into the same account created. Every line comes in as `new`. GnuCash is not a model here: its candidate search appears to skip splits that already carry an `online_id` (see *Sources and verification*).

### Existing-transaction matching (`split_find_match`)

- **GnuCash:** For lines not dropped by `online_id`, scores splits of the target account near the line's date and computes an integer score (`prob`):
  - **Amount:** exact (`+3`), within the ATM fee tolerance (`+2`; preference `atm-fee-threshold`, default 2.00), otherwise (`-5`).
  - **Date:** same day (`+3`), within `match-date-threshold` (default 4 days: `+2`), beyond `match-date-not-threshold` (default 14 days: `-5`); between the two the score does not change.
  - **Check/reference number (`Num`):** equal (`+4`), both present and different (`-2`).
  - **Description and memo, scored separately:** equal ignoring case (`+2`); the first half of the longer text matching as a prefix (`+1`).
  - **Reconcile state:** the score has no term for it. Whether reconciled splits are left out of the candidates was not verified (the match picker has a `display-reconciled` preference, on by default).
- **Default action:** three configurable thresholds, `match-threshold` (display, default 1), `auto-add-threshold` (3) and `auto-clear-threshold` (6). A best score of 6 or more selects `C` (or `U+C` when updating is enabled and proposed); no match or a score of 3 or less selects `A`; in between, the line is skipped if skipping is enabled, else `U+C` if updating is enabled, else `A`.
- **Matcher actions (`A`, `C`, `U+C`):**
  - **`A` (Add):** creates a new transaction and marks the imported split **Cleared (`c`)**.
  - **`C` (Clear):** does not create a duplicate; attaches `online_id` to the matched split and marks it cleared.
  - **`U+C` (Update + Clear):** same as `C`, and rewrites the matched transaction from the statement: date, amount, memo (when the imported one is not empty), description and notes.
- **Comparison with FinancePlus:**
  - FinancePlus is ahead on planning/credit features: matching imported lines against scheduled/one-off forecasts, installment plans (`Parcela n/N`), and anticipation discounts (`internal/importers/forecast_match.go`).
  - FinancePlus has two gaps vs. GnuCash here:
    1. A `possible_duplicate` line (a manual entry, or a transfer entered from another account's statement) can only be skipped or created. Skipping records no match: the line's external ID or fingerprint is not tied to the entry for deduplication, so a later import shows it as `possible_duplicate` again, or as `new` once the entry's date moves more than 3 days away or its amount changes. Separately, no FinancePlus import marks any split `cleared`, neither created nor matched.
    2. `StatusTransferPair` without a common `FITID` currently requires `CleanDescription == KindInternal` on both sides (`internal/importers/pipeline.go`), so a regular Pix/TED between the user's own accounts at two banks is not suggested as a transfer pair.

### Bayesian account matching (`import-map-bayes`) vs. FinancePlus rules + suggester

- **GnuCash:** Because categories and transfers are both accounts, classifying a line means choosing one destination account. GnuCash supports legacy exact-description matching (*Non-Bayesian*) and **Bayesian token matching** (`Account.cpp`, preference `use-bayes`, on by default), storing token-to-account frequency maps in KVP metadata scoped per source bank/card account; tokens come from the description, the weekday and the split memos. A destination is suggested only at 90% probability or more, a constant in the code.
  - **Known pain point:** Mutating KVP token counts on every import accumulates stale "dead wood" when accounts are renamed/deleted or early mistakes happen, requiring the `Tools > Import Map Editor` UI just to purge bad tokens. It also predicts only a single account, not multi-dimensional classification.
- **FinancePlus ([decisions/tags-categorization.md](decisions/tags-categorization.md), `internal/categorize/suggest.go`):** Explicit priority-ordered rules (with `continue_matching` and multi-tree tags) + payee history + IDF-weighted Jaccard similarity over live posted splits is deterministic, fast, self-healing when transactions are edited or deleted, and supports one tag per tree natively.
- **The one functional gap:** GnuCash's Bayesian matcher learns when a description belongs to **another real account** (recurring transfers, investments, brokerage deposits), whereas FinancePlus rules and history suggestions only target `Income`/`Expenses` tags and payees.

## 3. Candidate stories for FinancePlus

Ordered by practical value and fit with the current architecture:

1. **Generic CSV importer with column mapping and saved per-ledger profiles:**
   Fallback for any `.csv` file not claimed by a dedicated importer (`mercadopago`, etc.). Presents a short preview and column-mapping step (`Date`, `Description` from 1–2 columns, signed/negated `Amount` or paired `Deposit` / `Withdrawal`, optional `Time`, `ExternalID`, `Balance`), delimiter/encoding/header-footer skip settings, and saved named profiles in SQLite auto-suggested by header signature + remembered account. Outputs standard `StatementLine`s into `importers.Plan` / `Commit` / `Undo`.
   - Needs a rule for the cross-format case (section 2): a line with the same amount and a nearby date as one already imported into the account from another source should show as a possible duplicate.
2. **OFX parser compatibility (`NAME` + `MEMO`, multi-statement files, `CHECKNUM`/`REFNUM`):**
   - Stop discarding `<NAME>` when `<MEMO>` is present (`internal/importers/ofx/parse.go`): combine `NAME - MEMO` when both are non-empty and distinct (folded), which matters for non-Nubank Brazilian banks and USD banks.
   - Support `.ofx` files with multiple `STMTRS`/`CCSTMTRS` blocks by letting the user select which statement to import instead of refusing with `ErrMultipleStatements`.
   - Preserve `<CHECKNUM>`/`<REFNUM>` when descriptions are generic.
   - A changed description has side effects to design for: files without `FITID` imported before would get new fingerprints and lose deduplication, and the cleaning expressions (which match the whole description), payee aliases and rules would see different text. Files without `NAME`, such as Nubank's, are not affected.
3. **Match action on `possible_duplicate` + opposite-amount transfer-pair suggestions:**
   - Add a `match` action on `possible_duplicate` lines that records the line as that entry's statement line, so later imports treat it as a duplicate, optionally updating the date to the bank's date, and recorded so `UndoImport` reverts it cleanly. Decide first whether importing marks splits `cleared`; if it does, it applies to created and matched lines alike.
   - Extend `StatusTransferPair` (as an opt-in `link` suggestion) when another account has an imported line with the exact opposite amount within ±3 days still posted against `Income`/`Expenses`, even without `KindInternal`.
4. **Counterpart-account action in rules and history suggestions (follow-up to `M2-S10`):**
   Add an optional `counterpart_account_id` action (mutually exclusive with tags/payee) to `categorization_rules`, surface a "Create rule" offer when the user sets "Veio de / Foi para" in the import review, and suggest recurring counterpart accounts from `import_lines.assigned_counterpart_account_id` history.
5. **One-time GnuCash history migration (re: open question in [project.md](project.md)):**
   Not a statement importer; only worth building if migrating a real GnuCash book. The cleanest offline pure-Go path is reading `.gnucash` gzipped XML (`compress/gzip` + `encoding/xml`) or multi-split CSV export during a one-time *"Import GnuCash book"* flow: real accounts (`BANK`, `CASH`, `ASSET`, `CREDIT`, `LIABILITY`, `EQUITY`) map to FinancePlus accounts (preserving `value` and `quantity` currencies directly), while `EXPENSE` and `INCOME` hierarchies collapse to `Expenses`/`Income` splits tagged with tag trees mirroring the GnuCash account path. `RECEIVABLE`, `PAYABLE`, `STOCK`, `MUTUAL` and `TRADING` accounts still need a decision (securities are not modelled).

## 4. Not recommended (leave out of scope)

- **AqBanking and online banking protocols (FinTS/HBCI, EBICS, OFX DirectConnect):** Heavy C dependency, online, and region-specific.
- **MT940 / MT942 and CAMT.053 for now:** Corporate/European formats with little relevance to personal banking in Brazil or retail USD accounts. If an EU/SEPA account without OFX/CSV is ever needed, CAMT.053 can be added later as a small pure-Go `encoding/xml` package without AqBanking.
- **QIF for ongoing statement imports:** Strictly inferior to OFX and CSV (no IDs, ambiguous dates, no currency).
- **Opaque per-account Bayesian KVP tables and silent auto-add/auto-clear without review:** FinancePlus's explicit rules, live-history Jaccard suggester, and fast review screen with `UndoImport` avoid stale hidden state and work natively with tag trees.

## Sources and verification

GnuCash `stable` branch of [Gnucash/gnucash](https://github.com/Gnucash/gnucash/tree/stable), read 28/11/2026. FinancePlus statements were checked against this repository's code.

| File | What it supports |
|---|---|
| [`import-backend.cpp`](https://github.com/Gnucash/gnucash/blob/stable/gnucash/import-export/import-backend.cpp) | Scoring, default action, `A` / `C` / `U+C`, destination account lookup |
| [`org.gnucash.GnuCash.dialogs.import.generic.gschema.xml.in`](https://github.com/Gnucash/gnucash/blob/stable/gnucash/gschemas/org.gnucash.GnuCash.dialogs.import.generic.gschema.xml.in) | Preference defaults |
| [`Account.cpp`](https://github.com/Gnucash/gnucash/blob/stable/libgnucash/engine/Account.cpp) | Bayesian threshold |
| [`import-main-matcher.cpp`](https://github.com/Gnucash/gnucash/blob/stable/gnucash/import-export/import-main-matcher.cpp) | `online_id` drop and candidates skipping splits with one (both read through a summary, not line by line) |
| [`import-export/`](https://github.com/Gnucash/gnucash/tree/stable/gnucash/import-export) and [`aqb/`](https://github.com/Gnucash/gnucash/tree/stable/gnucash/import-export/aqb) | Module list; AqBanking provides the `aqb` formats |

**Not verified against source:** the format capabilities in section 1 (OFX, CSV, QIF, MT940/MT942, CAMT, online protocols), the `qif-imp` pre-processor, the candidate query and its treatment of reconciled splits, and the Import Map Editor pain point.
