Pomar is the visual system of FinancePlus, a personal finance desktop app (Svelte 5 + Wails) with double-entry bookkeeping underneath and an interface made for people who are not accountants. The idea that guides everything: **soft outside, dense inside**. Home, the ledger picker, dialogs and summary cards are airy and friendly; the register, import review and tag management are compact and sober. Both sides use the same palette, the same radii and the same font, so the app feels like one thing.

These documents are in English. Interface wording is quoted as the app shows it in PT-BR, and so are screen names and example labels.

## Principles

1. **Numbers are the subject.** Tabular figures, right-aligned, with an explicit sign. Each screen has one number that stands out first (net worth on Home, the balance in the register, the total in the import).
2. **Calm density.** Hierarchy through weight, size and secondary text in `ink-muted`, not through boxes and lines. Tables without zebra stripes and without a grid.
3. **Status at a glance.** Each state has a badge with icon and word (section Badges and status). Color helps, it never decides alone.
4. **Friendly, without being childish.** Round corners, soft colors, direct text. No mascot, no illustration, no emoji.
5. **The accounting exists, but one level down.** Debit, credit and the root account names appear only in advanced mode, inside the dashed block of the panel.
6. **Keyboard first.** Every frequent action has a visible shortcut in `fp-kbd`, and Ctrl+K finds the rest.

## Voice and text

- Interface text is Brazilian Portuguese, implicit second person, short sentences. "Qual perfil vamos abrir?", "Lembrar dessa escolha?".
- Action labels in the user's vocabulary: **Gastei, Recebi, Transferi, Comprei no cartão**. Accounts grouped as **O que eu tenho** and **O que eu devo**. "Saiu de" and "Foi para" instead of source and destination.
- Never in the ordinary interface: "débito", "crédito", "conta de despesa", "lançamento contábil", "ativo", "passivo".
- Buttons say what happens and to how many things ("Importar 13 lançamentos"). Error messages say what happened and what is still safe, without apologies.
- Formats: `R$ 1.234,56`; `20/10/2026`; short month `out/2026`, long `outubro de 2026`; times `08:12`. The minus sign is `−` (U+2212).
- Sentence case everywhere (titles, buttons, tabs). Tag names in lower case, as the user typed them.

## Color

- Window background `bg` (very light lilac, or purplish near-black in dark). Cards, panels and fields in `surface`; recessed areas inside them in `surface-sunken`; hover in `surface-hover`.
- Main text `ink`, secondary `ink-muted`. Both are above 5.8:1 on every background of both themes.
- **Violet accent** (`accent`, text `on-accent`): main action, selection, active item, focus. For highlighted text and icons use `accent-ink`; selection backgrounds, `accent-soft`. The accent never paints amounts or statuses.
- **Semantic colors** (each with `-soft` for backgrounds): `positive` income and reconciled; `negative` overdue, over budget, divergence and deletion; `warning` uncategorized, low confidence, near the limit, local changes; `info` neutral pending items; `forecast` everything that is expected and has not happened yet.
- An ordinary expense is not red: it stays in `ink`. Red is reserved for what asks for attention.
- **Tags**: eight slots (`tag-1` to `tag-8`) with derived chip background and text (`tag-N-bg`, `tag-N-ink`). Details in Data visualization.
- Light and dark themes carry the same weight. The app follows the operating system and sets `data-theme="light"` or `"dark"` on `<html>`; the tokens switch on their own.

## Typography

- One family: **Manrope** (OFL), variable from 200 to 800, served from the file in `fonts/` (the app runs offline; no CDN). Tabular figures come from the font itself: `.fp` turns on `tnum` and `lnum` everywhere.
- Scale: `text-display` 32 (the main number), `text-title-1` 28 (greeting), `text-title-2` 21 (work screen title), `text-title-3` 15 (card title), `text-body` 14/500, `text-body-strong` 14/700, `text-label` 13/700, `text-caption` 12/600, `text-micro` 11/700, `text-amount-lg` 30/800, `text-amount` 13/800.
- Titles and numbers in 800, labels in 700, running text in 500. Do not use 400 below 14px: Manrope gets too thin on ordinary screens.
- Monospace (`font-mono`, system fonts) only for the raw bank statement text and rules (`text-statement`).
- **Text size**: the user picks 100, 110 (default) or 120% per computer. The sizes above are those of
  100%; font sizes and line heights are written in rem so they follow it, while spacing, radii and
  control sizes stay fixed.

## Space, shape and depth

