# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M4 are archived in [`backlog/`](backlog/) (one file per milestone).
> M5 is detailed, with proposed decisions to confirm before each story starts.
> Last updated: 28/10/2026

---

## Completed milestones

Archived with their stories, acceptance criteria and notes in `docs/backlog/`:

- [M1: Ledger core](backlog/M1-ledger-core.md): stories M1-S1 to M1-S15. Only the Linux build check of M1-S1 is open.
- [M2: Import + categorization](backlog/M2-import-categorization.md): stories M2-S1 to M2-S14. Verified by the user on 23/10/2026.
- [M3: Sync](backlog/M3-sync.md): stories M3-S1 to M3-S8. Checked by the user on Windows and Linux; the detailed vault checks and a half-synced file from a real cloud folder are still open.
- [M4: Cards + recurrences](backlog/M4-cards-recurrences.md): stories M4-S1 to M4-S8. Built and walked through by the user on a test livro; the validations on the real livro are still pending.

---

## M5: Budgets + dashboards

**Goal:** the monthly review is done entirely in the app: set a ceiling per tag, see realized vs.
planned, see where the money goes by tag tree, see net worth and the coming months' cash, all from
one Home that summarizes it.

**Status:** detailed 28/10/2026; **all ten stories built 29/10/2026 (automated checks green); the definition of done below is not met yet: it asks for the user's validation on the real livro in the real window, which is still pending.** Follow-ups found while building are listed as T9. The main decisions were **confirmed by the user
on 28/10/2026** (marked *Confirmed* below); the rest are **proposals to confirm before each story
starts** (same convention as T4 to T7). Stories are numbered in dependency order;
the outline numbering (S1 to S9) was reshuffled once, before any work: the shared filter model moved
up to S2 because every report needs it.

**Builds on:** tags as trees at split level (`split_tags`, one tag per tree per split) and the
rule "within one tree a split counts once; across trees totals overlap and the UI says so";
`bookkeeping.Home` (balances, net worth, month to date); `internal/cards` (statements by cycle,
payment links); `scheduled_transactions` and forecast entries (`status = 'forecast'`);
`installment_plans`; the register filters (`?tag=`, `?sem-tags=1`, dates); the design system's chart
tokens (8 categorical tag slots, sequential violet, diverging blue/orange). **Not there yet:**
LayerChart in `package.json`, `internal/reports`, `internal/budget`, the `budgets` table (planned in
`technical-decisions.md` but no migration exists), a Budget and a Reports screen.

**Dependency order:** S1 → S2 → S3 → S4; S5 and S6 after S2; S7 after S1 and S2; S8 after S1 and
S7 (shares its account balances); S9 last (it only arranges what S4, S5, S7 and S8 built).
S1 and S3 can run in parallel (no shared files).

**Build order and priority** *(Confirmed 28/10/2026)*: reports first. Build **S1, S2, S10**
(saved filters, added later with a high number so the IDs did not move), **S5, S6, S7**, then the
budgets **S3, S4**, then **S8, S9**. If the milestone has to be cut, budgets (S3, S4) and
what depends on them go last; the report stories keep their place. **Validation:** automated tests
per story; the user validates **once at the end of the milestone**, in the real window on the real
livro (as in M4), so the definition of done below is checked in one pass.

### M5 shared rules (apply to every story)

- **What counts as spending.** Splits on `Expenses` accounts of **posted** transactions, in the
  natural sign (a refund is a credit to `Expenses` and reduces the figure). Income is the same on
  `Income` accounts. **Forecast entries never count** in realized figures (they appear only in S4's
  "previstos" line and in S8). Transfers have no `Income`/`Expenses` split and never count.
- **Month = calendar month** *(Confirmed 28/10/2026; no configurable start day)* of the transaction date (`YYYY-MM-DD` strings, no timezone math). An
  installment counts in the month of its own date (the fatura cycle date, decided 24/10/2026), so a
  card purchase is recognized when billed.
