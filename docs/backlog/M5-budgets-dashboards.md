# M5: Budgets + dashboards

> Milestone archived from [`backlog.md`](../backlog.md). Stories M5-S1 to M5-S10 are built and the milestone was validated by the user on 12/11/2026; follow-ups stay in the technical tasks (T9). Story IDs (for example `M5-S1`) stay valid; the progress log lives in [`../progress-log.md`](../progress-log.md).

**Goal:** the monthly review is done entirely in the app: set a ceiling per tag, see realized vs.
planned, see where the money goes by tag tree, see net worth and the coming months' cash, all from
one Home that summarizes it.

**Status:** detailed 28/10/2026; **all ten stories built 29/10/2026 (automated checks green); validated by the user on 12/11/2026; the milestone is done.** Follow-ups found while building are listed as T9. The main decisions were **confirmed by the user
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
click, and the one marked as default opens with the tab. Checked by the user in the real Wails window. **Validated by the user on 12/11/2026.** Automated
coverage: the Go query tests per report (including property tests for overlap and children + direct
= parent), the budget rules tests, the benchmark on 10,000 entries, Vitest for the pure helpers and
Playwright on mock bindings.

