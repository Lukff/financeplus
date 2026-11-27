# Technical decisions: Cards, installments and schedules

> Part of [`technical-decisions.md`](../technical-decisions.md) (index, stack and core data model).
> Changes get a row in [`changelog.md`](changelog.md).

### Card statements as built *(M4-S1)*

- A statement is named by its **closing month** (`YYYY-MM`) and holds (previous closing, closing]:
  the day after the previous closing up to and including its own closing date; a purchase on the
  closing day stays in the statement that closes that day. A closing or due day of 29 to 31 means the
  last day of shorter months. The due date is the first due day after the computed closing (a due day
  before the closing day falls in the next month).
- `card_statements` rows hold only what an imported invoice stated (`closing_date`, optional
  `due_date`; unique per card and closing month). They win over the computed dates and move the
  neighboring periods. `importers.Commit` writes them when the file has a card invoice summary and the
  account is a credit card; the statement shows "O banco fechou esta fatura em <data>" when the stated
  closing differs from the computed one.
- Totals: the sum of the card's posted splits whose transaction also has an Income or Expenses split
  (purchases, refunds, fees), in the card's natural sign. A transfer into the card (a payment) and an
  opening balance have no such split and never count. Forecast splits are summed apart
  (`forecast`, `forecastCount`, `forecastUnknown`).
- The open statement is the one whose closing date is today or later; previews list the months after
  it that have forecasts (up to 12), closed statements the earlier months that have any transaction.
- The Go core never reads the clock: services pass today's date (`CardService`, `HomeService` use an
  injectable `now`), and the mock bindings read `window.__mockToday` when set.

### Card statement payments as built *(M4-S2)*

- `card_statement_payments` links a transfer into the card to the statement (card and closing month)
  it pays: one row per transaction (`transaction_id` unique), several rows per statement for partial
  payments; deleting the transfer removes its row. A payment is an ordinary transfer, so it never
  counts in any statement's total and it can be dated after the statement's closing date (it is
  listed with the statement it pays, not with the cycle it falls in).
- A statement's `PaymentState` is `paid` when the linked payments cover its total, `partial` when
  they cover less (`Remaining` is what is left); paying more is allowed and shows as a credit
  (`Remaining` negative). Nothing links on its own: the transfers that look like a payment (a
  positive split on the card, no Income/Expenses split, from an asset account, dated from the closing
  date to 45 days after the due date) are only suggested, and the user links them.

### Installments as built *(M4-S3)*

- A plan (`installment_plans`: card, purchase date, count, total, description, payee, ended, plus its
  tags) ties one transaction per installment, each in the statement it is billed in
  (`transactions.installment_plan_id`, `installment_no`). The first installments are **posted** when
  their date is today or past, the others are **forecast**. Description of each: "<name> - Parcela
  n/N". The total is split in centavos with the remainder on the first installment. Dates come from
  `cards.InstallmentDates`: the purchase date, then the same day of the next months clamped to the
  month, moved into the statement the card's closing day assigns when it would land elsewhere.
- **Anticipation** (modeled on the Nubank file): the chosen forecast installments become posted at
  their **full value** on the anticipation date (they leave the future statements and enter the one
  of that date); the bank's discount is a **separate transaction of the plan** with no installment
  number, a credit on the card against Expenses with the plan's tags and payee ("Desconto
  Antecipação <name>"). It cannot be undone through the plan; deleting the transactions is the way
  back.
- **Resize** rewrites only the forecast installments (the remaining total is the new total minus
  what is posted, split among the numbers not posted, up to the new count); a posted installment
  beyond the new count is refused. **Edit** changes forecast installments only. **Cancel** deletes the
  forecast ones and marks the plan ended. **Group** turns posted card purchases into a plan: the
  numbers and count come from consistent markers in the descriptions, else the lines are numbered by
  date; missing installments can be created as forecasts. **Detach** takes one transaction out and
  renumbers the rest by date. Changing the card's closing or due day moves the forecast dates.
- **Generated descriptions follow the plan** *(T7, 14/11/2026)*: after an operation that renumbers or resizes a
  plan (detach, resize, group), every installment whose description still has the generated form
  "<plan description> - Parcela n/N" (any numbers, so a stale one is fixed too) is rewritten with its current
  number and count, in the same DB transaction. Any other text (edited by the user, the bank's own wording of
  an imported installment) is never touched. Cancel, edit and anticipate do not renumber, so they leave the
  text alone. No migration rewrites old data. The rule is `isGeneratedDescription` in Go and
  `refreshedDescription` in `frontend/src/lib/installments.ts` for the mocks.
- One parser for the marker, `internal/installment`; it never reads a bare "3/10" without the word.

