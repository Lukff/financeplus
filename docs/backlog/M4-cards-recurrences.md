# M4: Cards + recurrences

> Milestone archived from [`backlog.md`](../backlog.md). Stories S1 to S8 are built and the user walked through all of them in the real Wails window on a **test livro** with synthetic fixtures (28/10/2026).
> The definition of done below is **not met as written**: the **real validations are still pending** on the user's real livro (five real recurring items, the next real statements promoting forecasts and installments without duplicates, detection suggesting a real recurrence). Open follow-ups live in `backlog.md`: T3, T4, T6, T7.
> Story IDs (for example `M4-S3`) stay valid; the progress log lives in [`../progress-log.md`](../progress-log.md).


**Goal:** the next months' card statements and bills are visible ahead of time, and a real
statement line replaces its forecast instead of duplicating it.

**Decided by the user (24/10/2026):** each installment is its own transaction in the statement
cycle it is billed in (spending is recognized per installment, as the bank bills; the whole-purchase
liability alternative is dropped). Everything below that is not marked "user" is the builder's
call, written down so it can be reviewed before work starts.

**Builds on:** `accounts.closing_day` / `due_day` and `subtype = credit_card` (schema v1, no UI yet);
`transactions.status = 'forecast'`, nullable `splits.amount` with `amount_estimated`, and the
triggers that require an amount to post (schema v1, no producer yet); `ImportCardInvoice` (closing,
next closing, due date and total from the Mercado Pago invoice); the M2 transfer-pair link for card
payments; the review pipeline `importers.Plan` / `Commit`; `PostEntry` and `PostTransaction`; the
integrity check. Not there yet and added by these stories: tables `card_statements`,
`installment_plans`, `scheduled_transactions` and `holidays` (migrations after `00010`), the columns
`transactions.schedule_id` and `installment_plan_id`, `internal/cards`, `internal/schedule`, and the
`finances-core` scheduler test catalog (the sibling folder `../finances-core` is the source).

**Dependency order:** two tracks that meet in S7.
- **Cards track:** S1 → S2 → S3.
- **Recurrence track:** S4 → S5 → S6 → S8.
- **S7** needs S3 and S6 (the two producers of forecasts) and lands last; **S8** needs S6 only.
- **Start:** S4 (pure Go, no schema) and S1 can run in parallel.

### M4 shared rules (apply to every story)

**Words in the UI (PT-BR, Paraglide, keys `cards_*`, `schedule_*`):** "cartão", "fatura" (aberta,
fechada, paga), "fecha dia", "vence dia", "Registrar pagamento", "parcela" ("3 de 10"), "Parcelar",
"Previsto", "Agendado", "Repetir", "valor estimado", "valor a definir", "dia útil", "feriado".
Never "forecast", "split", "liability", "statement", "cron", "rrule", nor any accounting term
outside the advanced splits section. Every failure says what happened, whether anything changed and
what to do next.

**Typed errors (stable codes, params):** `card_not_a_card`, `card_cycle_missing` (card has no
closing or due day), `statement_not_found`, `statement_payment_account_invalid`, `statement_payment_not_a_payment`,
`statement_payment_linked_already`, `statement_payment_not_linked`,
`installment_count_invalid` (`min`, `max`), `installment_amount_invalid`,
`installment_plan_not_found`, `installment_plan_invalid_selection`, `installment_discount_invalid`, `installment_plan_invalid_selection`, `installment_plan_has_posted` (realized installments cannot be
rewritten), `rule_invalid` (`field`), `rule_unsupported_combination` (every N days with a month
restriction), `schedule_not_found`, `schedule_has_no_splits`, `forecast_not_found`,
`forecast_not_forecast`, `holiday_duplicate`, `holiday_date_invalid`. Each has a PT-BR message and
an `errors.ts` entry.

**Forecast entries never count** in balances, the register's running balance, realized figures,
the integrity balance check, reconciliation, the Home summary or the to-review list. They show in
the register and statement views only as "Previsto" rows (muted, never selectable for batch edit)
and in projections. A forecast becomes posted only through S6 ("Marcar como realizado") and S7 (a
match on import), each inside one DB transaction through `internal/bookkeeping`, bumping
`change_counter` once.

**Forecast horizon (my call):** occurrences are materialized for the next **12 months** from today
and topped up when a ledger opens and after any change to a template. Past forecasts that were never
realized stay as "Atrasado" until the user realizes, skips or deletes them; they are never dropped
silently.