- **Tags.** A tag includes its descendants. A split carries at most one tag per tree, so inside a
  tree nothing counts twice; **across trees** a split can be in two figures, and any screen that
  shows several trees or tags side by side says so ("um gasto pode estar em mais de um grupo") and
  never adds them up into a "total" without the overlap note. **Untagged** (an `Expenses` split
  with no tags, `db.untaggedSplit`) is its own bucket "Sem tags", always shown so the figures
  reconcile with the register.
- **Go owns the numbers.** All aggregation is SQL in `internal/db` (hand-written, portable) called
  from `internal/reports` and `internal/budget`; services are thin and return `{code, params}`
  errors. `int64` centavos only; the frontend formats (`Intl.NumberFormat('pt-BR')`, minus `−`).
  No per-row calls: one query per screen view, grouped in SQL.
- **Ledgers never mix; reports are read-only.** Reports write nothing and never bump
  `change_counter`. Budget writes go through one helper that bumps it once (see T2 note 2).
- **Charts.** LayerChart (S1) with design-system tokens only (no invented colors); tag colors reuse
  the tag's slot so "Mercado" is the same color everywhere. If the pinned LayerChart does not work
  with Svelte 5, stop and propose the fallback in the docs (*Confirmed*). Every chart has the same data as an
  accessible table (toggle "Ver como tabela"), values in the tooltip and legend as text, an empty
  state (`EmptyState`), a loading state, and works at the common widths and in light and dark. No
  information by color alone (progress states carry text or an icon).
- **Navigation** *(Confirmed 28/10/2026)*: one sidebar item **"Relatórios"** (`#/relatorios`) with
  tabs *Gastos* (S5), *Comparar tags* (S6), *Patrimônio* (S7) and *Caixa* (S8), the shared filter
  bar (S2) on top of the tabs; **"Orçamento"** (S3, S4) is its own sidebar item. S2 builds the
  Relatórios shell and the filter bar; each later story adds its tab.
- **History length** *(Confirmed)*: monthly charts default to the last **12 months**, with options
  6, 12 and 24 (net worth also "tudo").
- **Drill-down ends in the register.** Any bar or row opens the register with the matching
  `?tag=`, account and month, so a figure can always be checked against the entries.
- **Performance** *(Confirmed)*. A report over 10,000 entries answers in under 300 ms on the test fixtures
  (measured in a Go benchmark); month series are computed in one grouped query, not per month.
- **Tests.** Go table tests per query with a fixed `today` (month and leap-year boundaries,
  forecast excluded, refund, installment, tag in two trees, hidden tag, empty ledger), the
  integrity check unchanged, Vitest for the pure helpers, Playwright on mock bindings (the mocks
  port the same rule; no more second implementation than each screen needs, see T2 note 1).
  Real-window validation is the user's, recorded in the progress log.
- **i18n and docs.** PT-BR through Paraglide, design-system vocabulary ("livro", "Gastei", no
  accounting terms). Each story adds a row to `docs/progress-log.md`, ticks its checkboxes here,
  and records contracts in `technical-decisions.md` (changelog row).

---

### M5-S1: Charts setup and shared chart components

**As a** user, **I want** every chart in the app to look and behave alike **so that** I read them
without relearning.

**Proposed decisions:**
- **Spike first:** install LayerChart at a release compatible with Svelte 5 (pinned in
  `package.json`, listed in `technical-decisions.md`) and render one bar, one line and one stacked
  chart. If it does not work with the pinned Svelte/Vite, stop and propose the fallback (plain SVG
  with `d3-scale`/`d3-shape` only) as a doc change before building anything; do not adopt it silently.
- **Components** in `frontend/src/lib/charts/`: `BarList` (horizontal ranked bars with value and
  share), `ColumnChart` (months on x, optional stacks), `LineChart` (with optional area and a
  threshold line), `ChartCard` (title, period, "Ver como tabela" toggle, legend, empty/loading),
  a shared tooltip and a `chartColors` helper (tag slot → CSS variable, sequential/diverging
  scales). No chart logic in screens beyond mapping data.
