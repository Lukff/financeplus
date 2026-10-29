# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M3 are archived in [`backlog/`](backlog/) (one file per milestone). M4 is detailed with acceptance criteria.
> M5 is an outline, to be detailed when its milestone starts.
> Last updated: 28/10/2026

---

## Completed milestones

Archived with their stories, acceptance criteria and notes in `docs/backlog/`:

- [M1: Ledger core](backlog/M1-ledger-core.md): stories M1-S1 to M1-S15. Only the Linux build check of M1-S1 is open.
- [M2: Import + categorization](backlog/M2-import-categorization.md): stories M2-S1 to M2-S14. Verified by the user on 23/10/2026.
- [M3: Sync](backlog/M3-sync.md): stories M3-S1 to M3-S8. Checked by the user on Windows and Linux; the detailed vault checks and a half-synced file from a real cloud folder are still open.

---

## M4: Cards + recurrences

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

## M5: Budgets + dashboards (outline)

- **M5-S1:** LayerChart setup (Svelte 5 compatible) and shared chart components.
- **M5-S2:** Monthly budgets by tag (optional account filter), copy/repeat.
- **M5-S3:** Budget vs. realized view (current month and history).
- **M5-S4:** Spending by tag tree (chosen trees) with drill-down.
- **M5-S5:** Spending by tag across trees, with overlap notice.
- **M5-S6:** Net worth over time.
- **M5-S7:** Projected cash flow (scheduled, statements, installments).
- **M5-S8:** Home dashboard with selected charts and budget status.
- **M5-S9:** Combined tag + account filters shared across reports.

---

## Technical tasks (not tied to a milestone)

- **T1: Strengthen the validation pipeline** (requested 24/10/2026; to be detailed with acceptance
  criteria before it starts). Today the checks are `go vet`, `go test`, the Vitest suite, the
  frontend type check and Playwright (`task test`, `task check`, `task e2e`). To add, all runnable
  locally with one task and repeatable in CI later:
  - **Static analysis (Go):** `staticcheck` or `golangci-lint` with a pinned, small rule set
    (errcheck, ineffassign, unused, gosimple, `sqlclosecheck`/`rowserrcheck` for the hand-written
    SQL), `gofmt`/`goimports` check, and `go mod tidy`/`verify` drift check.
  - **Static analysis (frontend):** ESLint with the Svelte 5 plugin (the runes-only rule of
    `AGENTS.md` enforced, no legacy `export let`, `$:` or stores for local state) and Prettier check;
    flag hardcoded UI strings outside Paraglide and unused i18n keys.
  - **Complexity and size:** cyclomatic and cognitive complexity limits (`gocyclo`/`gocognit` or
    the linter's equivalents; thresholds set from today's code so the gate starts green and only
    ratchets down), duplicate-code detection (`dupl`/`jscpd`) and a file-length warning.
  - **Security:** `govulncheck` (Go dependencies), `npm audit` for the frontend (production deps),
    `gosec` for the Go code (SQL built by string concatenation, weak crypto, file permissions),
    secret scanning (`gitleaks`) and a guard that no real statement, ledger database, snapshot or
    backup is staged (the privacy rule in `AGENTS.md`: `*.db`, `*.age`, `local/`, real `*.ofx`).
  - **Project invariants as checks:** a test or script that fails when a migration already applied
    is edited (hash of the shipped migration files), when a `ledger_id` column or a global
    `*sql.DB` appears, when a service returns user-facing text instead of `{code, params}`, or when
    a `Co-Authored-By`/attribution line is in a commit message.
  - **Tests as a gate:** race detector (`go test -race`) on the packages that use goroutines,
    coverage report per package with a floor that only goes up, and Playwright on the bundled
    Chromium only (never a branded browser, see `AGENTS.md`).
  - **Wiring:** one `task verify` that runs everything in a sensible order and stops at the first
    failure, a pre-commit hook for the fast subset (format, vet, lint, unit tests) and, once the
    repository has a remote runner, the same task in CI. Decide which checks block a commit and
    which only report. Record the chosen tools and versions in `technical-decisions.md` (new
    dependencies need justification there).
  - **Out of scope:** changing application behavior; fixing every finding at once (findings are
    triaged: fix, suppress with a written reason, or lower the rule).