### Scheduled transactions as built *(M4-S6)*

- A schedule is the template of one entry (`kind`, from, to, description, payee, tags, the amount and
  its state: **fixed**, **estimated** or **unknown**), a rule (`schedule.Rule` as JSON, with `Start`,
  `Until`, `Count`), an adjust mode and a paused flag. Its occurrences are forecast transactions
  (`transactions.schedule_id`, `schedule_nominal` = the date the rule gave, the transaction's own date
  being the adjusted one). One transaction per (schedule, nominal date) (unique index); a forecast
  whose amount is unknown has NULL split amounts and posts only with a real one.
- **Generation:** 12 months from today (`ScheduleHorizonMonths`), from the day after
  `generated_through`, never before today on the first run (a schedule created late does not flood the
  list with overdue entries), skipping nominal dates already there or skipped. The ledger tops up
  when it opens and the Agendados screen does too; it writes only when something is due.
- **Edit** regenerates from today: scope `next` rewrites the forecasts from today on, `all` also the
  overdue unrealized ones (recreated on their own dates); realized transactions are never touched.
  **Skip** removes the occurrence for good (`scheduled_skips`); **delete one** only removes it (a later
  edit generates it again). **Pause** removes the forecasts from today on, **resume** generates them
  again; **delete** removes the unrealized forecasts and detaches what was realized.
- **Realize** sets the real date and amount on both splits and posts it, keeping the link. An unknown
  amount counts as the average of the last 3 realized occurrences in lists
  (`ScheduleEstimate`).

### One-off forecasts as built *(M7-S1 to M7-S4)*

- A **one-off forecast** is a forecast transaction with neither `schedule_id` nor
  `installment_plan_id`: something planned to happen once. No schema change. It is written from the
  entry form (`EntryInput.Forecast`, `AmountState` fixed, estimated or unknown; unknown leaves both
  splits NULL), for an expense, an income or a transfer, always with two splits; its kind is read
  from its accounts (an Expenses split, an Income split, or two real accounts).
- **Actions** are the occurrence ones (`forecastOrigin` accepts a schedule's occurrence or a one-off
  and refuses installments): realize, update one (amount, date, tags), and skip or delete one, which
  for a one-off are the same plain delete (there is no rule to bring it back).
- **Edit** through `UpdateTransaction` keeps it a forecast (the amount kind can change); with
  `Forecast` off the edit posts it. A posted entry never becomes a forecast (`invalid_status`), and a
  schedule's occurrence is refused there (`transaction_not_simple`).
- **Lists:** `ListScheduleForecasts` (Home upcoming) and the import candidates (same date window
  and tolerance) include them; the Contas fixas due list (`DueForecasts`) leaves them out. Cash flow
  and statement previews already read any forecast. Promotion and its undo restore one as it was. An
  unknown one counts as zero (it shows as pending without an amount).
- **Created** from `Novo lançamento` with the "Previsto" switch (new entries only; installments are
  hidden while it is on). The switch, "O valor é", "Data prevista" ("Em 1 semana" by default) and
  "Salvar previsto" are in the `QuickEntry` README of the Pomar.
- **Planejar › Avulsos** (`ScheduleService.OneOffs(tagId)`) lists every one-off, oldest first, with
  the overdue ones in their own group, its tags and its real account (the one paid from, or into for
  an income). A tag filter (the tag and its descendants) adds "Total previsto" (expenses minus
  incomes; transfers and unknown amounts count as zero, the unknown ones counted apart) and "Já
  confirmado com a tag" (the posted Income/Expenses splits with the tag). Row actions are
  `ForecastActions` with `oneOff`: no "Pular esta", "Excluir esta" reads "Descartar", and the pencil
  is "Editar previsto", which opens `Novo lançamento` on the one-off (`forecastEntryForm` reads the
  two splits; "Previsto" shows on, and turning it off posts the entry). The transaction details
  offer the same edit for a one-off.
- **Overdue:** a one-off whose date passed stays a forecast until confirmed or discarded. Home's
  upcoming card adds the one-offs of the next 30 days (`OneOffs`), overdue and unknown amounts
  included, linked to Avulsos; its "Resolver" leads to Avulsos when the oldest overdue entry is a
  one-off. The register's forecasts show an "Atrasado" badge on any overdue one, and its one-offs
  take the row actions.

### Forecast entries *(Proposed)*

