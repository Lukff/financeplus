# M2: Import + categorization

> Completed milestone, archived from [`backlog.md`](../backlog.md). Verified by the user on 23/10/2026.
> Story IDs (for example `M1-S3`) stay valid; the progress log lives in [`../progress-log.md`](../progress-log.md).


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