**One producer per transaction:** a transaction has at most one of `schedule_id` and
`installment_plan_id`.

---

### M4-S1: Card settings and statements by cycle

**As** the user, **I want** to say when my card closes and is due and see its faturas, **so that** I
know what the open fatura holds and what is coming.

**Acceptance criteria**
- [x] Card account creation and edit ask "Fecha dia" and "Vence dia" (1 to 31; 29 to 31 mean the
      last day in shorter months). The card-form gap noted in M1-S5 closes here. A card without
      them still works but shows `card_cycle_missing` where a fatura is needed.
- [x] `internal/cards`: pure cycle math. For a card and a date, the statement it belongs to:
      period = (previous closing, closing]; a purchase on the closing day goes in that fatura
      (my call, checked against the Nubank OFX and Mercado Pago invoice fixtures and revised if
      they disagree). The due date is the first due day after the closing. Table-driven tests:
      days 29, 30 and 31 in February and 30-day months, leap year, year change, due day before the
      closing day (due next month), purchase on the closing day and on the first day, invalid
      settings.
- [x] Statement membership is **derived from the transaction date**, not stored (the sketch's
      `transactions.statement_id` is dropped; `technical-decisions.md` is updated). `card_statements`
      holds only what cannot be derived: the **actual** closing and due dates when an imported
      invoice states them (they win over the computed ones and shift the neighboring periods) and
      the payment link (S2). Rows are created lazily.
- [x] Statement states: **aberta** (closing in the future), **fechada** (closed, not fully paid) and
      **paga** (S2). Total = sum of posted card splits in the period (purchases minus refunds;
      payments are not part of it). Open and future faturas also show the "Previsto" figure (the
      forecast rows, separate from the total).
- [x] Card screen: the card's register header gets a "Faturas" button that opens `#/contas/<id>?aba=faturas`
      (a screen of its own with a back button, instead of a tab strip over the register): the open
      fatura first with total, closing and due dates and days left, then the future ones (previews,
      up to 12 months) and the closed ones, newest first; opening a fatura lists its transactions
      with the register's columns, "Previsto" rows marked.