- **T2: Code quality notes (review 26/10/2026; later revision, not a milestone).** Snapshot of
  a general evaluation. The Go core, typed errors, int64 money, session-scoped DB, Svelte 5
  runes, Paraglide, design tokens and integrity-heavy tests already match `AGENTS.md`. These
  notes are the debt to revisit; they do not change product scope. T1 is the gate; this is
  structure and evidence. Do not start a rewrite of screens or mocks in the middle of M4.

  **Judgement to keep:** trust the Go tests (especially `CheckIntegrity` after writes and the
  two-machine sync harness) more than Playwright as proof that the product is correct. E2E
  green means UI plus the in-memory mock ledger, not UI plus SQLite, goose and age.

  **Ranked for later (highest leverage first):**
  1. **Mock ↔ Go drift.** Playwright always uses `frontend/src/mocks/` (`accounts.ts`,
     `imports.ts`, plus sync/rules/tags), a second domain implementation of a few thousand
     lines. No contract test compares mock answers to the Go services. Highest risk when Go
     validation or importers change. Options when it hurts: thinner fakes, or a few Go-backed
     contract tests; not a full mock rewrite during M4.
  2. **`change_counter` on every mutating path.** `bookkeeping.inTx` is the canonical bump +
     commit. Ledger rename and open-password still `BeginTx` / `BumpChangeCounter` by hand
     (`internal/ledgers/ledgers.go`, `password_ops.go`). Sync "local changed" depends on every
     write bumping once. Later: one helper for ledger-meta writes, and a check that new write
     paths cannot skip the bump (fits T1's project-invariant checks).
  3. **Import pipeline size.** `internal/importers/pipeline.go` concentrates plan, commit,
     categorize and suggestions. Highest-churn, highest-regression file; split only when a
     story already touches it.
  4. **No lint/CI beyond `go vet`, Vitest, `task check` and Playwright.** Recorded as T1;
     start with a small pinned linter set, not every tool in that list at once.
  5. **Oversized screens.** `ImportFlow.svelte` and `Register.svelte` mix fetching, windowing,
     batch UX and dialogs. Extract when an M4 story already edits them; no dedicated
     "split the screens" story until then.
  6. **Wails v3 alpha native surface.** Folder dialogs, window-close interception, OS keyring
     and half-synced cloud files are the untested-in-automation layer (already noted on M3).
     A Wails upgrade stays its own task.

  **Also noted, lower priority:** `internal/db` SQL is exercised from bookkeeping/importer
  tests more than in isolation; card reads (`internal/cards`), writes (`bookkeeping`) and SQL
  (`db/card_*`) are three places to touch; a few screens call `Intl.NumberFormat` instead of
  `formatCount()`; isolated design nits (`#fff` on a tag swatch, `MoneyInput` placeholder
  `"0,00"`). PT-BR product words in Go comments are not a user-facing leak.

  **Out of scope for this note:** changing application behavior, inventing a new milestone,
  or blocking M4-S3 / M4-S5.

- **T3: Review the layout abstractions (noted 27/10/2026; later revision, not a milestone).**
  Layout mistakes of one kind keep reaching the user's screen. Seen so far: the empty state of
  Agendados, Sugestões and Faturas not centered in its white card (found while validating M4 in
  the real window), because each screen has to remember `fp-card center` and defines its own
  `.center` rule (`Accounts.svelte`, `Home.svelte`, `Payees.svelte` and now three more). The
  review should look at why the screens can get this wrong at all, not at fixing the next case:
  - **Shared building blocks:** whether `EmptyState` should carry its own card and centering
    (so a screen cannot place it badly), and which other patterns are repeated per screen with a
    local copy of the same CSS (`.center`, `.block`, `.screen`, headers with an action button,
    list cards, section titles). Prefer one component or design-system class per pattern.
  - **Where the rules live:** which of these belong in the vendored design system
    (`frontend/src/lib/design/`, changed only on purpose and recorded in `technical-decisions.md`)
    and which in app components in `frontend/src/lib/components/`.
  - **A check that catches it:** a visual pass at the common widths for every screen's empty,
    loaded and error states (Playwright screenshots or a layout assertion such as "the empty
    state is horizontally centered in its container"), so a new screen cannot ship the same
    slip. Fits T1 as a gate.
  - **Second case, the register (found 27/10/2026):** with 12 forecasts open the list of real
    entries had zero height, so the entry was missing even at the end of the scroll. The screen
    is as tall as the window and the list took "whatever is left" (`flex: 1; min-height: 0`),
    which is nothing when the blocks above grow. Fixed with a minimum height for the list and a
    maximum for the forecasts, but the pattern is the point: a fixed-height screen with a
    "the rest" child, repeated wherever a list sits under growing content (`Register`, and check
    `Statements`, `Agendados`, the import review). The review should give such screens one shared
    layout rule (a list that always keeps a minimum, blocks above that scroll or collapse) and a
    test that opens the biggest realistic content and asserts the main list is in view.
  - **Out of scope:** redesigning screens, changing behavior, or doing this in the middle of M4;
    fix the reported case when it appears (done for the cases above).

- **T4: Previstos of the register show one month by default (requested 27/10/2026; detailed
  28/10/2026, not started).** Today the register's Previstos section (`Register.svelte`, the
  `upcoming` list) shows every forecast the 12-month horizon generated (12 rows for one monthly
  schedule), open by default only when there are three or fewer. Wanted: the default view covers
  the **next month** only, and the user widens it from the section itself. The horizon of forecast
  generation (12 months, `ScheduleHorizonMonths`) does not change; this is only what the screen
  shows. The collapse toggle and the list's minimum height stay.

  **Decisions (proposed, confirm before starting):**
  - **Period:** "Próximo mês" (default), "3 meses", "6 meses", "Tudo". "Próximo mês" means forecasts
    dated up to `today + 1 month` (a rolling window, not the calendar month, so on the 30th the
    screen is not empty); "N meses" is the same rule with N. Always counted from today, never from
    the last visible forecast. A forecast already past due and still open (late) always shows,
    whatever the period, so nothing overdue hides.
  - **Where the choice lives:** a small `Select` in the section header, next to the count. Kept for
    the session in memory only (a module-level value shared by all registers, like the other view
    choices that are not data), not saved in `localStorage` and not per account; closing the app
    returns to "Próximo mês". The collapse choice (`upcomingChoice`) stays per screen as today.
  - **Count in the title:** "Previstos (3 de 12)" when the period hides some, "Previstos (12)" when
    it shows all, so nothing looks missing. Next to the selector, no extra explanation text.
  - **Default open state:** open when the visible list has three or fewer rows (was: the whole
    list), so the common case (one month of a few schedules) opens by itself.
  - **Filters:** as today the section is hidden while a filter is active (`!filtered`); unchanged.
  - **Other lists:** Agendados "coming" and Home keep their own windows; this story does not touch
    them (if the user wants the same rule there it is a separate request).

  **Acceptance criteria:**
  - [ ] With a monthly schedule over 12 months the register opens showing one forecast (plus any
    overdue) and the title says "3 de 12" style counts correctly.
  - [ ] Choosing 3 months, 6 months or Tudo widens the list at once, without reloading the
    real entries; the count follows.
  - [ ] An overdue open forecast shows under every period.
  - [ ] The choice survives navigating to another account and back during the session and is gone
    after a restart.
  - [ ] Nothing in generation, matching or balances changes (forecasts still never count in
    balances).
  - [ ] Filtering is client-side over the list the screen already loads (no new binding), unless the
    list is large enough to justify a `RegisterService` parameter; decide when starting.
  - [ ] Vitest for the window rule (`lib/` helper with today as a parameter: month-end days, 31 →
    shorter month, overdue, empty), a Playwright spec on mock bindings (default one month, widen,
    count text), PT-BR messages through Paraglide, and the `docs/` rows (this file, the register
    section of `technical-decisions.md` if it describes the list).
  - **Out of scope:** changing `ScheduleHorizonMonths`, per-account memory, Agendados and Home.

- **T5: Schedules adjust for weekends only; drop the holidays feature (decided and done
  27/10/2026).** After validating M4 in the real window the user did not like the holidays feature
  (the Configurações card, the custom holiday list, the Carnival switch). A short survey of GnuCash,
  Actual Budget, Firefly III and ZeroSum showed that they offer only a weekend rule (keep, previous
  weekday, next weekday) and none of them handles holidays (regional, needs yearly upkeep). Decision:
  **option B**, keep the weekend adjustment with its three choices ("manter a data", "ir para o dia
  útil anterior", "ir para o próximo dia útil") counting Saturday and Sunday only, and remove
  everything about holidays. Scope for whoever picks it up:
  - **Core:** `internal/schedule/holidays` becomes a weekend-only business-day check (or the
    package goes and `internal/schedule` keeps the check); `bookkeeping/holidays.go`,
    `bookkeeping/schedules.go` (the calendar passed to occurrence generation and previews),
    `db/holidays.go`. The adjustment names stored in `scheduled_transactions` (`none`, `previous`,
    `next`) do not change, so no schedule needs migrating.
  - **Data:** a new migration drops the holiday tables and settings created by `00014_holidays.sql`
    (never edit an applied migration). Forecasts already generated with a holiday-aware date are
    regenerated by the existing "when the template changes" path; check that a holiday date a user
    had added no longer moves anything and that nothing realized is touched.
  - **Services and bindings:** remove `HolidayService` (`services/holidays.go`, registration in
    `main.go`) and the holiday arguments of `ScheduleService`.
  - **Frontend:** remove `HolidaySettings.svelte` and its place in `Settings.svelte` (the screen goes
    back to Tema, Sincronização, Cópias de segurança), `lib/holidays.ts` and its tests, the mock
    (`mocks/holidays.ts` and the hooks in `accounts.ts`, `schedules.ts`, `services.ts`), the
    `holidays_*` and `holiday_*` messages and the holiday error codes in `errors.ts`; the weekend
    wording of the schedule form's adjustment can stay ("Quando cair em fim de semana ou feriado"
    becomes "...em fim de semana").
  - **Tests and docs:** drop `e2e/holidays.spec.ts` and the holiday cases of the Go and Vitest
    suites; keep a weekend adjustment test in each layer (previous, next, none, a month that starts
    on a weekend, the Carnival and holiday cases gone). Update `project.md`, `technical-decisions.md`
    (the holidays section and a changelog row, the S5 story marked as superseded here) and this file.
  - **Out of scope:** any other schedule behavior; adding holidays back as an optional extra later
    (it can return as an idea if a real need appears).

- **T6: Show which schedule a transaction belongs to (requested 27/10/2026; detailed 28/10/2026,
  not started).** A transaction knows its schedule (`transactions.schedule_id`, set when a schedule
  realizes a forecast, when a suggestion is turned into a schedule and links the old charges, and
  when an import promotes a forecast), and `RegisterService` already returns `scheduleId` on every
  row, but no screen shows it: only the Previstos list uses it, for its actions. So "Criar
  agendamento" from a suggestion says it links the past charges to the schedule and the user cannot
  see that link anywhere. Wanted: a mark on the register row (for example a small "Agendado" badge
  with the schedule's name, like the installment badge) and the same information in the transaction
  details, opening the schedule when clicked. To decide when detailing: the badge text, whether a
  click goes to the schedule in Agendados or opens its edit dialog, whether the register can be
  filtered by schedule, and what shows when the schedule was deleted (the link is removed, the
  transaction stays). Found while validating M4-S8 in the real window.

  **Decisions (proposed, confirm before starting):**
  - **Badge:** on posted rows of the register, a link-style badge `fp-badge fp-badge--accent`
    with a calendar-repeat Lucide icon and the schedule's **name** (truncated with the full name in
    `title`/aria), placed after the description like the installment badge. A row that is both
    scheduled and an installment shows both. Forecast rows in Previstos already have their actions
    and keep them; they do not get the badge (it would repeat what the section says).
  - **Click:** goes to Agendados with that schedule's edit dialog open (route parameter, like the
    plan filter `initialPlanId`), because the badge's question is "what rule created this?". The
    click does not open the transaction details.
  - **Details panel:** a read-only line "Agendamento: <name>" with the same link, in the panel
    header next to the date and status; nothing editable (the link is set by the schedule, not by
    hand).
  - **Name source:** `RegisterService` returns `scheduleName` beside `scheduleId` (one `LEFT JOIN`
    on `scheduled_transactions` in the register and statement queries that already
    `COALESCE(t.schedule_id, 0)`); the frontend never makes a call per row.
  - **Deleted schedule:** the link is already cleared (`schedule_id` goes `NULL`, the transaction
    stays), so the badge simply does not show; no "deleted schedule" placeholder. Confirm in a test
    that deleting a schedule leaves its posted transactions and drops the badge.
  - **Filter by schedule:** yes, small: Agendados rows get a "Ver lançamentos" action that opens
    the register of the schedule's account with `?agendamento=<id>`, shown as a removable chip like
    the plan and payee filters. No filter control inside the register's filter bar for now.
  - **Statements (cards):** the fatura view already has `scheduleId` on rows; it shows the same
    badge so a card charge made by a schedule looks the same everywhere.

  **Acceptance criteria:**
  - [ ] A transaction realized from a schedule, one linked by "Criar agendamento" from a suggestion
    (old charges) and one promoted by an import all show the badge with the schedule's name.
  - [ ] The badge opens Agendados on that schedule's edit dialog; Esc/closing returns to a sane
    state; keyboard operable with an accessible name.
  - [ ] The details panel shows the schedule line and link.
  - [ ] `?agendamento=<id>` filters the register, shows a chip, is cleared with the other filters
    and combines with them.
  - [ ] Deleting a schedule leaves its transactions and removes the badge (Go test for the join and
    the cleared link).
  - [ ] Mock bindings return `scheduleName`; Go test for the new field; Playwright spec for badge,
    click-through and filter; PT-BR messages; `docs/` rows (this file, the register contract in
    `technical-decisions.md`).
  - **Out of scope:** changing a transaction's schedule by hand, unlinking from the badge, a
    schedule history page.

