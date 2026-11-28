# M9: Other currencies (USD first)

> Milestone archived from [`backlog.md`](../backlog.md). Stories M9-S1 to M9-S7 were built and checked in the real window on 27 and 28/11/2026 (Windows; Linux in WSLg), and approved by the user on 28/11/2026. Still open, kept in *Open checks*: E2E coverage of statement import in another currency, forecasts in such an account and reports.
> Story IDs (for example `M9-S1`) stay valid.


**Goal:** each ledger has a main currency (BRL or USD to start) and can keep accounts in the other
currency next to the main ones (a dollar account in a BRL ledger, a real account in a USD one);
spending and transfers in that currency keep the rate they really had, and every total (Home, net
worth, reports, budgets) is in the ledger's main currency, without giving up double-entry rigor.

**Status:** drafted 27/11/2026 from the Ideas list (the only item left in the priority order of
26/11/2026); the decisions below were settled with the user the same day. The UI study of S2 and S3
is approved with screenshots before they are built.

**Checked in the real window** (27 and 28/11/2026, Windows; Linux in WSLg with a copy of the same
ledger): a USD account in a BRL ledger (opening balance, spending, a cross-currency transfer and editing
it, the rates and a manual rate, Contas, Início, Relatórios › Gastos, Patrimônio and Caixa), a USD
statement imported with no prior rate and its import undone, a dollar conta fixa confirmed with its
reais value, the English UI with two currencies, and a ledger kept in dollars. This check found that
schedules of a dollar account showed their dollars as reais (Planejar, the schedule dialog and Início
› Próximas contas); fixed on 28/11/2026.

**Tests (27/11/2026):** the mock now keeps value and quantity per split, the ledger's main currency,
and rates typed by hand plus the ones entries imply, so `e2e/currencies.spec.ts` covers an account in
another currency (opening balance, spending, a cross-currency transfer, the rates in Settings, the
"≈" and totals) and a ledger kept in dollars. Importing a statement in another currency (S7),
forecasts in such an account and reports still have no E2E: the mock import and reports do not
convert yet.

**Where the app is today:** money is `int64` centavos; every split already has a `currency` column
(default `'BRL'`, migration `00001`) kept for this, and `bookkeeping.Currency = "BRL"`. OFX
statements with another `CURDEF` are refused (`import_unsupported_currency`). The frontend formats
manually in `frontend/src/lib/format.ts`, `frontend/src/lib/atoms.ts` (`Amount.svelte`), and
`frontend/src/lib/components/MoneyInput.svelte` with literal `R$` and `abs % 100`.

**Model (GnuCash-style value and quantity, decision 1):**
- `accounts.currency` (default `'BRL'`): the currency an account counts in. Changeable only while it
  has no splits; placeholder groups count in `meta.currency`.
- `meta.currency`: the ledger's **main currency**, chosen when the ledger is created (default BRL)
  and fixed afterwards. `Income`, `Expenses`, `Equity` and the opening-balances account count in it.
- Each split keeps `amount` as its **value** in the ledger's main currency and gains a **`quantity`**
  in its account's currency. Same currency: `quantity = amount`. `splits.currency` (from migration
  `00001`) is **dropped** in M9-S1 to avoid duplication with `accounts.currency`. The transaction
  still balances on `amount`, so every rule, report and budget that sums `amount` stays right in the
  main currency.
- A split whose account is in another currency carries both numbers; the rate is strictly positive
  (`|amount| / |quantity|`), never stored apart from the entry.
- **Minor units per currency:** `amount` is in the main currency's minor unit and `quantity` in the
  account currency's minor unit, with the number of decimals taken from an ISO 4217 table in the
  core currency package (2 for BRL, USD and EUR, 0 for JPY and CLP, 3 for BHD), never assumed to be 2.
  Formatting, `MoneyInput` and the OFX parser ask that table (Mercado Pago stays BRL-only). Adding a
  currency later is then one entry in the list the UI offers, with no migration. Balances of a
  foreign account sum `quantity`.