- [x] Home shows, per card with settings, the open fatura total and due date.
- [x] An imported card invoice (M2-S13) that states closing and due dates records them in
      `card_statements`; when they differ from the computed ones, the fatura says so ("O banco
      fechou esta fatura dia X"); no transaction is moved by it.
- [x] Go tests: cycle math table, derived membership, total excluding payments and forecasts, actual
      dates overriding computed ones, ledger isolation. Mock bindings and Playwright: set a card's
      days, the Faturas tab with open, future and closed faturas, a card without settings.

**Out of scope:** paying the fatura (S2), installments (S3), several cards sharing one limit,
moving a transaction to another fatura by hand, statement export.

**Dependencies:** M1-S4, M2-S13 (for the actual dates).

---

### M4-S2: Statement payment as a linked transfer

**As** the user, **I want** to pay a fatura from a bank account and see it as paid, **so that** the
card's debt and my bank balance both move in one step and I know which faturas are settled.

**Acceptance criteria**
- [x] "Registrar pagamento" on a closed (or open) fatura: from account (asset, default the last used for
      this card), date (default the due date, or today when past), amount (default the fatura's
      remaining total, editable for partial or rounded payments). It posts a transfer *Saiu de* the
      bank account *Foi para* the card, with no tags, linked in `card_statements`
      (`payment_transaction_id`, one row per link so several payments can attach to one fatura).
- [x] A fatura is **paga** when its linked payments cover its total; less leaves it "paga em parte"
      with the remainder shown; more is allowed (credit on the card) with a notice.
- [x] **Existing card payments link, not duplicate:** a transfer into the card account (from M2's
      "link as transfer" or typed by hand) can be attached to a fatura from its screen; the fatura
      suggests transfers into the card dated between its closing and 45 days after its due date.
      Nothing links silently.
- [x] Unlink removes only the link; the transfer stays. Deleting a linked transfer clears the link
      through the normal delete path.
- [x] The payment shows in the card's register as usual and never counts in any fatura's total.
- [x] Go tests: pay in full, partial, over, two payments, unlink, delete of a linked transfer,
      payment never in totals, invariants (two splits sum to zero, `change_counter` once). Mock
      bindings and Playwright: pay in full, partial, link an existing transfer, unlink.

**Out of scope:** paying from several accounts in one operation, scheduling the payment (S6 can
schedule a recurring transfer), interest and late fees (ordinary expenses the user records).

**Dependencies:** M4-S1.

---

### M4-S3: Installment purchases with forecast installments

**As** the user, **I want** to register a purchase in N installments and see each remaining
installment in its future fatura, **so that** I know my commitments months ahead.

**Acceptance criteria**
- [x] Model (user decision): one transaction per installment, dated in its fatura's cycle: *Despesa*
      debit (the purchase's tags and payee) and the card credit, `installment_plan_id` set. The
      first installment is **posted** when its date is today or past, the others are **forecast**.
      `installment_plans`: card, purchase date, count, total, payee, tags, description. The
      installments sum to the total; the rounding remainder goes to the **first** one (R$ 100,00 in
      3 = 33,34 + 33,33 + 33,33).
- [x] Form: the card purchase gets "Parcelar" (2 to 48) with the table of installments (date and
      amount) shown before saving; the amount is entered as the **total** or **por parcela** (a
      switch, since statements show the latter). One installment per fatura, dates from S1; a card
      without cycle settings is refused with `card_cycle_missing`.
- [x] Installment marker parsing in the importers' shared code (not per source): "Parcela 3 de 10",
      "3/10", "PARC 03/10" give (`n`, `count`) on the line; the marker leaves the cleaned payee name
      as today and the raw description is untouched. Table-driven tests with the real formats of
      the Nubank OFX and Mercado Pago fixtures.
- [x] **Installments stay related** through `installment_plan_id` (each transaction knows its plan
      and its number `n`; the plan knows its installments), visible everywhere a row appears: the
      register and fatura rows carry the "3 de 10" badge, whose click opens the plan; the details
      panel gets a "Parcelas desta compra" section listing every installment (number, date, fatura,
      amount, realizada or prevista) with each one opening its own details; the register filter gets
      "Compra parcelada" (pick a plan) to see only its installments.
- [x] **Group existing transactions into a plan** ("Agrupar como parcelas", from a selection of 2 or
      more card transactions, for example installments already imported before any plan existed):
      confirms the order, count and total, assigns `installment_plan_id` and `n`, and offers to
      create the remaining installments as forecasts. Refused (`installment_plan_invalid_selection`)
      for forecast rows, different cards or transactions already in a plan. "Tirar da compra
      parcelada" detaches one transaction without deleting it (plan total and count are recomputed
      over what is left, shown for confirmation).
- [x] Plan screen from a row: "Parcela 3 de 10" badge, the remaining installments with their fatura,
      amount paid so far and left. Editing future installments (amount, tags, payee) applies to one
      or to "esta e as próximas"; changing the count or total regenerates only the forecast
      installments (`installment_plan_has_posted` blocks touching realized ones).
- [x] **Antecipar parcelas** (user decision 24/10/2026, modeled on how Nubank bills it, see
      `technical-decisions.md`): action on the plan, pick the remaining installments (any of them,
      the form suggests the last ones), the date of the anticipation and the **discount** the bank
      gave (0 allowed). Each chosen installment becomes **posted at its full value, dated the
      anticipation day**, so it leaves the future faturas and lands in the fatura of that date (its
      `n` and the "3 de 10" badge stay). The discount is **its own transaction**, a credit on the
      card against *Despesa* with the plan's tags and payee, same date, linked to the plan
      (`installment_plan_id`, flagged as the plan's discount; it has no `n`). The plan shows
      "Desconto obtido" (sum of its discounts) and "Antecipada em <data>" on the installments.
      Irreversible like the bank's: undoing is the ordinary delete of those transactions, which
      puts nothing back (the user can regenerate forecasts with the plan edit). Several
      anticipations of one plan are allowed. Refused (`installment_plan_invalid_selection`) for
      installments already posted.
- [x] "Cancelar parcelas restantes": deletes the remaining forecast installments, keeps the realized
      ones and marks the plan ended. A refund of a realized installment is an ordinary refund.
- [x] S1 previews include the forecast installments; the register shows them as "Previsto" with the
      "3 de 10" badge, in a block of its own above the list (they never enter the running balance). Forecast dates are recomputed when the card's closing or due day changes.
- [x] Go tests: anticipation (full values moved to the date's fatura, discount linked, zero discount, two anticipations, posted ones refused), total split with remainder, dates across a year change and short months, first
      posted or forecast by date, regenerate, cancel, edit this and following, integrity (each
      plan's installments sum to its total), no forecast in balances. Mock bindings and Playwright:
      create (total and per installment), see previews, open the plan from a badge and the details panel, group imported installments, detach one, edit the following, cancel, anticipate two of four installments with a discount (installments leave the future faturas, discount shown in the plan).

**Out of scope:** matching the imported installment to its forecast (S7), prepaying a whole
fatura, interest-bearing installments (the user records the extra cost as an expense), plans
across two cards.

**Dependencies:** M4-S1.

---

### M4-S4: Recurrence rules engine in Go

**As** the developer, **I want** a recurrence engine with the proven semantics of `finances-core`,
**so that** scheduled transactions generate the right dates before any UI exists.

**Acceptance criteria**
- [x] **Tests first:** the full `finances-core` scheduler catalog is ported to table-driven Go tests
      before the implementation (every day, lists of days, negative days, weekdays, nth and last
      weekday, month lists, intervals with a reference date, duplicates, nonexistent days skipped);
      the port is checked against the source folder.
- [x] `internal/schedule`: typed `Rule` (day part: any, list including negatives, every N days,
      weekdays, weekdays with occurrence `-4..4`; month part: any, list, every N months anchored to a
      reference date), validation (`rule_invalid`, `rule_unsupported_combination`), `Next(after)` and
      `Between(from, to)` over nominal dates, an end condition (until a date or N occurrences), JSON
      (de)serialization validated by the types, and the textual `dia mês` format for tests and logs.
- [x] Pure: no database, no clock (callers pass dates), no Wails; deterministic; sanity check on
      speed (12 years of daily dates in under 50 ms).
- [x] Cases beyond the catalog: `29` in February across leap and common years, `-1` in every month,
      "last Friday" in a month with five Fridays, an interval anchored in the future, end after N
      across a year change.

**Out of scope:** holidays and business days (S5), storage and UI (S6).

**Dependencies:** none.

---

### M4-S5: Holiday calendar and business-day adjustment *(holidays removed in T5, 27/10/2026: weekend-only adjustment; the checked items below describe what was built then)*

**As** the user, **I want** bills and salary to move to a business day when they fall on a weekend
or holiday, **so that** forecasts land on the real date.

**Acceptance criteria**
- [x] `internal/schedule/holidays`: Brazilian national holidays computed in Go for any year (fixed
      dates; Easter-based: Carnival Monday and Tuesday, Good Friday, Corpus Christi; Consciência
      Negra from 2024, my call). Easter by the standard computus, tested against known dates for
      2020 to 2035.
- [x] Carnival is a **setting** (default: not a holiday for business days, my call; the user can turn
      it on), stored in `meta` so it travels with the livro.
- [x] `holidays` table and screen (Configurações > "Feriados"): user holidays with date, name, "todo
      ano" or one year; duplicates refused (`holiday_duplicate`); the list shows national and user
      holidays of a chosen year, the national ones read-only.
- [x] `Adjust(nominal, mode, calendar)` with `none` | `previous` | `next` ("manter a data", "dia útil
      anterior", "próximo dia útil"); Saturdays and Sundays are never business days; it returns the
      nominal date together with the adjusted one so the next occurrence still comes from the rule.
- [x] Go tests: computus table, each national holiday, Carnival setting both ways, adjust across a
      month and a year boundary (Dec 31 to the next business day in January), a holiday on Friday
      followed by the weekend (a chain of non-business days), user holidays yearly and one-off.

**Out of scope:** state and city calendars shipped with the app (the user adds them), half-day
holidays, per-bank calendars.

**Dependencies:** M4-S4.

---

### M4-S6: Scheduled transactions and forecast generation

**As** the user, **I want** to register what repeats (rent, salary, subscriptions, bills) and see
those entries forecast ahead, **so that** my coming weeks and months are visible.

**Acceptance criteria**
- [x] `scheduled_transactions`: name, template (description, payee, parts with accounts and tags, as
      in a normal entry), rule (S4 JSON), business-day mode (S5), start date, end condition, amount
      state per part (**fixed**, **estimated** or **a definir**), paused flag.
- [x] Form "Novo agendamento" with the same from → to model as the entry forms plus "Repetir":
      guided options (todo mês no dia…, a cada N dias/semanas/meses, nos dias da semana…, o N-ésimo
      dia da semana do mês, no último dia do mês, em certos meses, a cada N meses) built into a
      `Rule`, with a **preview of the next 6 dates** (adjusted ones marked) before saving; end:
      nunca, em uma data, depois de N vezes. No cron text or JSON in the UI.
- [x] Generation materializes forecast transactions for the horizon (shared rules), idempotent per
      (schedule, nominal date), regenerated when the template or rule changes (only forecasts not
      yet realized are rewritten; realized ones are never touched), topped up when the ledger opens.
      Pausing stops generation and, after a confirmation, removes the future unrealized forecasts;
      resuming regenerates.
- [x] Unknown amounts: a forecast with no amount shows "valor a definir" with the average of the last 3
      realized occurrences next to it (`ScheduleEstimate`, 0 when none, shown as such); the projections that
      use it are M5-S7; an
      estimated one shows "~R$ X". Realizing requires the real amount (the posted trigger).
- [x] Actions on a forecast row (register, Agendados, fatura previews): **Marcar como realizado**
      (date and amount prefilled, posts it), **Pular esta** (kept as skipped so regeneration does not
      bring it back), **Mudar só esta** (date, amount, tags; other occurrences unchanged),
      **Excluir esta**. Realized ones keep `schedule_id` for the history.
- [x] "Agendados" screen (sidebar, `#/agendados`): name, rule in words ("todo dia 5, próximo dia
      útil"), next date, amount state, paused; the **upcoming 30 days** list with overdue items
      marked "Atrasado" and the actions above. Home shows the next 5 due items and the overdue count.
- [x] Edit asks "só as próximas" (default) or "também as já previstas"; deleting a schedule removes
      its unrealized forecasts and keeps realized transactions (`schedule_id` set to NULL); a
      posted transaction is never deleted by it.
- [x] Go tests: idempotent generation, regeneration after an edit, realized ones untouched, pause and
      resume, a skip surviving regeneration, adjusted dates, unknown-amount projection, forecasts out
      of every balance and report. Mock bindings and Playwright: create (monthly on day 5, next
      business day), date preview, realize with another amount, skip, edit, pause, overdue.

**Out of scope:** matching imported lines (S7), detection (S8), reminders or notifications,
cash-flow charts (M5-S7).

**Dependencies:** M4-S4, M4-S5, M1-S5.

---

### M4-S7: Matching imported lines to forecasts and installments

**As** the user, **I want** an imported line to replace its forecast instead of duplicating it,
**so that** my statements and bills line up with what I planned.

**Acceptance criteria**
- [x] In `importers.Plan`, a new line (not a duplicate) is matched against the **forecasts of the
      same account** by: same direction; date inside a window (default ±7 days from the forecast
      date) for schedule forecasts; amount equal, or inside a tolerance (default 10%) for
      estimated ones, any for "a definir"; payee equal (also through the alias-resolved payee).
      **Installment forecasts match by the parsed marker (S3), with no date window**: same card, same
      count, same `n`, same payee and the same amount, because an anticipated installment arrives
      months before its forecast date. Defaults are my call.
- [x] Result: a `match_forecast` status with the best candidate and a confidence (`high`: payee,
      amount and date agree; `low`: otherwise); with several equal candidates the review lists them.
      **Never silent:** the review shows "Parece ser: <nome>, <data>, R$ X" with "Usar a previsão"
      (the default for `high`) and "Criar nova"; nothing merges before the user confirms the review.
- [x] Commit: "Usar a previsão" **promotes** the forecast to `posted` (date, amount and description
      from the line; tags and payee from the line, or kept from the forecast when the line has
      none), records the import line link as for a created line and keeps `schedule_id` /
      `installment_plan_id`; the line counts as `created`. Two lines never promote the same forecast.
- [x] Undo of a batch (M2-S5) **demotes** a promoted forecast back to forecast with its original
      date, amount and state if it was not edited afterwards; otherwise the existing "edited
      afterwards" refusal applies. The undo preview counts them.
- [x] **Anticipation on import** (format in `technical-decisions.md`, fixture
      `nubank-card-anticipation.ofx`): a matched installment dated far from its forecast is still
      promoted; the promoted transaction takes the line's date, so it moves out of the future fatura
      and into the current one, and the review labels it "Antecipada" when the gap to the forecast
      date is over 7 days. A line "Desconto Antecipação <loja>" (credit, no marker; recognized by
      the text and the credit sign) is proposed as the plan's **discount** (S3): counterpart
      *Despesa* with the plan's tags and payee, never as income. The plan is suggested by the
      merchant name (the name may be truncated: prefix comparison on the cleaned names) and the
      same-day anticipated installments; with several candidate plans (same merchant, same day)
      the review lists them to choose, never guessing. Without any candidate it stays an ordinary
      credit the user can assign. The discount is linked to the plan on commit and counts in
      "Desconto obtido".
- [x] Unmatched **overdue** forecasts are listed in the review summary and marked "Atrasado"; the
      import never deletes them.
- [x] An installment line with no forecast (the plan was never registered) offers "Criar
      parcelamento" from the marker: the remaining N − n installments as forecasts (S3), the current
      one posted.
- [x] Go tests: matching table (window and tolerance edges, direction, payee through alias,
      installment marker, two candidates), the anticipation fixture (installments promoted months
      before their forecast date, discounts proposed per plan, two same-merchant plans left to
      the user, truncated merchant name, no discount candidate), promote, never twice, undo and demote, refusal when
      edited afterwards, overdue list, a two-month cycle (a schedule realized by import, the next one
      still forecast). Mock bindings and Playwright: match accepted, match refused, choose among two,
      create parcelamento from a marker, anticipation with discount linked to a plan, undo.

**Out of scope:** accepting matches without a review, computing or checking the bank's discount, learning matching weights, matches across
accounts.

**Dependencies:** M4-S3, M4-S6, M2-S3 to M2-S5.

---

### M4-S8: Recurrence detection from history

**As** the user, **I want** the app to notice what repeats in my history and offer to schedule it,
**so that** I do not have to type every subscription and bill by hand.

**Acceptance criteria**
- [x] `internal/schedule` detection (pure, over posted transactions): group by payee (or the
      normalized description when there is none) and direction; at least **3** occurrences;
      intervals classified weekly, monthly or yearly with a tolerance of a few days (default ±4; the
      monthly pattern accepts a stable day of the month or a stable weekday); amounts **stable**
      (within 3%) or **variable** (suggested as estimated, with the average); ignore groups already
      covered by an active schedule and groups the user dismissed.
- [x] Each suggestion carries a confidence, the inferred `Rule`, the next expected date, the amount
      (fixed or estimated) and the past occurrences it covers. Table-driven tests with synthetic
      series: stable subscription, variable electricity bill, salary on varying business days, yearly
      fee, a payee with erratic purchases (no suggestion), two charges per month, a series that ended.
- [x] "Sugestões" tab on the Agendados screen: "Criar agendamento" opens the S6 form prefilled and
      editable (on save the covered past transactions get `schedule_id`; no amount changes) and
      "Ignorar" (remembered per ledger, reversible in the same tab).
- [x] Detection runs on demand ("Procurar repetições") and after an import a toast says how many
      suggestions there are when that number grew (with a link to the tab); the tab label carries the count; it never creates anything by itself.
- [x] Go tests: the series above, dismissal persistence, linking past occurrences, a suggestion gone
      after its schedule exists. Mock bindings and Playwright: find, create from a suggestion, ignore.

**Out of scope:** learning from dismissals, treating transfers between own accounts as bills,
suggestions across payees.

**Dependencies:** M4-S6 (M4-S7 not required).

---

### M4 definition of done

On the user's real livro: a card has its closing and due days and shows the open fatura and the next
months' previews; a purchase in installments appears in each future fatura; a fatura is paid and
shows as paga; at least five real recurring items (rent, salary, a subscription, a variable bill, a
transfer) are scheduled and appear as forecasts with business-day adjustment; importing the next
real statements promotes the matching forecasts and installments without duplicates and the undo
restores them; detection suggests at least one real recurring item. Checked by the user in the real
Wails window. Automated coverage: the cycle and recurrence table tests, the ported `finances-core`
catalog, the generation and matching Go tests, and Playwright on mock bindings.

**Status (28/10/2026):** every story S1 to S8 is built, and the user went through all of them in the
real Wails window on a **test livro** ("Teste M4") with the synthetic fixtures (details in the progress
log). The definition of done above is **not met as written**: it asks for the user's real livro, five
real recurring items and the next real statements, none of which has been tried. Holidays were taken
out (T5) and the open follow-ups are T3, T4, T6 and T7 (layout abstractions, one-month default for
Previstos, showing the schedule of a transaction, stale installment descriptions).

**Validated by the user on 12/11/2026:** the milestone is done.