- **T7: Renumbering the installments of a plan leaves their descriptions stale (found 28/10/2026;
  detailed 28/10/2026, not started).** Installment transactions are named "<name> - Parcela n/N" when a plan
  writes them, but a later change to the plan only updates `installment_no` and `count`: taking an
  installment out of a purchase ("Tirar da compra") renumbers the rest by date, and resizing changes
  N, while the description keeps the old text. Seen in the user's ledger: a plan of 2 installments
  whose remaining one is number 2 but is still called "Cadeira - Parcela 3/3". It misleads the
  reader and the next statement (which says "Parcela 2/2") seems not to match what the register
  says; matching itself uses the plan's number and count, so it still works. Wanted: every change
  that renumbers or resizes a plan also rewrites the marker of the descriptions it generated
  ("Parcela n/N"), for the forecast and the posted installments alike, and only when the description
  still has that generated form (a name the user edited is left alone). To decide when detailing:
  what to do with an imported installment whose description is the bank's text (it is kept as the
  bank wrote it), whether "Mudar quantidade ou total" counts, and a Go test per operation (detach,
  resize, group, cancel the rest) plus the mock port.

  **Decisions (proposed, confirm before starting):**
  - **One helper, one rule.** `planWriter.post` builds `"<plan.description> - Parcela n/N"`
    (`internal/bookkeeping/installments.go`). Add the inverse in the same place:
    `refreshInstallmentDescriptions(ctx, tx, plan)` reloads the plan's installments (forecast and
    posted) and, for each, rewrites the description **only if it equals the generated form for the
    number and count it had before the change** (`"<plan.description> - Parcela <old no>/<old
    count>"`); then writes the new form. Any other text (a name the user edited, the bank's own
    text of an imported installment, a description that carries a different base name) is left
    untouched. Because the comparison is against the old values, the helper takes the old
    `(no, count)` pairs captured before the renumbering, not a regex over the new text.
  - **Operations that call it** (each already runs in one DB transaction and bumps
    `change_counter` once, so the rewrite joins that same transaction): `DetachInstallment`
    ("Tirar da compra", renumbers the rest by date), `ResizeInstallmentPlan` ("Mudar quantidade ou
    total": yes, N changes, so it counts), `CancelRemainingInstallments` (the plan's count shrinks
    to what is left), `GroupAsInstallments` (when lines join an existing plan or are numbered by
    date), `EditInstallments` and `AnticipateInstallments` (check each: call the helper only if
    it changes numbers or the count).
  - **Imported installments:** an installment promoted from a statement keeps the bank's text as
    its description (it no longer matches the generated form, so the rule above leaves it alone).
    The badge in the register already shows the plan's `n/N` from the columns, so the marker
    never disagrees with the badge; only the text can differ from the number, and that is the
    bank's wording, kept on purpose.
  - **Payee and base name:** the plan's `description` is the base; if the plan itself is renamed
    elsewhere, that is a different operation (not in scope).
  - **Existing data:** a one-off repair for ledgers already carrying stale descriptions (the user's
    "Cadeira - Parcela 3/3" case) is not a migration; it is fixed by hand with the details panel,
    or by a "Corrigir descrições" action on the plan dialog only if the user asks. Do not add a
    migration that rewrites descriptions.
  - **Matching is unaffected:** it uses `installment_no` and `count`, not the text. A Go test pins
    that matching still works after a rewrite.

  **Acceptance criteria:**
  - [ ] After detaching installment 2 of 3, the former 3 is numbered 2 and its description says
    "Parcela 2/2" (also when it is still a forecast); the detached one leaves the plan and keeps
    its own text (it is no longer a plan installment).
  - [ ] Resizing a plan (count and/or total) rewrites "n/N" of every generated description, for
    forecast and posted installments alike; new installments created by the resize use the new N.
  - [ ] Cancelling the remaining installments and grouping lines into a plan leave every
    description consistent with the plan's numbers.
  - [ ] A description the user edited, and an imported installment with the bank's text, are never
    rewritten; a test per case.
  - [ ] One Go test per operation (detach, resize, group, cancel the rest, edit, anticipate) that
    also runs `CheckIntegrity` and asserts `change_counter` rose by exactly one.
  - [ ] The mock port (`frontend/src/mocks/installments.ts`) applies the same rule, with a
    Vitest case; one Playwright check on "Tirar da compra" showing the register text updated.
  - [ ] `docs/` rows: this file, and the installments section of `technical-decisions.md` (the
    description is generated, rewritten only while it still has the generated form).
  - **Out of scope:** rewriting the bank's text, a data migration, renaming a plan.

