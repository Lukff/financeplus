# FinancePlus: Design Brief

> Brief for the design exploration session (Claude Design). Paste it as the first message, or
> attach this file together with `project.md`.
> Last updated: 20/10/2026
>
> **Result (21/10/2026):** design system "FinancePlus Pomar" (https://claude.ai/artifact/VXSBayBiSHiHnGgRX6gCfJ). This brief is kept
> as history; the design system is now the source of truth.

## What we are designing

A visual direction and then a **design system** for **FinancePlus**, a personal finance
**desktop app** (Windows, Linux, macOS). It uses double-entry bookkeeping underneath, like
GnuCash, but the interface has to feel simple and friendly to someone who knows nothing about
accounting.

Process I want to follow:
1. **Explore 2 or 3 visual directions** applied to the three key screens below (Design canvas).
2. I choose one (or a mix).
3. **Formalize the chosen direction as a Design System**: tokens + core components +
   guidelines.

## Product context

- Single developer, personal use. One or more people, each with their own **ledgers**
  (independent books), e.g. mine and a family member's. One ledger open at a time; the open
  ledger's name is always visible.
- **Accounts** are real things: bank accounts, credit cards, wallets, investments, loans.
- **Tags** do the categorization. They form a tree (`food > groceries`) and belong to groups
  (*Category* is exclusive, one per entry; others like *Project* or *Person* are free).
  Tags are a central, highly visible element: they need colors/icons and must read well in
  dense tables and in charts.
- Main input is **importing bank and card statements**, then reviewing and correcting
  categories. Manual entry uses simple "from → to" forms (Expense, Income, Transfer, Card
  purchase with installments).
- Planning: monthly **budgets** per tag, **recurring** transactions, **credit card statements**
  and installments, **projected cash flow**.
- Charts and dashboards: spending by category (tag tree drill-down), by tag, budget vs. actual,
  net worth over time, projected cash flow.
- Manual **sync** between machines through a cloud folder, with explicit states (synced, local
  changes, newer version available, divergence, locked by another machine).

## Platform and technical constraints

- Frontend is **Svelte 5 + TypeScript** inside a **Wails v3** webview. The design system must
  translate to **CSS custom properties** (tokens) and plain Svelte components. No dependency on
  a specific component framework.
- **Desktop first**: large windows (1280px and up as the main target, usable down to ~1024px).
  No mobile layouts needed.
- **Offline**: fonts must be self-hostable (no runtime CDN). Open-license fonts only.
- **Light and dark themes** from the start, both first-class.
- UI language is **PT-BR** (all copy in mockups in Portuguese). Formatting: `R$ 1.234,56`,
  dates `20/10/2026`, months "out/2026".
- Accessibility: WCAG AA contrast for text, full keyboard navigation (this is a heavy
  keyboard-entry app), visible focus, never color alone to convey meaning (positive/negative
  amounts also differ by sign or icon).

## Design priorities

1. **Data density with calm.** Registers and import review show hundreds of rows. Compact rows,
   strong alignment, quiet chrome, so the numbers stand out.
2. **Numbers are the hero.** Tabular (monospaced digits) figures for amounts, right-aligned,
   consistent treatment for income vs. expense vs. transfer, and for **forecast** (not yet
   real) vs. **posted** values.
3. **Status at a glance.** Small, consistent badges/indicators for: Uncategorized, Forecast,
   Reconciled / Cleared, Duplicate (import), Suggested category (with confidence), Installment
   `3/10`, Overdue, Over budget.
4. **Friendly, not childish.** Approachable for a non-accountant, but serious enough for money.
5. **Accounting is hidden but reachable.** A transaction details panel reveals the splits
   (debit/credit) in an "advanced" section; the visual language should make that feel like an
   optional deeper layer.

## Key screens for the exploration

1. **Home**: ledger name, balances per account (grouped Assets / Liabilities), net worth,
   month-to-date income and spending, budget status by category, upcoming bills and card
   statements, count of uncategorized entries, quick entry buttons, sync status.
2. **Account register**: list of transactions of one account (date, description, payee,
   category tag + other tags, amount, running balance), filters (date, text, tag, amount),
   multi-selection with **selection total** and a **batch edit** bar, a side **details panel**
   for the selected transaction (with the advanced splits section).
3. **Import review** (the densest screen): lines from a statement file with proposed payee,
   category tag (and whether it came from a rule or a suggestion), duplicate status, matches
   with forecast entries; bulk actions; "create a rule from this correction" prompt; confirm
   import.

Also show, at least roughly, in the chosen direction: the **ledger picker** (startup screen),
the **sidebar navigation** (Home, Accounts, Tags, Import, Budgets, Reports, Settings + switch
ledger), and one **chart** (spending by category for a month).

## Design system deliverables (step 3)

- **Tokens**: color (neutrals, brand/accent, semantic: positive, negative, warning, info,
  forecast), light and dark values; type scale with a UI font and a tabular figures setting
  (or a mono for numbers); spacing scale; radius; elevation/shadows; borders; focus ring;
  motion durations.
- **Data visualization palette**: categorical colors for tags (about 10 to 12, distinguishable
  in both themes), sequential and diverging scales (budget usage, positive/negative), chart
  axis/grid styles.
- **Components**: buttons (primary, secondary, ghost, danger), icon buttons; text input,
  **money input** (BRL, sign handling), date input, select/combobox, **tag picker** (tree +
  search + create-on-the-fly, chips with tag color); checkbox, toggle; table/row patterns
  (compact, selected, hover, group header, totals row); badges/status pills; tag chips; cards
  (summary metric, account balance); side panel; modal/dialog; toast/notification; tabs;
  sidebar nav item; empty states; progress bar for budgets; sync status indicator;
  **command palette** and **quick entry** dialog (keyboard first).
- **Guidelines**: how amounts are shown (sign, color, forecast styling), density rules for
  tables, when to use each badge, iconography (open-source icon set, e.g. Lucide or Tabler).

## Aesthetic direction and references

- **Overall feel: friendly and soft.** Rounded corners, gentle colors, approachable tone. It
  should feel personal and welcoming, never like a bank or accounting software.
- **"Soft outside, dense inside."** Home, ledger picker, onboarding, summary cards and
  dialogs are airy and friendly. Work surfaces (registers, import review, tag management) are
  compact and sober, but use the **same palette, radius and type**, so the app feels like one
  thing. Calm density: hierarchy through weight, size and muted secondary text, not through
  boxes and lines everywhere.
- **Themes:** follow the OS setting; light and dark carry **equal weight** (neither is a
  derived afterthought).
- **Accent color:** open. Each explored direction should propose its own accent; keep
  semantic colors (positive/negative/warning) distinct from the accent.
- **No illustrations, mascots or decorative graphics.** Empty states and onboarding use icons,
  typography and short copy only.
- **Apps whose look I like** (none of them are finance apps):
  - **Notion**: neutral, typographic, content first, quiet chrome.
  - **Todoist / TickTick**: light, color used in moderation (project/label colors similar to
    our tags), very fast entry.
  - **ClickUp**: color-coded statuses and tags, list/table views with good scanning.
  - **Obsidian / VS Code**: work-tool density, excellent dark theme, keyboard first (command
    palette).
- **Dislikes** (GnuCash and similar software):
  - accounting jargon on the surface (debit/credit, expense accounts);
  - density without hierarchy (everything with the same visual weight);
  - dated look;
  - too many clicks to enter a transaction, few keyboard shortcuts.
- Implications to reflect in the designs: a **quick entry** reachable from anywhere with the
  keyboard (and a command palette), plain-language labels ("Gastei", "Recebi", "Transferi"),
  and hierarchy that makes the important number on each screen obvious.

## Out of scope for the design

Mobile, marketing site, logo/branding beyond an app name wordmark and a simple icon idea.