- A **`prices`** table stores **manual rates only** (`date`, `currency`, `num > 0`, `den > 0`),
  reduced by GCD in **minor-unit terms** (`main_minor = round(foreign_minor * num / den)`).
  Conversion uses `math/big` with **half-away-from-zero** rounding (avoiding `int64` overflow);
  user-typed major-unit rates scale by `10^(main_dec - foreign_dec)`. "Newest rate on or before each
  date" is computed via a `UNION ALL` of `prices` and posted cross-currency `splits` (joined to
  `transactions` for `date`), with deterministic same-day tie-breaking (manual over entry, then
  newest id). Edits, deletes and import undo require zero `prices` maintenance. No rate is fetched
  from the internet (the app runs offline).

**Decided with the user (27/11/2026):**
1. **Model:** value and quantity per split, as above (not automatic "trading" accounts per currency,
   heavier to show to a non-accountant).
2. **Main currency:** chosen per ledger at creation, BRL or USD to start (decided with the user on
   27/11/2026: totals and every "≈" use the ledger's main currency, never a fixed BRL).
3. **Which accounts can be in another currency:** all asset/liability kinds except credit cards:
   `checking`, `savings`, `cash`, `investment`, `receivable`, `loan`. `credit_card`, `income_source`,
   and `Income` / `Expenses` / `Equity` stay in the main currency, so budgets and tags never mix
   currencies and card billing/installment cycles stay out of M9.
4. **Rate on entry:** spending from an account in another currency asks for the amount in that
   currency and shows "≈" in the main currency from the newest rate, editable.
5. **Opening balances:** setting an opening balance on a foreign-currency account (`CreateAccount` /
   `SetOpeningBalance`) requires the main-currency equivalent (prefilled from the newest rate on or
   before `OpeningDate` if one exists, otherwise editable/required, and recorded via the entry).
6. **Forecasts & recurrences:** `scheduled_transactions.amount` is stored in the account's currency
   (`quantity`), and `CashFlow` converts foreign forecasts dynamically at the newest rate.
7. **Exchange gains and losses:** not tracked; net worth just converts other-currency balances at the
   newest rate (no automatic adjustment entry).
8. **Import:** an OFX in another currency into an account of that currency inside M9, as S7, last.
   When no rate exists on or before a line's date, `Plan` leaves the main-currency value blank and
   requires user input in the review before `Commit`.

**Trade-offs considered:**
- *No trading accounts:* keeps 2 splits instead of 4 for non-accountants; trades away per-currency
  trial balance.
- *`Income` / `Expenses` fixed in the main currency:* keeps historical spending and budgets stable
  when rates move; trades away global pure-foreign spending totals (still visible in the foreign
  account's register).
- *No automatic exchange gain/loss entries:* keeps `Income` / `Expenses` free of FX noise and avoids
  lot/FIFO/average-cost tracking; trades away the strict accounting identity `ΔNetWorth = Income −
  Expenses` (month-to-month net worth reflects FX revaluation of foreign balances).
- *Credit cards kept in the main currency for M9:* Brazilian international cards bill in BRL and
  global debit cards work as `checking` in USD; foreign-billed credit cards can use `loan` in the
  meantime, and the model leaves the door open to support foreign-currency cards (`internal/cards/`
  + `installments.go`) in a future story.

**Stories:**

- [x] **M9-S1: Currency in the core.** Migration: `meta.currency` (`BRL` for existing ledgers),
  `accounts.currency`, `splits.quantity` (backfilled from `amount`), drop `splits.currency`, `NULL`
  guards/triggers for `quantity`, manual-only `prices` table. `db.CreateWithID` updates the 5 seeded
  root accounts to `meta.currency`; `db.Inspect` exposes `currency`. New core currency package
  with ISO 4217 codes/decimals, GCD reduction, and `math/big` half-away-from-zero conversion; the OFX
  parser asks it instead of assuming 2 decimals (Mercado Pago stays BRL-only). `internal/bookkeeping`
  validates: only the 6 allowed `Kind`s can hold another currency; main-currency splits have
  `quantity = amount`; foreign splits have non-zero `quantity` of the same sign as `amount`; an
  account's currency cannot change once it has splits. `SplitEdit`/`SplitDetail` support `Quantity`;
  `NewAccount`/`SetOpeningBalance` support the main-currency equivalent for foreign accounts;
  `BatchUpdate` refuses counterpart currency changes; `SetAccountClosed` checks own/per-currency
  balance (never summing mixed-currency subtrees); `ListAccounts` avoids raw cross-currency sums;
  `ReconcileStart`/`ReconcileFinish` sum `quantity`. `CheckIntegrity` verifies all currency
  invariants. Table-driven Go tests on every write path (`CheckIntegrity` after each); mocks follow
  the bindings. Update `docs/technical-decisions.md` and `docs/decisions/` alongside code.
  *Done when:* an existing ledger behaves exactly as before (all tests green), a ledger can be
  created in USD, and an account in the other currency holds balanced entries in the core.
- [x] **M9-S2: The ledger's currency and an account in another currency.** `format.ts`, `atoms.ts`
  (`Amount.svelte`), `MoneyInput.svelte` (including 0-decimal right-to-left digit entry without
  decimal separator, tested with a 0-decimal and a 3-decimal currency), and command-bar amount
  parsing (`search.ts`). New ledger dialog: main currency (Real, Dólar americano); the ledger
  picker does not show it (removed at the user's request on 27/11/2026). New account dialog: currency choice for the 6 allowed kinds, defaulting to the
  main one, plus main-currency equivalent on foreign opening balances (same in `OpeningBalanceDialog`).
  The account list, account card and register show an other-currency account in its own currency,
  with "≈" in the main currency only beside its balance; main-currency accounts show nothing extra.
  Pomar: pin exact symbols (`R$` / `$`) for both `pt-BR` and `en` and the other-currency rules in
  `valores.md`.
- [x] **M9-S3: Spending and receiving in another currency.** `Novo lançamento` from an account in
  another currency: the amount in that currency, the main-currency equivalent from the newest rate
  (editable, changes the rate), saved as value and quantity. Editing, details dialog (including
  advanced splits) and reconcile dialog support both amounts. Forecasts and recurrences:
  `scheduled_transactions.amount` stored in the account's currency (`quantity`), `RealizeForecast`
  takes `quantity` + `amount`, `ScheduleEstimate` averages `quantity`, and `schedule.Detect` compares
  `quantity` so FX swings don't break the 3% tolerance.
- [x] **M9-S4: Transfers between currencies.** Transferi between accounts of different currencies
  asks for both amounts ("Saiu R$ 5.500,00 · Entrou $ 1.000,00") and shows the resulting rate;
  two-foreign-currency transfers require an explicit main-currency `amount` in the core (disallowed
  in UI while only 2 currencies exist).
- [x] **M9-S5: Rates.** Configurações › Moedas e cotações (command "Ir para Moedas e cotações"); the card shows only the rate in effect per currency with "Ver histórico (n)", and the full list opens in a dialog (approved by the user on 27/11/2026, so the page does not grow with every entry): combined `UNION ALL` list (manual rates from `prices`
  + entry-derived rates from cross-currency splits), newest first; add and delete on manual rates
  only; the command bar finds it.
- [x] **M9-S6: Totals in the main currency.** `Home` (`AssetsTotal`/`LiabilitiesTotal` consistent
  with cards), `Contas` tree totals, `NetWorthRunning` (grouped by `(type, currency, month)` summing
  `quantity`, converted at each month-end rate, surfacing a note when months or accounts lack a rate)
  and `CashFlow` (dynamically converting foreign forecasts at the newest rate). An account with no
  rate yet shows its own currency and is left out of totals with a visible note. Budgets need no
  change (expenses are in the main currency).
- [x] **M9-S7: Import a statement in another currency.** OFX `CURDEF` pre-pass before amount parsing
  (decimal-aware, defaulting to 2 if omitted); an OFX whose `CURDEF` matches the account's currency
  is accepted (any other still refused). Each line's main-currency value uses the newest rate on or
  before its date, or stays blank in `Plan` when no rate exists yet (requiring user input in review
  before `Commit`), flagged in the review so it can be adjusted. Deduplication, `matchForecasts`,
  `BalanceCheck` and `planUndo` compare `quantity`; `StatusTransferPair` requires matching currencies
  and cross-currency own-account counterparts collect both amounts; `categorize` rules with
  `AmountMin`/`AmountMax` compare against main-currency `amount` (or account `quantity` when scoped
  to an account).

**Out of scope:** fetching rates online, currencies other than BRL and USD in the UI (the model takes
any ISO code; adding EUR later is a list entry), changing a ledger's main currency after creation, cards billed in another currency, exchange gain/loss
accounting, securities and quantities of investments (still a non-goal).