- **T8: Update the README (requested 28/10/2026; to be detailed before it starts).** `README.md`
  (25 lines) still describes the project as it was at M1-S1: it only lists dev, build, test, vet
  and check, says "the first build generates the bindings", and points to the dev page
  `#/dev/componentes`. It says nothing about what the app does today (multiple ledgers, import,
  tags, sync, cards and recurrences), the e2e task, the privacy rules or the layout of the repo.
  Wanted: a README that a person opening the repository for the first time can use to understand
  and run the project. Scope for whoever picks it up:
  - **What it is:** a short description and the current feature list, taken from `docs/project.md`
    and the milestones actually done (M1 to M4 built; M5 outline), not from plans.
  - **Run it:** requirements and versions (Go, Node, Task, Wails v3 CLI, Playwright's bundled
    Chromium with `npx playwright install chromium`), and the commands of `AGENTS.md` and the
    `Taskfile.yml` as they are today (`task e2e`, `task design:tokens`, `wails3 build`), checked by
    running them, not copied.
  - **Where things are:** a short map of the repo (`internal/`, `services/`, `frontend/`, `docs/`,
    `testdata/`) and links to `AGENTS.md`, `docs/project.md`, `docs/technical-decisions.md`,
    `docs/backlog.md` and the design system.
  - **Privacy and data:** that real statements and ledger databases never go in the repo, where
    local samples live (`local/`), and that the app keeps its data outside any sync folder.
  - **Language:** English, like the rest of the documentation; the app itself is PT-BR.
  - **To decide when detailing:** whether to add screenshots (they must use synthetic data only),
    a license line (the repository may open later, see Ideas), and a status badge section once T1
    brings a CI.
  - **Keep it current:** the README is not a source of truth; it points to `docs/`. It only needs
    a change when the commands or requirements change.
  - **Out of scope:** application behavior, rewriting `docs/`, a contribution guide.