Scheduled and installment occurrences are stored as transactions with `status = 'forecast'`.
A forecast split may have an **estimated** amount (`amount_estimated = 1`) or **no amount**
(`NULL`) for variable bills; posted transactions always have amounts (idea from
`finances-core` pending transactions, where account, amount and date were optional).
Projections use the estimate, or the average of the last occurrences when the amount is null.
They are excluded from balances and realized figures, and included in projections and
statement previews. Matching an imported line **promotes** the forecast to `posted` (updating
amount/date if they differ) instead of creating a new transaction. Scheduled occurrences are
materialized for a rolling horizon (e.g. 12 months) and regenerated when the template changes.

### Installment accounting *(Decided 24/10/2026)*

Each installment is its own transaction (`Expenses` debit with the purchase's tags, card
Liability credit) dated in its
statement cycle; the plan links them. Spending is recognized per installment, matching the bank
statement and making monthly budgets reflect what is billed. The alternative (whole purchase as
a liability on the purchase date, future installments reducing it) is stricter accrual but
diverges from the statement. **The user chose the first model on 24/10/2026.**

## Recurrence rules *(Decided: semantics from `finances-core`; Proposed: storage)*

- **Semantics** ported from `finances-core`'s scheduler (`dia mês` format). Day part: any day,
  list of days (negative = counted from month end), every N days, set of weekdays, set of
  weekdays with occurrence numbers (`-4..4`, negative = from month end). Month part: any month,
  list of months, every N months anchored to a reference date (the last occurrence).
  Constraint kept: "every N days" only combines with "any month".
- Days that do not exist in a month (e.g. `31` in April) are **skipped**, as in `finances-core`;
  "last day of the month" is expressed with `-1`.
- **Storage:** the rule is stored **structured** (JSON column validated by Go types), not as the
  raw string. The textual `dia mês` syntax is kept as a serialization format for tests, logs and
  debugging; the UI builds rules through forms ("every month on day…", "the last … of…").
- **Business-day adjustment** per scheduled transaction: `none` | `previous` | `next`. Applied
  after the rule generates the nominal date. The nominal date is kept so that the next
  occurrence is computed from the rule, not from the adjusted date.
- **Weekends only (T5, replaces the holiday calendar of M4-S5):** a nominal date that is a Saturday
  or Sunday is adjusted; holidays are not considered. GnuCash, Actual Budget and Firefly III offer
  the same weekend rule and none handles holidays, which are regional and need yearly upkeep.
- **As built (M4-S4):** `Rule{Day, Month, Start, Until, Count}`; interval parts take an
  **anchor** (the last occurrence, both directions on the grid; empty means "after the period's
  start", or `Start` when set); `Start` is inclusive and `Count` is numbered from it; dates are
  `YYYY-MM-DD` strings; weekdays are 1 = Sunday ... 7 = Saturday as in `finances-core`; day 0 and
  occurrence numbers outside -4..4 are refused (the old regexes let day 0 through).
- **As built (T5):** `internal/schedule/businessday` (`IsBusinessDay`, `Adjust(nominal,
  none|previous|next)`; pure functions, no calendar). The holidays package, its `holidays` table, the
  Carnival setting (`meta.carnival_holidays`) and `HolidayService` are gone: migration `00019` drops
  the table and the setting, and the adjustment each schedule stores does not change. The frontend
  port is `lib/businessday.ts`.
- **Tests:** the full `finances-core` scheduler test catalog (every day, lists of days,
  negative days, weekdays, nth/last weekday, month lists, month intervals with reference date,
  duplicates) is ported to table-driven Go tests before the implementation, plus new cases for
  business-day adjustment.

## Recurrence detection *(Built in M4-S8)*

Group posted transactions by payee (or normalized description), look for regular intervals
(weekly, monthly, yearly with tolerance of a few days) and stable amounts (tolerance for
variable bills), require at least 3 occurrences. Results are suggestions; the user confirms to
create a scheduled transaction and link past occurrences.

**As built (M4-S8):** `schedule.Detect` over the posted two-split transactions between a real account
and an Income or Expenses account that no schedule or installment plan owns. Groups: payee (or the
folded description) and kind. Needs 3 occurrences. Weekly: gaps of 6 to 8 days; monthly: one per
consecutive month with the day within 4 days of the lower median (clamped to short months), a series
that is always the last day becomes `-1`, dates that moved forward or backward from the nominal day
suggest the `next` or `previous` adjustment, else the same nth weekday every month; yearly: gaps of
365 days within 4. Amounts within 3% of the median are `fixed`, otherwise `estimated` with the
average. A series whose last occurrence is older than 14 days (weekly), 45 (monthly) or 400 (yearly)
counts as ended. Dismissals (`schedule_suggestion_dismissals`) are keyed by group and interval and
reversible. Creating a schedule from a suggestion links the past charges (`schedule_id`,
`schedule_nominal` = their own date) without changing them.
