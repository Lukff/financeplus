# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M4 are archived in [`backlog/`](backlog/) (one file per milestone).
> M5 is detailed, with proposed decisions to confirm before each story starts.
> UX1 (interface consistency and simplification, from the design review of 11/11/2026) runs alongside the milestones: 17 stories, proposals to confirm before each one starts.
> Last updated: 11/11/2026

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

## UX1: Interface consistency and simplification

**Goal:** the app reads as one calm product: the same thing looks the same everywhere, the common
path of each screen is short, and the rare options stay one click away. It is a cross-cutting track
(not a feature milestone, so it is not in the milestone table of `docs/project.md`) that can run in
parallel with the M5 validation and the later milestones.

**Origin:** a design review of the real app on 11/11/2026 (all main screens, dark and light themes,
wide and narrow window, collapsed sidebar), compared with the "FinancePlus Pomar" design system.
Finding ids (F1 to F17) and the sidebar findings (S1 to S5 of the review, not to be confused with
the story ids below) are kept in the stories for traceability. The review canvas (screenshots,
before/after mocks, proposals to the design system) is the private Claude Design artifact
`https://claude.ai/artifact/47UVc1NWdSWyjwt63LVYeg`, readable with the Artifact tool by the same
account; every story below is written to be understood without it.

**Decisions already taken (11/11/2026):**
- *Confirmed:* the sidebar goes to **6 destinations** with **Importar out of the sidebar** (the
  review's "option C"), and **"Novo lançamento" stays a plain button** (no split button, no arrow).
  Importar is reached from Contas, from the account register, from Início and by dropping a file on
  the window (see UX1-S15).
- *Proposals, to confirm when each story starts:* everything marked "Proposed decisions".

**Conventions for every story:**
- Same rules as the rest of the backlog: PT-BR through Paraglide, Pomar tokens and `fp-*` classes,
  Svelte 5 runes, English code and docs, one commit per story, `docs/` updated in the same change.
- A story that changes behavior shared across screens adds a changelog row to
  `docs/technical-decisions.md` and a row to `docs/progress-log.md` (what was verified and what
  was not).
- Visual changes are checked in the real window in the light and the dark theme (the mocks run
  in Chromium, which does not catch WebView2 differences; see the 11/11/2026 crash fixed in
  `ReportFilterBar`).
- Each story lists the `docs/` and Pomar updates it owes; UX1-S17 collects what is left over.

**Suggested order:** S1, S2, S3 (meaning fixes) → S4, S5, S7 (foundations) → S8, S9, S10 (dialogs) →
S11, S12, S13 (screens) → S14, S15 (navigation) → S6, S16, S17. S1 to S3 and S11 to S13 have no
dependencies and can run in parallel.

---

### UX1-S1: Liability registers read as spending, not as income

**As a** user looking at a credit card (or loan) register, **I want** a purchase to read as money
going out **so that** it is never mistaken for income.

**Evidence (F1, high):** in "Extrato de Cartão Verde" purchases appear as "+R$ 520,00" in green and
the balance as a positive number, the same look as a salary. The Pomar says ordinary expense stays
in `ink` and green is income. The register shows the split of the account as the books keep it
(debit positive); a credit card account is a liability, so a purchase is a credit and the sign is
inverted for the reader.

**Proposed decisions:**
- Presentation only, in the frontend (the Go core keeps debit positive and returns raw amounts).
  A pure helper maps a split to what the reader sees, by account type.
- Liability registers (credit card, loan): a purchase or withdrawal reads "−" in `ink`; a payment is
  a transfer between own accounts, so its amount uses the neutral transfer style (`fp-amount--transfer`),
  never green. The header number is "Devo agora" (text-amount-lg, no sign) and the running column is
  "Devo depois"; the word "Saldo" is not used on these accounts.
- Asset registers do not change. A receivable ("Dinheiro a receber") is an asset and does not change.
- Same convention wherever a liability amount is listed: the import review lines of a card, the
  invoice (Faturas) rows and the Início card "O que eu devo".

**Acceptance criteria:**
- [x] In a card register a purchase is "−R$ …" in `ink`, a payment is neutral and a refund is
  neutral or positive without turning the row green by mistake.
- [x] The header shows "Devo agora" as the main number; the balance column is "Devo depois".
- [x] Asset registers are unchanged (regression test on the existing register specs).
- [x] Vitest for the sign/label helper (card, loan, bank, wallet, receivable); Playwright on the
  mock bindings for a card register.
- [x] The min/max amount filters of a liability register need no change: they compare the absolute
  amount (`ABS(r.amt)` in `internal/db/register.go`), so they match what the reader sees whatever the
  sign (checked 11/11/2026; keep a test that says so).
- [ ] `docs/technical-decisions.md` changelog row (done); Pomar rule (left to UX1-S17) "values in liability accounts"
  (table: purchase/withdrawal, payment/deposit, what the balance is called).

**Shipped 11/11/2026:** `frontend/src/lib/liability.ts` (`amountView`, `balanceKind`) drives the register; the Início "O que eu devo" card, the Faturas rows and the card import review already showed debts unsigned or as statement amounts in `ink`, so they did not change.

**Out of scope:** changing how splits are stored or how reports sum them; reconciliation rules.

---

### UX1-S2: Charts use the tag's own color

**As a** user, **I want** a tag to have the same color in every screen **so that** I recognize it
without reading the legend.

**Evidence (F2, high):** tags, the register and budgets color a tree by its slot (`tag-1` to
`tag-8`); Início ("Gastos do mês") and Relatórios use `rankColor(index)`, the position in the
ranking of the period. With the test livro, five of eight trees change color between the chip and the
chart (Transporte is green in the chip and amber in the chart; Quem, Lazer, Saúde and Limites also
change; Limites becomes grey "Outras tags"). The M5 shared rules say "the tag's slot so Mercado is the
same color everywhere".

**Proposed decisions:**
- Root level (the trees): the bar, stacked column, legend dot and tooltip use `tagColor(tag.colorSlot)`.
  The ranking decides the order only.
- More trees than slots, or "Sem tags": neutral, as today.
- *Confirmed 11/11/2026:* inside a drill (children of one tree) the children use **tones of the
  parent's color** (lighter and darker steps of the same slot), as their chips already do (a child chip
  takes the root's color). The bars keep their label and value, so tone is never the only cue.
- *Confirmed 11/11/2026:* in "Comparar tags", two selected tags of the same tree also use **tones of
  the tree's color**: the first keeps the slot color, the next ones take lighter or darker steps, and
  the tag name stays in the legend and the tooltip.
- The tone steps come from one helper (`tagToneColor(slot, index, count)`) with a minimum lightness
  gap between steps, checked at 3 and 4 children; more children than steps fall back to the
  tone of the last step plus the label.

**Acceptance criteria:**
- [x] A root tag has the same color in Tags, the register, Orçamento, the Início card, every
  Relatórios tab and the legends.
- [x] `rankColor` is no longer used for root series; a single helper (`tagSlotColor`) is used by the
  Home card, Gastos (bars and stack) and Comparar tags.
- [x] Drill and same-tree comparison use the tone helper, covered by Vitest (steps are distinct
  at 2, 3 and 4 children in both themes; the first tone equals the slot color).
- [x] Playwright: the color of a root bar equals the chip color of the same tag.
- [ ] (left to UX1-S17) Pomar rule in "Data visualization": "the tag's slot defines its color on every surface".

**Shipped 11/11/2026:** `tagSlotColor` and `tagToneColor` in `frontend/src/lib/charts/chartColors.ts`; tones are CSS `color-mix(in oklab, var(--tag-N) …, white|black)` steps (0, 45 % white, 40 % black, 72 % white), so they follow the theme with no JS; "Direto em X" in a drill takes the next tone.

**Out of scope:** changing the palette itself (UX1-S3).

---

### UX1-S3: Tag palette without red and with distinguishable neighbours

**As a** user with any color vision, **I want** the eight tag colors to be easy to tell apart and
not to look like errors **so that** a tag is never read as a warning.

**Evidence (F3):** `tag-3` (mint, `#1baf7a`) and `tag-6` (green, `#008300`) are two greens;
`tag-8` (`#e34948`) is close to `negative` and to the pink `tag-5`. In the test livro the "Limites"
tree is red and reads like an overspending alert.

**Proposed decisions:**
- *Confirmed 11/11/2026 (option B):* remove the red and the second green; since S2 derives tones from
  each slot, the slots must differ by **hue family** and keep lightness room for the tones.
  Light-theme fills measured on 11/11/2026 (WCAG contrast on `#ffffff`; CIEDE2000 distances):
  1 `#2a78d6` (4.4) · 2 `#e8612c` (3.4) · 3 `#1b9a6c` (3.6) · 4 `#b07d00` (3.6) · 5 `#d4558c` (3.8) ·
  6 `#8a5a2b` (5.9) · 7 `#0089a3` (4.1, unchanged) · 8 `#a23c9b` (5.7). *Amended 11/11/2026 with the user:* this order failed the Pomar neighbour rule for deuteranopia (7 and 8), so the same colours ship as 1 blue, 2 orange, 3 green, 4 pink, 5 amber, 6 teal, 7 brown, 8 magenta. Against today's palette: the smallest
  distance between two slots in normal vision goes from 13.3 to 16.1; every fill is at least 3.4:1
  (today: amber 2.2, rose 2.7, mint 2.8); slot 8 is no longer 11 away from `negative`.
- Known costs, accepted: orange and amber (slots 2 and 4) get closer in deuteranopia (9.6 to 3.9) and
  slot 6 (brown) leaves little room for darker tones; slot 8 (magenta) is 16 from the accent violet
  `#6a45d8`. The labels on every chart cover the first; check the other two in the real window.
- The dark theme values are derived from these (same hue, lightness raised until the fill reaches
  3:1 on `surface`), with `tag-N-bg` and `tag-N-ink` recomputed to 4.5:1, and recorded with the light
  ones.
- Check chip text (`tag-N-ink` on `tag-N-bg`) at 4.5:1 in both themes and chart fills at 3:1 on
  `surface`, and run the same check on the sequential and diverging scales that reuse these hues.
- Existing tags keep their slot number, so their color changes; say so in the changelog.

**Acceptance criteria:**
- [x] New `tag-1` to `tag-8` values in the Pomar and in `frontend/src/lib/design/tokens.css` and
  `tokens.json` (a deliberate change of the vendored snapshot, recorded in `technical-decisions.md`).
- [x] No tag slot is within a perceptual distance of `negative` or of another slot below the agreed
  threshold (script in the story, result in the progress log).
- [ ] Chips and charts verified in the real window, light and dark.

**Shipped 11/11/2026:** `frontend/scripts/tag-palette-check.mjs` (no dependencies; `--write` updates `tokens.json`) derives the dark fills (raised only where under 3:1 on `surface`: slots 6 `#906031` and 8 `#a741a0`) and the chip `bg`/`ink` of both themes, and fails under 3:1 for fills, 4.5:1 for chips or a CIEDE2000 distance of 10 between slots or to `negative`. Result: min fill 3.06, min chip 6.01, min slot-slot 15.0, min slot-negative 16.4. The sequential (violet) and diverging (orange/blue) scales do not reuse the removed hues and were left as they were.

**Depends on:** UX1-S2 (so that the new colors show everywhere at once). **Out of scope:** the number of
slots.

---

### UX1-S4: One page container for every screen

**As a** user, **I want** the title and the content to start in the same place on every screen
**so that** moving between screens does not make the page jump.

**Evidence (F10, F11):** the title and content start at x=154 px in Contas, Tags, Favorecidos,
Importar and Agendados, and at x=164 px in Início, Orçamento, Relatórios and Configurações; the title
sits at y≈35 in some and y≈45 in others (measured in a maximized window). On a wide window the register and the
import review leave ~800 px empty between the description and the value, the "Hora" column is always
empty, and the cards of Tags and Configurações are narrow and glued to the left.

**Proposed decisions:**
- One layout component (or `fp-page` class) owns the margins (`space-8`), the title (`text-title-2`)
  and a content `max-width` token `size-content` (proposal 1280 px). Screens declare `wide` (cards,
  centered column up to `size-content`) or `work` (tables, full width), reusing `Route.layout`.
- The "Hora" column appears only when some listed entry has a time.
- Cards of Tags and Configurações use the container's width, not a fixed narrow width.

**Acceptance criteria:**
- [x] On every route the `h1` has the same left and top position (±1 px) at three window widths
  (a Playwright test measures it across the routes).
- [x] The register and the import review keep readable line length on a 2560 px window.
- [x] "Hora" hidden when empty (register and review).
- [x] *Found and fixed 12/11/2026 in the real window:* the "Cópias de segurança" card of Configurações is still narrow while the other cards take the container width.
- [x] The existing screens keep their content; no screen-specific margins remain.
- [ ] (left to UX1-S17) Pomar: `fp-page`, `size-content` and the two layouts documented.

**Shipped 11/11/2026:** `<main>` owns the padding (`--page-pad` = `space-8`, as the Pomar asks; first shipped as a clamp and corrected the same day) and wraps every screen in `.fp-page` (`data-layout` from `Route.layout`, `max-width: var(--size-content)` = 1280 px, defined in `app.css`); titles are `fp-page-title`. *Deviation from the proposal:* `wide` pages are left-aligned like `work` ones, not centered, because a centered column would move the `h1` away from the shared position; both layouts share the 1280 px cap, which also gives the register and the review a readable line on a 2560 px window. The register and card statement back buttons moved to the right-hand actions so the title keeps its x. The import review has no "Hora" column, so only the register changed. `Sync`, `SyncChoice` and the dev screens keep their narrow blocks.

**Out of scope:** the sidebar (UX1-S14).

---

### UX1-S5: A row has one visible action and a menu for the rest

**As a** user, **I want** each row to show only the action I use most **so that** lists are calm and
a deletion is never one stray click away.

**Evidence (F4):** Agendados repeats four text actions per row (Marcar como realizado, Mudar só
esta, Pular esta, Excluir esta) and the same four appear in the open statement of a card; the
register shows four icons per row; the import review repeats "Adicionar tags / Detalhes" on 17 rows.
"Excluir esta" has the same style as "Pular esta" although the Pomar reserves `negative` for deletion.

**Proposed decisions:**
- New accessible menu component (`Menu` + `RowActions`): a button "⋯" with `aria-label`,
  `aria-haspopup`, `aria-expanded`; opens with Enter or Space, arrows move, Esc closes and returns the
  focus. Deletion is the last item, separated and in `negative` with an icon.
- Agendados and the statement rows: primary action visible ("Marcar como realizado"; "Definir valor"
  when the amount is unknown, as the primary button), the others in the menu.
- Register rows: reconciliation state stays visible; details, edit and the menu show on hover and on
  focus-within (keyboard users reach them with Tab, always).
- Import review: "Adicionar tags" stays the visible action; "Detalhes" goes into the menu.
- Reuse the pattern of the `ReportFilterBar` panels for focus handling, but never close a menu from
  `focusout` while a pointer press is inside it (the 11/11/2026 crash).

**Acceptance criteria:**
- [x] The menu component with Vitest/Playwright for keyboard, focus return and the press-inside
  case.
- [x] Agendados (both lists), the statement rows, the register and the review use it.
- [x] No deletion shares the style of a neutral action.
- [x] Existing specs updated (`Excluir esta`, `Pular esta` now live in the menu).
- [ ] (left to UX1-S17; screen reader pass not done) Pomar: "row actions" and `fp-menu`; checked with a screen reader label pass.

**Shipped 11/11/2026:** `Menu.svelte` and `RowActions.svelte` (logic in `frontend/src/lib/menuNav.ts`); the popup uses `popover="manual"` (top layer) so the register scroller does not clip it, closes on `pointerdown` outside, Esc, Tab, scroll and resize, never on `focusout`. When the amount is unknown, "Definir valor" is the visible action (it opens "Mudar só esta") and "Marcar como realizado" moves into the menu. The schedule list keeps the pencil visible; pause/resume and delete are in the menu.

**Out of scope:** bulk actions (the batch bar stays).

---

### UX1-S6: Small consistency fixes

**As a** user, **I want** the small details to say one thing **so that** nothing makes me stop and
wonder.

**Items (each is a separate checkbox and can ship alone):**
- [x] **F12, register tag chips:** a chip is never cut ("Que…"); show the ones that fit and `fp-chip--more`
  "+N", with the full list in a tooltip.
- [x] **F13, Faturas:** one status per statement (Aberta, A pagar, Paga), not "Fechada" and "Paga"
  stacked.
- [x] **F14, Início "Neste mês":** Recebi, Gastei and Sobrou are three metrics of the same size
  (`fp-metric`, delta as a badge); in a narrow window they wrap as a group, never leaving one alone.
- [x] **F15, "Ajustar saldo inicial":** replace the flag icon (Contas list and register) with a
  coherent icon and a visible label for the rare action.
- [x] **F16, picker of livros:** center the column vertically and give it a comfortable width; delete
  moves out of the row's quick actions (into the row menu of UX1-S5 or behind the pencil).
- [x] **Início:** the label of the "Personalizar" link and its place (it floats above the cards) are
  reviewed so it reads as a button.

**Acceptance criteria:** each item above checked in the real window, light and dark; the specs that
read the old texts updated; one progress-log row listing what shipped.

**Shipped 12/11/2026:** the register shows the first tag and an `fp-chip--more` "+N" whose title and accessible name list the others; Faturas shows one badge (Paga, Paga em parte, Aberta or A pagar); "Neste mês" shows three `fp-metric` of the same size with an arrow on Sobrou/Faltou, stacking together in a narrow card; "Ajustar saldo inicial" uses Lucide `scale` with a visible label in Contas; the ledger picker is centered, 720 px wide, with delete in a "⋯" menu; "Personalizar" is a secondary button.

**Depends on:** UX1-S5 for F16. **Out of scope:** new features.

---

### UX1-S7: The value is the protagonist and a field has one focus ring

**As a** user, **I want** the amount I am typing to be the biggest thing in the dialog **so that**
I can check it at a glance.

**Evidence (F8):** in "Novo lançamento" the amount field shows "0,00" at 13 px and has two concentric
focus rings; "Nome da conta" in "Nova conta" has the same double ring. The Pomar's first principle
is that the number is the subject and defines `text-amount-lg` (30 px).

**Proposed decisions:**
- `MoneyInput` gets a `size="lg"` for the main amount of a dialog (Novo lançamento "Quanto", Novo
  agendamento "Valor", the budget ceiling); `md` for secondary amounts (saldo inicial).
- One ring per field: the wrapper shows `:focus-within` and the inner input has no outline (applies
  to every `fp-control`).
- No change to parsing or to the centavos contract.

**Acceptance criteria:**
- [x] The main amount of the three creation dialogs and the budget dialog is `text-amount-lg`.
- [x] No double ring in any input, select or money field (visual check in both themes; a Playwright
  check that the inner element has no visible outline).
- [x] Existing money-field specs pass unchanged.
- [ ] (left to UX1-S17) Pomar: "amount field in dialogs" and the single-ring rule.

**Shipped 11/11/2026:** `MoneyInput size="lg"` on Novo lançamento "Quanto", Novo agendamento "Valor" and the budget "Limite do mês" (Nova conta keeps "Saldo inicial" at `md`, as decided); the double ring came from the vendored `.fp :focus-visible` outline beating `.fp-input { outline: 0 }`, fixed in `app.css` with no change to the vendored snapshot.

**Depends on:** none. **Out of scope:** the layout of the dialogs (S8 to S10).

---

### UX1-S8: Nova conta asks three things

**As a** user creating an account, **I want** to choose the type, the name and the balance **so
that** I am done in seconds.

**Evidence:** the dialog has eight equal-weight type buttons (two with two-line labels), "Onde fica"
(a hierarchy decision the app already suggests), the opening balance and three support paragraphs;
for a card it adds "Fecha dia" and "Vence dia" and a long explanation. 11 controls (13 for a card).

**Proposed decisions:**
- Types in a 4×2 grid with short single-line labels (Corrente, Poupança, Carteira, Cartão,
  Investimento, Empréstimo, A receber, Renda); full names in the `title`/accessible name.
- "Onde fica" becomes a line "Entra em O que eu tenho › Bancos · mudar"; "mudar" opens the picker.
- One line of support per field at most; the card's days explanation shortens to one line.
- The create button keeps its label ("Criar conta").

**Acceptance criteria:**
- [x] Three decisions visible for a bank account; four for a card (days in one row).
- [x] The suggested group is still applied when the person does not touch "mudar".
- [x] The accessible names of the types are the full names; keyboard order unchanged.
- [x] Specs for creating each kind still pass; a new one covers "mudar".
- [x] Texts in Paraglide; no accounting terms.

**Shipped 12/11/2026:** type chips in a 4×2 grid with short labels (full names as accessible name and `title`, no icons); "Nome"; "Quanto tem nela hoje? (opcional)" or, for a card, "Quanto deve hoje? (opcional)"; card days in one row with one line; the line "Entra em O que eu tenho › Bancos · mudar" ("mudar" swaps it for the existing picker, "Onde entra"). The dialog title stays "Qual conta vamos cadastrar?". `card_days_hint` is shorter everywhere it is used.

**Depends on:** UX1-S7. **Out of scope:** the account tree screen.

---

### UX1-S9: Novo agendamento, part 1: the essentials and a recurrence sentence

**As a** user scheduling a bill, **I want** to say what it is, how much and when in a few fields
**so that** the common case takes seconds.

**Evidence:** the dialog is 343 px wide and holds 36 controls, about 900 px tall (it scrolls), with
a box "Repetir" inside the dialog, a segmented control inside it and another one ("Termina") inside
another box; 8 of 13 fields are optional but visible; the "Próximas datas" are a raw list of six
dates.

**Proposed decisions:**
- Visible on opening (13 controls): type (Gastei/Recebi/Transferi), name, value with its kind
  (fixo / estimado / não sei, a small segmented control), "Saiu de → Foi para", "Repete" as a
  sentence ("todo mês, no dia 11") and the next dates.
- The five recurrence modes become options of the sentence's first select ("todo mês", "no último
  dia do mês", "a cada…", "nos dias da semana", "num dia da semana do mês"); the rest of the
  sentence adapts ("no dia [11]", "a cada [2] [semanas]"…). The recurrence rule model
  (`schedule.Rule`) and its Go tests do not change.
- Preview in natural language with the weekday: "Próximas: qua 11/11 · sex 11/12 · seg 11/01 ·
  qui 11/02 · qui 11/03".
- The "faltam nome e valor" text moves to the footer.

**Acceptance criteria:**
- [x] Every rule the five modes can express today can still be created, edited and shown (a
  table-driven Vitest of sentence ↔ `Rule`, plus the existing Go catalog unchanged).
- [x] Opening an existing schedule shows its sentence; "Mudar só esta" and the occurrence dialog are
  unaffected.
- [x] The default dialog fits 700 px of window height without scrolling when "Mais opções" is closed.
- [x] Playwright for each mode and for the preview.
- [x] Texts in Paraglide, no jargon ("vazio: todos", "nunca" disappear from the main view).

**Shipped 12/11/2026:** the sentence is the existing `RuleForm` (`ruleFromForm`/`formFromRule` in `frontend/src/lib/schedule.ts`, round-trip Vitest over 11 cases; `schedule.Rule` and Go untouched); preview of 5 dates with the weekday ("(era dom 05/04)" when moved); the optional fields sit unchanged behind a closed "Mais opções" until UX1-S10 (it opens when an edited schedule uses them); "Falta: nome e valor" in the footer through a new `footerNote` of `Dialog`. Not checked: the weekday and nth modes at 700 px.

**Depends on:** UX1-S7. **Out of scope:** the options panel (S10).

---

### UX1-S10: Novo agendamento, part 2: "Mais opções"

**As a** user, **I want** the rare scheduling options to be one click away **so that** the common
screen stays short.

**Proposed decisions:**
- A closed-by-default "Mais opções" holds tags, favorecido, "Começa em" and "Termina" (as a select:
  nunca / em uma data / depois de N vezes), the months filter ("Todos os meses · escolher meses",
  the twelve toggles only after the click) and "Cai em fim de semana".
- The summary line stays visible when the panel is closed ("Internet · ~R$ 119,90 · todo mês, no
  dia 12") and the panel remembers its state per session only.
- No box inside a box: at most one container level inside the dialog.

**Acceptance criteria:**
- [x] All the fields of today are reachable and saved as before (the month filter, start, end, weekend
  rule, tags and favorecido round-trip through create and edit).
- [ ] (not measured) The expanded dialog scrolls inside the dialog only when the window is shorter than 700 px.
- [x] The state of the panel is open when the edited schedule uses any of these options.
- [x] Keyboard: the panel toggle is a button with `aria-expanded`; Tab order follows the visual order.
- [ ] (left to UX1-S17) Pomar: "creation dialog pattern" (at most 6 visible controls when opening where possible, optional
  fields in "Mais opções", at most one container level, one support line per field).

**Shipped 12/11/2026:** closed, the panel shows the summary line ("Internet · ~R$ 119,90 · todo mês, no dia 12", without the amount when unknown); open: Tags, Favorecido, "Começa em" beside "Termina" (select nunca / em uma data / depois de N vezes), "Meses" as "Todos os meses · escolher meses" revealing the 12 toggles, and the weekend rule. Opens by itself on edit when an option is used; remembers its state in memory until the app closes.

**Depends on:** UX1-S9.

---

### UX1-S11: Orçamento shows only what differs

**As a** user, **I want** the budget list to show the exceptions and the useful numbers
**so that** I do not read the same words on every row.

**Evidence (F5):** "Todo mês" on every row, "Previstos neste mês: R$ 0,00" on most, the month shown
three times (text, native month field, a lone calendar icon at the far right) and a very wide tag
column.

**Proposed decisions:**
- The default is the rule: no badge. Only exceptions get "Só neste mês" (`fp-badge--warning`).
- "Previstos" appears only when greater than zero, joined to "Restam" in one line.
- One month control: arrows around the month text, and the text opens the calendar.
- "Histórico", "Mudar só neste mês" and "Excluir" follow UX1-S5 (a visible "Histórico" and a menu).

**Acceptance criteria:**
- [x] No "Todo mês" badge; exceptions are marked.
- [x] "Previstos" only when > 0; screen readers still get the full figures.
- [x] A single month control, keyboard operable; the URL parameter `mes` still works.
- [x] Existing budget and budget-progress specs updated (they read "Todo mês").
- [x] Rows are not clipped in a 960 px window.

**Shipped 12/11/2026:** previous arrow, a month-text button that opens the native picker (the input stays only as the hidden host of the picker) and next arrow; "Restam R$ X · Previstos R$ Y" on one line; "Histórico" and the pencil visible, "Mudar só neste mês" and "Excluir orçamento" in `RowActions`.

**Depends on:** UX1-S5 for the menu (the rest is independent).

---

### UX1-S12: Relatórios: one control per decision

**As a** user, **I want** each report to have one way to choose the period and one indication that it
is a projection **so that** the filters are quick to read.

**Evidence (F6, F17):** in Patrimônio the shared period select and the 6/12/24/Tudo buttons choose the
same window, and with "Mês passado" selected the label says "Hoje" next to the value of the end of
that month; the segmented buttons wrap their text ("6 / meses"); in Caixa "Projeção" appears as a
badge, a sentence and a pill; the net worth axis starts at 0 and flattens a 26k change over 80k.

**Proposed decisions:**
- Patrimônio uses the shared period control only (3, 6, 12, 24 months, tudo, personalizado); the
  value label is "Hoje" only when the period ends today, otherwise "Em 31/10/2026".
- `fp-seg`: segmented buttons never wrap (min width, `white-space: nowrap`) and use `aria-pressed`.
- Caixa: one strip (`fp-strip`, info variant) "Projeção: não é o saldo real…" plus the accounts
  control as a normal select-like button.
- Net worth chart: automatic y domain (with padding), or a toggle "a partir de zero".

**Acceptance criteria:**
- [x] No duplicated period control (Patrimônio done; *reopened and fixed 12/11/2026, the shared filter bar is hidden on Caixa:* in the real window Caixa still shows the shared "Período" and "Contas" of the filter bar next to its own 3/6/12-month horizon and accounts button); the "meses" URL parameter keeps working (redirect or mapping).
- [x] The value label never says "Hoje" for a past date.
- [x] No text wraps inside a segmented control at 960 px.
- [x] One "Projeção" indication on Caixa.
- [x] Specs for Patrimônio and Caixa updated; shared filter spec still passes.
- [ ] (left to UX1-S17) Pomar: `fp-seg`, `fp-strip` and "one control per decision".

**Shipped 11/11/2026:** the shared period gains "Últimos 24 meses" and "Tudo", offered only on Patrimônio (saved filter sets cannot hold them, like a custom range); an old `meses` link (6, 12, 24, `todos`) maps onto that period when no `periodo`/`de`/`ate` is given; the net worth y axis follows the data with 15 % padding (`LineChart` `zeroBased={false}`); `.fp-segment` buttons never wrap (override in `app.css`, the vendored snapshot is unchanged); the strip is the app-level `fp-strip` (variants info, warning, negative, forecast) with an `fp-badge--info` "Projeção" and one sentence, as the review canvas proposes, until the Pomar has it.

**Depends on:** none (UX1-S4 helps with spacing).

---

### UX1-S13: Caixa groups what repeats and asks later

**As a** user, **I want** the unresolved items of the projection grouped **so that** I fix each
one once.

**Evidence (F7):** "Conta de luz, sem valor definido" repeats six times (one per month of the
horizon); the question "De qual conta você paga a fatura?" comes before the numbers and in a card
narrower than the others.

**Proposed decisions:**
- "Fora da projeção" groups by item: one row "Conta de luz · 6 ocorrências sem valor definido, de
  20/11/2026 a 20/04/2027" with one "Definir valor" (it fixes the schedule, not each occurrence).
- The payer question is a row of the same list ("Cartão Roxo · De qual conta você paga a fatura?")
  below the summary numbers, as a select; the choice is remembered as today (until the app closes).

**Acceptance criteria:**
- [x] One row per item with the count and the date range; the link goes to the schedule.
- [x] The question appears below the summary and disappears once answered; the projection updates as
  today.
- [x] Spec for `reports-cashflow` updated; the Go cash flow is untouched.

**Shipped 12/11/2026:** `groupPending()` in `frontend/src/lib/cashFlow.ts`; "Fora da projeção" is one card below the summary numbers with one row per item (badge, name, text, action), the payer question as a "pergunta" row with a select; overdue occurrences of one schedule also group ("N ocorrências que não aconteceram, de … a …", "Resolver"); items without a schedule stay one row each. "Definir valor" opens Agendados (not the schedule itself).

**Depends on:** UX1-S12 (strip) is nice to have, not required.

---

### UX1-S14: Navigation, part 1: Planejar and Organizar

**As a** user, **I want** the sidebar to show a few destinations **so that** the app feels simple.

**Evidence (review S1 to S5):** nine flat destinations (twelve elements in the column, thirteen
with the sync chip), five different natures mixed, the Pomar says Ctrl+1…7, the code comment says
1…8 and the app has 9. Agendados and Orçamentos feed the same forecast; Tags, Favorecidos and the
import Regras are the same vocabulary of classification.

**Proposed decisions:**
- *Planejar* (`/planejar`) with tabs **Contas fixas** (today's Agendados), **Orçamento** and
  **Sugestões (n)** (today's Sugestões tab) in one flat level; the overspending badge of the sidebar
  moves to this item.
- *Organizar* (`/organizar`) with tabs **Tags**, **Favorecidos**, **Regras** (the Regras tab leaves
  Importar; the review keeps a link "Regras").
- Old paths (`/agendados`, `/orcamentos`, `/tags`, `/favorecidos`) redirect to the new tab, keeping
  query parameters (`mes`, `no`…).
- The sidebar order by use: Início, Contas, Importar, Planejar, Relatórios, then at the foot Organizar
  and Configurações (7 destinations, Ctrl+1…7). UX1-S15 then removes Importar.
- Existing screens become tabs without being rewritten.

**Acceptance criteria:**
- [x] The two new routes with tabs, deep links and the browser back behaviour of the other tabbed
  screens (Relatórios).
- [x] The old paths redirect; the budget month and tag filters in the URL survive.
- [x] `routes.ts`, the shortcuts (Ctrl+1…7) and the shortcuts dialog list match the sidebar.
- [x] The pending-count badges (budget overspending) show on Planejar.
- [x] E2E helpers (`goTo`) and the specs that name "Agendados", "Orçamentos", "Tags" or "Favorecidos"
  updated; the rail (collapsed) variant checked.
- [ ] Pomar: screens list and shortcuts (left to UX1-S17); `technical-decisions.md` changelog row (done).

**Shipped 12/11/2026:** `/planejar` (Contas fixas, `?aba=orcamento`, `?aba=sugestoes`) and `/organizar` (Tags, `?aba=favorecidos`, `?aba=regras`), each tab a navigation with a shared `PageTabs`; `redirectPath()` in `frontend/src/lib/routePaths.ts` rewrites `/agendados`, `/orcamentos`, `/tags`, `/favorecidos` and `/importar?aba=regras` in place keeping the query; the import review keeps a "Regras" link.

**Depends on:** UX1-S4 (page container) is recommended. **Out of scope:** Importar (S15).

---

### UX1-S15: Navigation, part 2: Importar leaves the sidebar

**As a** user, **I want** to import a statement from where the account lives **so that** the sidebar
stays short and the action is still easy to find.

**Decisions:** *Confirmed 11/11/2026* (Importar out of the sidebar; "Novo lançamento" stays a plain
button). The four doors below are proposals.

**Proposed decisions:**
- `/importar` stays as a hidden route (like `/sincronizacao`); the sidebar goes to 6 destinations
  and Ctrl+1…6 (Início, Contas, Planejar, Relatórios, Organizar, Configurações).
- Door 1, Contas list: a secondary "Importar extrato" button (shortcut **I**, shown as `fp-kbd`) next
  to "Nova conta"; the account row shows "n a revisar" when it has a review queue; the same count is
  the badge of the sidebar item Contas.
- Door 2, an account's register: "Importar extrato" in the header, opening the importer with the
  account already chosen (removes one step).
- Door 3, Início: a strip "n lançamentos estão esperando tags · Revisar agora" only when there is
  a queue; in an empty livro, an invitation "Comece trazendo o extrato do seu banco" with
  "Importar extrato" and "Prefiro lançar à mão".
- Door 4, dropping a file anywhere on the window: an overlay "Solte para importar" with the account
  choice. *Checked 11/11/2026:* feasible with plain HTML5 drag and drop: `ImportFlow` already listens on
  `<svelte:window>` (`ondragover`/`ondrop`, `preventDefault` so the webview does not open the file) and
  reads the dropped `File`, with no Wails event involved. The listener has to move to the app level so it
  works from any screen. *Still to check in the real window:* the importer's own drop zone must keep working and the
  webview must not navigate to the file.
- The screen is titled "Importar extrato", has a back arrow to the screen of origin and three tabs
  (Importar, A revisar (n), Histórico); Regras moved to Organizar (UX1-S14).

**Acceptance criteria:**
- [x] Doors 1 to 3 and the shortcut work; door 4 works in the real window or is dropped with a note
  in the progress log (it is not needed to close the story).
- [x] The importer receives the account from the register and from the drop; without one it behaves
  as today.
- [x] The queue count agrees between the account row, the sidebar badge, the Início strip and the "A
  revisar" tab.
- [x] The screen keeps the existing import specs passing (they now start from Contas).
- [ ] Shortcuts dialog updated (done); Pomar left to UX1-S17; rail mode only shows a dot (not checked by eye).

**Shipped 12/11/2026:** six destinations and Ctrl+1…6; `/importar` hidden, titled "Importar extrato", with a back arrow at the end of the title row (as in the register) and Contas marked; door 1 button with `I` and "n a revisar" per account (from `ReviewService.List` per account; tab, sidebar badge and Início strip from `ReviewService.Count`, all through `reviewState`); door 2 `/importar?conta=id`; door 3 strip and an empty-livro invitation (heuristic: accounts exist, all zero, nothing this month, no queue); door 4 overlay "Solte para importar" from any screen except the importer, with "Escolher depois" as default account, tested with synthetic drops only.

**Depends on:** UX1-S14. **Out of scope:** changing how files are parsed or reviewed.

---

### UX1-S16: Align the keyboard promises

**As a** user (and as a maintainer), **I want** the documented shortcuts to be the real ones **so
that** nobody looks for something that does not exist.

**Evidence (F9):** the Pomar and the design brief describe a command palette (Ctrl+K) and a search
shortcut ("/"); the app has neither and its shortcuts dialog does not list them. The Pomar says
Ctrl+1…7, the code comment says 1…8, the app has 1…9 (and 1…6 after UX1-S15).

**Proposed decisions:**
- This story only aligns the promises: the shortcuts dialog, the `routes.ts` comment and the Pomar
  README list the real ones, and the palette is marked "planned" in the Pomar.
- Building the palette is a separate, larger story, to be written when it is wanted (it is in
  the Ideas list below).

**Acceptance criteria:**
- [ ] The three sources agree after UX1-S15 (the app's dialog and `routes.ts` agree; the Pomar README, which still lists Ctrl+1…7, Ctrl+K and "/", is updated in UX1-S17).
- [x] "I" (importar) and the final Ctrl+N map are in the shortcuts dialog.
- [x] A test fails if the sidebar and the shortcuts list drift apart (one source of truth).

**Shipped 12/11/2026:** the shortcuts dialog is generated from the same registry as the sidebar; `navigation.spec.ts` fails if the sidebar, the "Ir para …" entries and the Ctrl+number keys differ in names or order; "I" is listed as "Importar extrato".

**Depends on:** UX1-S15.

---

### UX1-S17: Bring the Pomar and the vendored snapshot up to date

**As a** maintainer, **I want** the design system to describe what shipped **so that** the next
screen is built from rules, not from copying the last one.

**Scope:** collects the rules and components that the stories above introduce, if their own
acceptance criteria did not already add them:
- Rules: values in liability accounts (S1); a tag's color belongs to the tag (S2); no repeating the
  default and no secondary zeros (S11); one control per decision (S12); creation dialog pattern (S10).
- Components and tokens: `fp-page`, `size-content` (S4); `fp-menu`/row actions (S5); `fp-seg`, `fp-strip`
  (S12); `fp-metric` (S6); `fp-chip--more` usage (S6); the new tag palette (S3); the amount field in
  dialogs (S7).
- Content: the shortcuts and screens lists (S14 to S16); the icons list (`ellipsis`, an adjust-balance
  icon, `calendar-days`).

**Acceptance criteria:**
- [x] The Pomar artifact (`https://claude.ai/artifact/VXSBayBiSHiHnGgRX6gCfJ`) and the vendored
  `frontend/src/lib/design/` agree (tokens, `bundle.css`, README sections).
- [x] `docs/technical-decisions.md` has the changelog rows of the vendored snapshot changes.
- [x] A final pass in the real window, light and dark, of the screens touched by UX1 (recorded in
  the progress log).

**Shipped 12/11/2026:** Pomar version 1794486686-776d: "Valores em contas devedoras" (valores.md), the new palette, validation rules, "a cor pertence à tag" and tones (dados.md), row actions, "não repita o padrão nem mostre zero" and "um controle por decisão" (densidade.md), the creation dialog pattern (new dialogos.md), the six screens, shortcuts (Ctrl+K and "/" marked planned) and icons (README), `size-content`, and in bundle.css `fp-page`, `fp-strip`, `fp-menu`/row actions, the segment no-wrap, one focus ring, select options, `fp-money` at `text-amount-lg`, toasts that let clicks through and the transparent chart tooltip container; new Menu, Strip and Page READMEs. The vendored `tokens.json` and `bundle.css` are byte-identical to the Pomar; `app.css` keeps only `--page-pad` and the html/body/#app rules, and Menu, RowActions, MoneyInput and ToastHost lost the local styles that moved to the bundle.

**Depends on:** the other UX1 stories (it can be done piecemeal as each one lands).

---

### UX1-S18: Follow-ups from the user's review of 12/11/2026 (to detail before starting)

Observed by the user in the real window; each needs a design decision first (proposal, then confirm):
- [x] **"Alterações não enviadas" is in a bad place:** the sync status sits under the livro button at the
  top of the sidebar, small and easy to miss or misread. Decide where the sync state lives (sidebar foot next
  to "Recolher", a `SyncStatus` chip in the page header, or the livro menu) and what it says and links to.
- [x] **Expand charts:** let a chart open larger (a full-width or dialog view, with the table) from Início
  and Relatórios cards. Decide the gesture (button in the card header, click on the title) and whether the
  expanded view keeps the filters.
- [x] **A subtler "Recolher":** the collapse control at the sidebar foot uses text and weight it does not need.
  Proposal: an icon-only button (Lucide `panel-left-close` / `panel-left-open`) with `aria-label`, a tooltip
  and the Ctrl+B hint, aligned with the foot items; check the rail. *Done 12/11/2026:* icon-only in both forms, name and Ctrl+B in the tooltip; Pomar SidebarItem updated (version 1794504555-4efa).

- [x] **Início: "Próximas contas" and the upcoming schedules overlap:** the user sees two Início blocks that
  seem to do the same thing (upcoming bills and upcoming scheduled entries). Check what each shows and where
  each links; propose one block (or a clear split, e.g. bills to pay vs. income expected) and update the
  home layout (`home_layout`) without losing a card the user placed.
- [x] **Register "Previstos" group repeats the "Previsto" badge on every row:** the group header already says
  "Previstos (8) · Ainda não entram no saldo", so the badge on each line is the default repeated (the rule "não
  repita o padrão" of densidade.md). Review whether the rows drop it (keeping the forecast color, the dashed
  clock in the status column and the "3 de 10" installment badge). While there, check that forecast amounts in
  a card register follow the liability reading (a future installment reads "−R$ 300,00" in ink, not
  "R$ 300,00" unsigned). *Done 12/11/2026:* rows keep only a screen-reader "Previsto"; card forecasts read "−R$".

- [x] **Layout width toggle:** the content is capped at `size-content` and centered on wider windows (done
  12/11/2026); add a preference to switch between "centralizado" and "largura total" (content to the edges, to
  use a wide screen), stored per machine like the theme, in Configurações and maybe as a header button.

---

**Decided with the user (12/11/2026):**
- *Upcoming on Início:* merge into one "Próximas contas" card: overdue first ("Atrasada" badge and a count),
  then scheduled entries (known amount, "~" estimated or "valor a definir") and card statements, up to 5 rows,
  "Ver todos" to Planejar; the old M3 "próximos agendados" block goes away.
- *Sync status:* a `SyncStatus` chip at the sidebar foot, above Organizar/Configurações (icon, state word,
  and "Enviar" when there is something to send); in the rail only the icon with a dot. Leaves the spot under
  the livro button.
- *Expand charts:* an "expandir" icon button in the chart card header, next to "Ver como tabela", opens the
  chart full width in a large dialog with the table below; Esc closes. Início and Relatórios.
- *Width toggle:* "Largura do conteúdo: Centralizado · Largura total" in Configurações, stored per machine like
  the theme, plus a keyboard shortcut listed in the shortcuts dialog.
**Shipped 12/11/2026:** `mergeUpcoming` (`frontend/src/lib/homeDashboard.ts`) feeds one "Próximas contas" card
from `HomeService.Upcoming` and `ScheduleService.Due` (overdue first, a count line, up to 5 rows); the
`SyncChip` sits at the sidebar foot with "Enviar" (to the Sincronização screen, where the passphrase dialog
lives) and a dot in the rail; every `ChartCard` has "Expandir gráfico" opening a full-size `Dialog` with
chart, legend and table (the Início spending card is a `BarList` and has no expand); "Largura do conteúdo"
in Configurações (`contentWidth.svelte.ts`, `data-width` on `<html>`, per machine) with Ctrl+Shift+L.

### UX1 definition of done

The 17 findings of the 11/11/2026 review are closed or consciously dropped (each dropped one
recorded in the progress log with the reason); the sidebar has 6 destinations; the three creation
dialogs follow the pattern; the register of a card reads as spending; a tag has one color; the Pomar and the
app describe the same thing. Checked by the user in the real window with the test livros and then
with the real livro.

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

- Command palette (Ctrl+K) and a global search shortcut ("/"): described by the Pomar and the design
  brief but not built. To decide: what it searches (screens, accounts, tags, payees, entries), whether
  it also runs actions (new entry, import, go to an account), and how it ranks recent items
  (follow-up of UX1-S16).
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