---

## Ideas (not committed)

- One-time import of history from GnuCash.
- Envelope / zero-based budgets with rollover.
- Multi-currency UI.
- Investments with securities, quantities and prices.
- Opening the source (license choice, contribution guide for importers).
- A rule or alias action that proposes the other account for recurring transfers between the
  user's own accounts in the import review (follow-up of M2-S10).
- Adjust the opening balance from the import review's balance warning: when the statement balance
  and the account balance differ, offer to set the opening balance so they match (follow-up of
  M2-S14; the dialog and `AccountService.SetOpeningBalance` already exist).
- Evaluate a warning when the user records a transfer (and possibly any entry) dated before the
  opening balance of one of the accounts involved: today nothing is said, and the entry counts only
  from its own date, so it can look inconsistent next to the account's balance. To decide: whether
  it is a blocking error or a dismissible warning, which flows it covers (quick entry, edit, import
  review, batch edit), and whether it offers to move the opening balance earlier (follow-up of
  M2-S14).
- Create accounts without leaving the import: from the target-account picker before the review
  (when no account of the right kind exists, or none fits) and from the own-account transfer picker
  on a review line (M2-S10). To decide: reuse the guided account-creation dialog with the kind
  preselected from the file (bank or card) and, if the source gives one, the external account
  identifier remembered for the new account; where the new account lands in the tree; and how the
  review keeps its state while the dialog is open (follow-up of M2-S4 and M2-S10).

---

## Progress log

The progress log (one row per change, with what was verified and what was not) lives in
[`progress-log.md`](progress-log.md).