- **Number axis** in whole reais with `Intl`, ticks chosen by the library; negative with `−`.
- **Dev page** `#/dev/componentes` gets a section with each chart in light and dark.

**Acceptance criteria:**
- [x] LayerChart installed and pinned; or the fallback proposal written and approved (no code yet).
- [x] `ColumnChart` (grouped and stacked), `BarList` and `LineChart` exist with the props above.
- [x] Each shows value text in the tooltip, a text legend, an empty state and a table view.
- [x] Colors come from tokens; tag slots keep their order; dark mode checked.
- [x] Keyboard: chart items reachable with Tab/arrows and activatable (they open the drill-down).
- [x] Vitest for `chartColors` and the table mapping; Playwright on the dev page (render, toggle).
- **Out of scope:** any real report; export of images; animations beyond the library default.

### M5-S2: Report filters and the reports core

**As a** user, **I want** to filter every report by period, tags and accounts the same way **so
that** I compare like with like.

**Proposed decisions:**
- **One filter model** (Go `reports.Filter`, TS type mirrors it): `from`/`to` (dates), a `months`
  shortcut (this month, last month, last 3/6/12 months, year to date, custom), `tagIds` (any of,
  each with descendants), `accountIds` (real accounts: asset/liability; a transaction matches when
  it has a split on one of them or on their descendants). Hidden tags and closed accounts stay
  selectable when they have history.
- **Where it lives:** the Relatórios screen with its tabs (see the shared navigation rule) and a
  `ReportFilterBar` component shared by the tabs; the state is kept in the
  URL query (`?de=&ate=&tags=&contas=`) so a report opened from the Home or the register keeps its
  filters and can be reloaded; the choice is not persisted across restarts.
- **Core:** `internal/reports` with `SpendingByTag(filter, grouping)`, `SpendingByMonth(filter)` and
  the tag subtree resolver (`internal/db`: one recursive CTE for descendants), plus the "untagged"
  bucket and the overlap helper (`OverlapBetween(tagA, tagB)`).
- **Account filter semantics** documented once (a card purchase is filtered by the card account;
  a transfer never matches).

**Acceptance criteria:**
- [x] `reports.Filter` validated (`report_range_invalid`, `report_filter_unknown_tag`,
  `report_filter_unknown_account`), with Go tests of every field and of combinations.
- [x] Descendant resolution covers deep trees and hidden tags; a split counts once per tree.
- [x] `SpendingByMonth` and `SpendingByTag` return the same total for the same filter (test).
- [x] The overlap helper answers "how much is in both A and B" for tags of different trees.
- [x] The Relatórios item and an empty tabbed shell exist; `ReportFilterBar` works with keyboard,
  reflects the URL, and clears with one action.
- [x] Benchmark on 10,000 entries within the shared performance rule.
- [x] Mocks implement the filter semantics (shared with the register mock where possible).
- **Out of scope:** filtering by payee or amount (the register has them). Saved filters are S10.

### M5-S3: Monthly budgets by tag

**As a** user, **I want** to set how much I plan to spend per tag each month **so that** I get
warned before overspending.

