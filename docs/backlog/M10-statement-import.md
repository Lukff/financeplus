# M10: Statement import: transfers and more formats

> Milestone archived from [`backlog.md`](../backlog.md). Stories S1 to S4 are built and were checked in the
> real window (Windows) with synthetic files on 29/11 and 01/12/2026. The definition of done is **not
> fully met**: S5 (more OFX files) is on hold until a real OFX with `NAME` and `MEMO`, or with several
> statements, exists, and the checks with real bank files (S1, S4) and one E2E (S2) are in *Open checks*
> of `backlog.md`.
> Story IDs (for example `M10-S2`) stay valid.

**Goal:** money moved between the user's own accounts is recognized on import whatever the bank, a
manual entry matched once stays matched, and more statement files can be imported.

**Status:** drafted 28/11/2026 from the [GnuCash import study](../gnucash-imports.md); S1 (TED wording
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