- 4px scale: `space-1` to `space-12`, plus `space-0-5` (2px) for gaps between chart marks.
- Radii: `radius-md` 10 for controls and rows, `radius-lg` 14 for list cards, popovers and the batch bar, `radius-xl` 20 for cards and panels, `radius-pill` for chips, badges and filters.
- Wide screens: margins `space-8`, cards `shadow-card` with `space-5` padding, gap `space-4`. Work screens: a table in a single card, rows of `size-row` (32px). The sidebar does not depend on the screen: it is full (`size-sidebar`) or collapsed (`size-rail`) as the user chose, with the button at the foot of the bar or with Ctrl+B.
- Shadow only to separate objects from `bg`: `shadow-card` on cards (in dark it becomes a 1px outline), `shadow-pop` on popovers and dialogs, `shadow-float` on the batch bar. Never a shadow inside a card.
- Borders: `line` for dividers; `line-strong` for control outlines (3:1). Dashed has a meaning: something not yet defined or optional (forecast, uncategorized, add, advanced mode).

## Iconography

- **Lucide** (ISC), 2px stroke, round corners, 16px in controls, 18px in navigation, 12–13px in badges. Install `lucide-svelte` or copy the SVGs; always `currentColor`.
- Reference icons: home `house`, accounts `wallet`, planning `calendar-clock`, organizing (tags, payees, rules) `tags`, import `download`, budgets `target`, reports `bar-chart-3` (`chart-column` in newer Lucide versions), settings `sliders-horizontal`, more row actions `ellipsis`, adjust opening balance `scale`, pick month or date `calendar-days`, switch ledger `chevrons-up-down` (on the open ledger button, at the top of the bar), sync `cloud-check` / `cloud-upload` / `cloud-download` / `git-branch` / `lock`, spent `minus`, received `plus`, transfer `arrow-left-right`, card `credit-card`, rule `zap`, suggestion `lightbulb`, corrected `pencil`, duplicate `copy`, forecast `clock` with a dashed stroke, reconciled `circle-check`, cleared `check`, overdue `triangle-alert`.
- An icon alone only on universal buttons (close, more, navigate) and always with `aria-label`.

## Screens

Six destinations on the bar, in this order (Ctrl+1…6): **Início**, **Contas**, **Planejar** (recurring bills, budget, suggestions) and **Relatórios**; at the foot of the bar, **Organizar** (tags, payees, rules) and **Configurações**. The tabs of Planejar, Organizar and Configurações are navigations (`?aba=`), so the back button and links work. Off the bar: **Importar extrato** (opens from Contas, from the register, from Início or by dropping a file; Contas stays marked), sync and the version choice.

Every screen sits in a centered column of up to `size-content` (1280px), with a `space-8` margin (see Page). Page notices use a strip (Strip). Creation dialogs follow Creation dialogs.

## Focus, keyboard and motion

- Visible focus on every interactive element: `outline: 2px solid var(--focus-ring)` with a 2px offset, only on `:focus-visible`. On table rows, `inset 0 0 0 2px`.
- Global shortcuts that exist in the app: **N** new entry; **G**, **R**, **T** and **C** open the new entry already on its type (Gastei, Recebi, Transferi, Comprei no cartão); **I** import a statement; **Ctrl+1…6** the six screens of the bar, in the order they appear; **Ctrl+B** collapses and expands the bar; **Ctrl+F** goes to the text filter (only on entry screens, which show the shortcut in the field; elsewhere Ctrl+F does nothing); **?** the shortcut list. The list is generated from the same registry as the bar, so the two never diverge. Every key except **?** can be changed in Configurações › Atalhos do teclado; every key hint (`fp-kbd` on buttons and fields) shows the key in force, and disappears when the shortcut has no key.
- **Ctrl+K** opens the command bar; **/** opens the same bar in search mode.
- Short, functional motion: `duration-fast` for hover, `duration-base` for popovers, `duration-slow` for panels, curve `easing-standard`. With `prefers-reduced-motion`, nothing animates.

## Brand

- Name written "FinancePlus", in Manrope 800, with "Plus" in `accent-ink`. App icon: a rounded square in `accent` with a plus sign in `on-accent` (group Brand).

## Consuming it in the app

1. Copy `fonts/manrope-latin-wght-normal.woff2` into the frontend assets and use the `tokens.css` generated by this system (variables `--<token>`, with `[data-theme="dark"]`).
2. Import `components/bundle.css` once. Each component is semantic markup with `fp-*` classes; turn it into `.svelte` with the props described in each README.
3. Put the class `fp` on the app's root element and `data-theme` on `<html>`.
4. Follow the sections Amounts and numbers, Badges and status, Tables and density, Data visualization and Creation dialogs for the content rules.