**Proposed decisions:**
- **Repetition model** *(Confirmed 28/10/2026: default + per-month exception; no "copy previous
  month" button)*. A row with `month = NULL` is the **default** for every month; a row with a month
  is an **exception**. For a given month and tag, if any exception row exists for that tag, the
  default rows of that tag are ignored for that month (the exception replaces the default as a
  whole); deleting the exception falls back to the default. Changing the default changes every
  month that has no exception, including past months (the screen says so before saving).
- **Tables** (new migration, hand-written): `budgets`: `id`, `month` (`YYYY-MM` or `NULL`),
  `tag_id` (`ON DELETE RESTRICT`), `amount` (`INTEGER > 0`, centavos), `rollover`
  (`INTEGER NOT NULL DEFAULT 0`, unused, kept for the envelope idea), timestamps; and
  `budget_accounts` (`budget_id` `CASCADE`, `account_id` `RESTRICT`) for the **several accounts per
  budget** *(Confirmed)*. No rows in `budget_accounts` means every account. An account is a real
  one (asset or liability) and matches by the transaction's split on it, as in S2.
- **Rules:** only tags that can be on `Expenses` splits get a ceiling (income budgets are out of
  scope, *Confirmed*). Two budgets with the same month value (both default, or both the same month)
  and the same tag may not have overlapping account sets, where "all accounts" overlaps with
  everything (`budget_duplicate`; a database unique key cannot express this, so the domain checks
  it and the integrity check reports a violation). A parent and a child tag may both have one *(Confirmed)* (the
  child's spending also counts in the parent, and the list says "também conta em <pai>" next to the child). Deleting a tag with a
  budget is refused with `tag_in_budget` (params: count) until the budgets are removed,
  *Confirmed*; hiding keeps them. Amount ≤ 0 → `budget_amount_invalid`.
- **Screen** "Orçamento" (sidebar item, `#/orcamento`): month selector, list of budgets for the
  month (tag chip, accounts if narrowed, amount, a mark when it comes from the default), "Novo
  orçamento" (tag picker, optional accounts with a multi-select, amount with `MoneyInput`, a "Todo
  mês" switch that writes the default), edit, delete, "Mudar só neste mês" (creates the exception
  from the default's values).
- Writes go through `internal/budget` in one DB transaction that bumps `change_counter` once.

**Acceptance criteria:**
- [x] Migration with constraints; the integrity check reports a budget on a missing tag or account.
- [x] Create, edit, delete, default and exception each have Go tests, including the exception
  replacing the default as a whole, overlapping account sets refused, disjoint sets accepted,
  parent/child coexistence, `tag_in_budget` and the single counter bump.
- [x] Screen covers empty state, translated errors, keyboard operation and the "from default" mark.
- [x] Mocks mirror the rules; Playwright covers create, default and exception, and a budget on two cards.
- [x] Budgets survive sync (plain ledger rows) and the schema check of M3.
- **Out of scope:** income budgets, zero-based/envelope behavior and rollover, budgets by payee.

### M5-S4: Budget vs. realized

**As a** user, **I want** to see how much of each ceiling I used **so that** I know where I stand
this month and how I did before.

**Proposed decisions:**
- **Realized** per budget = posted `Expenses` splits of the tag's subtree in the month (account
  narrowing as in S2), natural sign. Shown as: planned, realized, remaining (or exceeded by),
  percent.
- **States** by percent *(Confirmed: fixed 80% and 100%)*, always with text or an icon: *dentro*
  (< 80%), *perto do limite* (80% to 100%), *estourou* (> 100%). Thresholds are constants, not user settings.
- **Current month** also shows *(Confirmed)*, muted and **not** counted: "Previstos neste mês" (forecast entries
  of the tag's subtree still ahead), so the user sees what is likely to land. Past months show
  only realized.
- **History:** a `ColumnChart` of planned vs. realized for the last 12 months of one budget (opened
  from its row), and a month navigator on the screen. Months without a budget row show the default
  when there is one.
- **Overspending alerts in the UI** *(Confirmed: in-app only)*: a count badge on the sidebar item and a Home line (S9) when
  any budget of the current month is *estourou*; no notifications outside the app.
- Budget rows link to the register (`?tag=…&de=&ate=`).

**Acceptance criteria:**
- [x] `budget.Progress(month)` returns planned/realized/remaining/percent/state per budget in one
  query; Go tests for the three states, a refund lowering realized, installments in their own
  month, forecast excluded, account narrowing, parent and child, an override month.
- [x] The Orçamento screen shows the state with text, the forecast line for the current month, the
  history chart for a budget, and the register link.
- [x] The sidebar badge and the Home count equal the number of *estourou* budgets of the month.
- [x] Months navigate without reloading unrelated data; an empty month explains how to start.
- [x] Playwright on mock bindings for each state; Vitest for the percent/state helpers.
- **Out of scope:** pace or projection of the month's end; email or OS notifications.

### M5-S5: Spending by tag tree

**As a** user, **I want** to see which groups of spending are biggest and open them **so that** I
find what to cut.

**Proposed decisions:**
- **Level 0** *(Confirmed)* = the roots (top-level tags) of the trees the user chose (default: every tree with
  spending in the period), ranked in a `BarList`, plus "Sem tags". **Drill-down** = click a bar to
  show its children (breadcrumb to go up); a node's value is its subtree, and a "Direto em <tag>"
  row shows what is tagged on the node itself, so children + direct = parent.
- **Over time:** a stacked `ColumnChart` by month for the current level (last 6 or 12 months).
- **Overlap notice** when more than one tree is shown: the footer says the bars may overlap and
  shows the real total spending of the period (distinct splits) next to the sum of the bars; a
  link opens S6 for the pair. With a single tree there is no notice (nothing overlaps).
- Filters from S2 (period, account, extra tags); every bar opens the register on that tag and period.

**Acceptance criteria:**
- [x] `reports.SpendingTree(filter, parentTagId)` returns children + direct + untagged; Go tests
  prove children + direct = parent, split counted once per tree, two trees overlapping, hidden
  tags, refund, forecast excluded.
- [x] Drill-down and breadcrumb work by mouse and keyboard; the URL carries the current node.
- [ ] The distinct total equals the register's total for the same filter (test). *Open: not tested, and the register has no all-accounts view and ignores `de`/`ate` yet.*
- [x] The overlap notice appears only with two or more trees. *(The link to S6 inside the notice comes with S6.)*
- [x] Table view, empty state, dark mode; Playwright on mocks (drill, back, filter, register link).
- **Out of scope:** income analysis; pie or donut charts (ranked bars read better); saved views.

### M5-S6: Spending by tag across trees

**As a** user, **I want** to compare tags from different trees (for example `Mercado` against
`viagem-chile-2026`) **so that** I answer questions that cut across the groups.

**Proposed decisions:**
- The user picks **2 to 8 tags** *(Confirmed)* from any trees (the S2 tag picker); the screen shows a grouped
  `ColumnChart` by month and a table of totals per tag.
- **Overlap made explicit:** for each pair, how much falls in both, and the distinct total of the
  selection ("R$ X no total, sem contar duas vezes"). The overlap notice is always on here.
- Two tags of the same tree are allowed (one contains the other, or they are siblings) and the
  notice says so when one is an ancestor of the other.
- Same filters, drill to the register as elsewhere.

**Acceptance criteria:**
- [x] `reports.SpendingByTags(filter, tagIds)` returns per-tag series, pairwise overlaps and the
  distinct total; Go tests for disjoint tags, overlapping tags of different trees, ancestor and
  descendant, 8 tags, refunds.
- [x] The distinct total is never greater than the sum of the series and never smaller than the
  largest one (property test).
- [x] Picking and removing tags works by keyboard; the selection is in the URL.
- [x] Table, empty and dark states; Playwright on mocks.
- **Out of scope:** more than 8 tags; saved comparisons.

### M5-S7: Net worth over time

**As a** user, **I want** to see my net worth month by month **so that** I know if I am moving the
right way.

**Proposed decisions:**
- **Series:** at each month end (and "hoje" for the current month) assets minus liabilities, from
  posted splits only *(Confirmed: book value for investments and loans, no market prices)*, in each account's natural sign; opening balances count from their date;
  closed and hidden accounts count for the months they had a balance. Default 12 months; options
  6, 12, 24, all. Investments are at the book value recorded (no market prices).
- **Chart:** `LineChart` of net worth with the assets/liabilities split available as a stacked
  view; a table with the three columns; the variation versus the previous month and versus the
  start of the period under the title (with a sign and an arrow, not only color).
- **Account filter (S2)** narrows to chosen accounts; the tag filter does not apply here and is hidden.
- Computed in SQL with a running sum per account grouped by month, not by replaying entries in Go.

**Acceptance criteria:**
- [x] `reports.NetWorth(filter)` returns assets, liabilities and net per month end; Go tests with an
  opening balance mid-period, a closed account, a card with debt, a transfer (net unchanged), a
  forecast (excluded), a leap-day month end and an empty ledger.
- [x] The last point equals `bookkeeping.Home`'s net worth for the same day (test).
- [x] Range options, stacked view, table; Playwright on mocks; benchmark within the shared rule.
- **Out of scope:** market valuation, currency conversion, comparison against a target.

### M5-S8: Projected cash flow

**As a** user, **I want** to see what my balance will do over the coming months **so that** I see
a tight month before it arrives.

**Proposed decisions:**
- **Scope:** the cash accounts the user selects (default: every non-card asset account); horizon
  3, 6 or 12 months (forecast generation covers 12, `ScheduleHorizonMonths`).
- **Default accounts** *(Confirmed)*: every asset account that is not a card.
- **Starting point:** today's posted balance of those accounts. **Events added**, each dated:
  1. forecast entries (`status = 'forecast'`) that touch those accounts, with their known amounts
     (estimated ones flagged "~");
  2. **card statements as the cash they will take out** *(Confirmed: one outflow at the due date)*: for each open or future statement, the
     total expected at its due date (posted charges + forecast installments of the cycle) minus the
     payments already linked (M4-S2), dated at the due date, out of the account the user pays from
     *(Confirmed: the account of the card's last payment; with none yet, the screen asks once per
     card and remembers it for the session; no new field on the card)*;
  3. no double counting: a scheduled or forecast transfer *to the card* in the statement's due
     window **replaces** the estimate for that statement and is shown as such.
- **Not counted but listed** *(Confirmed)*: forecasts with no amount ("sem valor definido") and overdue forecasts
  that never matched, above the chart, so the user can fix them.
- **Output:** a `LineChart` of the daily balance (step line) with the lowest point marked and a
  warning when the balance goes below zero, and a dated event table (what, account, amount, running
  balance). Everything is labeled as a projection.
- Read-only; no new tables. `reports.CashFlow(filter, horizon, today)` takes `today` as a parameter.

**Acceptance criteria:**
- [x] Go tests: forecast with and without amount, estimated, overdue, an installment inside a
  statement, a partly paid statement, a scheduled payment replacing the estimate, a statement due
  in the past month, two cards, a horizon of 12 months, balance crossing zero, forecast excluded
  from the starting balance, and a transfer between two selected accounts netting to zero.
- [x] The chart's first point equals the account balance today; the lowest point and the first
  negative day are reported.
- [x] The unconfirmed list is shown and links to the schedule or the forecast.
- [x] Account chooser, horizon options, event table; Playwright on mocks; labeled as a projection.
- **Out of scope:** scenarios ("what if"), interest, investment returns, notifications.

### M5-S9: Home dashboard

**As a** user, **I want** the Home to show what matters this month **so that** I see my situation
at a glance.

**Proposed decisions:**
- **Keeps** what Home has today (net worth, "Neste mês", "O que eu tenho / devo", the open fatura
  line, "Sem tags", quick entry buttons) and **adds**: a budget status card (count by state, the
  three most used budgets as bars, link to Orçamento, the *estourou* count highlighted), a
  spending card (top groups of the month from S5, link), a compact net worth line (S7, last 6
  months), the next 5 bills/statements due (forecasts and statement due dates, with amounts), and
  the cash warning from S8 when the projected balance goes negative in the next 3 months.
- **Customize:** a "Personalizar" dialog turns cards on/off and reorders them. *(Confirmed
  28/10/2026)* Stored **in the ledger** (a `meta` key with a small JSON, written through the same
  helper as other ledger-meta writes), so the same layout reaches the other computer, and it
  **counts as a change** (`change_counter` +1). Consequence the user accepted: customizing the Home on
  one machine makes the ledger "changed" there, and doing it on both before syncing leads to the
  "Mudou nos dois lados" choice.
- Cards load independently (one slow query does not block the rest) and each has its own empty
  state; with no budgets the card invites creating the first one.
- Layout follows the design system grid; no new colors; works from the narrowest window width.

**Acceptance criteria:**
- [x] Each card has a Go-backed service call (reusing S4, S5, S7, S8) and an empty state; the
  budget card count equals S4's.
- [x] The customize dialog toggles and reorders and persists in the ledger (one write, counter +1,
  integrity unchanged); after a send and a receive the other computer shows the same layout.
- [x] A failing card shows an inline error without hiding the others (Playwright, one mocked failure).
- [x] The existing Home e2e keeps passing; layout checked at the common widths in light and dark.
- **Out of scope:** drag-and-drop layout; a per-machine layout.

---

### M5-S10: Saved report filters

**As a** user, **I want** to save a set of filters on a report tab and bring it back with one click
**so that** I do not rebuild "Mercado nos dois cartões" every month.

**Added 28/10/2026 at the user's request; decisions *Confirmed* by the user the same day unless
marked as a proposal.** Builds on the S2 filter model and the Relatórios shell; ships right after S2.

**Decisions:**
- **Per tab** *(Confirmed)*: each tab (Gastos, Comparar tags, Patrimônio, Caixa) has its own saved
  sets. A set is applied only on its tab. Tab-specific filters it cannot use are not saved (for
  example no tags on Patrimônio).
- **What a set stores** *(Confirmed)*: tags (each with descendants), accounts and a **relative
  period** (the S2 shortcuts: this month, last month, last 3/6/12 months, year to date). A custom
  date range is **not** stored: saving while a custom range is active keeps the other filters and
  the dialog says the period was not saved (the user can pick a shortcut first).
- **Stored in the ledger** *(Confirmed)*, so the sets reach the other computer and each save, rename,
  update, default change and delete **counts as a change** (`change_counter` +1 through the
  ledger-meta helper). Same consequence as the Home layout: editing sets on both computers before
  syncing leads to the "Mudou nos dois lados" choice. Tables (new migration, hand-written):
  `report_filter_sets` (`id`, `tab`, `name`, `period` nullable, `is_default`, timestamps),
  `report_filter_set_tags` and `report_filter_set_accounts` (set id `CASCADE`, tag/account id
  `RESTRICT`). A partial unique index allows at most one default per tab; the name is unique per
  tab ignoring case and accents (checked in Go with `internal/textfold`).
- **Actions** *(Confirmed)*: save the current filters as a new set, apply, rename, delete, **mark as
  the default of the tab** (the tab opens with it applied, unless the URL already carries filters),
  and **update with the current filters** (overwrites the set without delete and recreate).
- **UI:** a "Filtros salvos" menu in the `ReportFilterBar` listing the sets of the tab (default
  marked), with "Salvar filtros atuais…" (name field), and per set apply, rename, update, set/unset
  default and delete (with confirmation). Applying a set fills the filter bar and the URL, and the
  bar shows which set is active until a filter is changed by hand.
- *(Proposal)* **Deleting a tag or account that a set uses:** refused with `tag_in_filter_set`
  (params: count; same pattern as `tag_in_budget`) until the set drops it or is deleted. Accounts
  with history are already never deleted. Alternative to confirm when starting: remove the tag from
  the sets silently, which is lighter but changes what a saved set means without telling the user.
- Errors: `filter_set_name_invalid`, `filter_set_name_duplicate`, `filter_set_not_found`,
  `filter_set_empty` (nothing to save: no tags, accounts or period), `tag_in_filter_set`.

**Acceptance criteria:**
- [x] Migration with the constraints above; the integrity check reports a set with a missing tag or
  account or two defaults for one tab.
- [x] Go tests: save, apply (returns the filter the S2 core understands), rename, update, delete,
  default (setting a new one clears the old), duplicate name ignoring case and accents, a custom
  range not stored, a tag in a set blocking tag delete, each write bumping the counter once.
- [x] The menu works by keyboard, shows the active set, and the default opens with a tab without
  overriding filters already in the URL.
- [x] Sets survive a send and a receive (rows of the ledger) and the schema check of M3.
- [x] Mocks mirror the rules; Playwright covers save, apply, rename, default on reopening the tab,
  update and delete.
- **Out of scope:** sharing sets between ledgers, sets on the Orçamento screen, a set of filters for
  the Home cards, storing a custom date range, exporting sets.

---

### M5 definition of done

On the user's real livro: at least five budgets exist (one default that repeats and one month
override); the current month shows each as *dentro*, *perto* or *estourou* and the numbers match
the register for the same tags and month; the spending-by-tree screen drills from a root to its
children and the total matches the register; a two-tree comparison shows the overlap; net worth over
the last 12 months ends at the Home figure; the projected cash flow reflects the real scheduled items
and the next fatura without counting it twice; the Home shows the budget status, spending, net worth
and the next bills, and can be customized; a filter set saved on the Gastos tab comes back with one
click, and the one marked as default opens with the tab. Checked by the user in the real Wails window. Automated
coverage: the Go query tests per report (including property tests for overlap and children + direct
= parent), the budget rules tests, the benchmark on 10,000 entries, Vitest for the pure helpers and
Playwright on mock bindings.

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
  - **Security:** `govulncheck` (Go dependencies), `pnpm audit` for the frontend (production deps),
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

- **T9: Follow-ups of M5 (found 29/10/2026; to be detailed before it starts).** Small items left
  by the M5 build, none of which blocks the milestone:
  - **Register links from reports:** the register is per account, has no all-accounts view and
    ignores `de`/`ate` in the URL, so the links from Gastos, Orçamentos and Comparar tags open one
    account without the period. Wanted: the register reads `de`/`ate`, and a cross-account list
    (or a clear rule for which account opens). This also unblocks S5's open criterion "the distinct
    total equals the register's total" (add that test).
  - **Caixa tab filter bar:** the period control of the shared bar does nothing on the Caixa tab
    (the tag control is already hidden); the saved-filters menu lives in the same bar. Hide the
    period control for that tab through a per-tab prop, and mark the lowest point on the chart (today
    it is in the summary and the table only). Add a service-level Go test for cash flow.
  - **Budgets:** the realized amount costs one query per budget (bounded, fine today); installments
    are tested as card entries on different dates, not through the installment-plan API.
  - **Reports on the Gastos tab:** the mock logs an unhandled `report_filter_unknown_tag` while the
    tags load after a reload; harmless in the tests, worth removing.
  - **Fixtures in git worktrees:** the Mercado Pago PDF fixtures are converted to CRLF in a fresh
    worktree because there is no `.gitattributes`; add `*.pdf binary` (and the other fixtures) so
    parallel work in worktrees runs the full Go suite.
  - **Home "Gastos do mês" card (found 02/11/2026 during the validation):** the card draws one
    bar per tag **tree** (root), so a spending tagged in two trees shows up twice (for example
    Alimentação R$ 560,00 and Quem R$ 85,00 for a month whose total is R$ 560,00). It is correct
    under the overlap rule and the card says so, but a root such as "Quem" says little about where
    the money went. Wanted: decide whether the card should show the first-level tags inside the
    main trees (or let the user pick which trees count), keeping the overlap notice.
  - **Home "Próximas contas" and "Próximos agendados" repeat each other (found 02/11/2026 during
    the validation):** the M5 card "Próximas contas" (forecasts with a known amount plus statements
    due within 90 days) and the older M4 card "Próximos agendados" list almost the same entries; only
    the new one has the statements. Wanted: decide whether to merge them or remove one.
  - **Out of scope:** new report types and the M5 validation itself (the user's).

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
    Chromium with `pnpm exec playwright install chromium`), and the commands of `AGENTS.md` and the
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
