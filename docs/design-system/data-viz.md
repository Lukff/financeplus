# Data visualization

Palette and rules for charts and tag colors. The values were checked in a palette validator (color-blindness separation between neighboring colors, and contrast) against `surface` and `bg` of both themes.

## Categorical tag palette

| Slot | Hue | Light | Dark | Example |
|---|---|---|---|---|
| 1 | blue | `tag-1` #2a78d6 | #2a78d6 | moradia |
| 2 | orange | `tag-2` #e8612c | #e8612c | alimentação |
| 3 | green | `tag-3` #1b9a6c | #1b9a6c | transporte |
| 4 | pink | `tag-4` #d4558c | #d4558c | casa |
| 5 | amber | `tag-5` #b07d00 | #b07d00 | saúde |
| 6 | teal | `tag-6` #0089a3 | #0089a3 | renda |
| 7 | brown | `tag-7` #8a5a2b | #906031 | lazer |
| 8 | magenta | `tag-8` #a23c9b | #a741a0 | assinaturas |
| — | gray | `tag-none` | | no tag (with hatching), others |

Each slot also has the chip background (`tag-N-bg`) and the chip text (`tag-N-ink`), derived from the base color for both themes. The exact values are in `tokens.json`.

### Validation

The values come out of a script that derives the dark and chip colors from the light base colors and fails if a rule breaks (`frontend/scripts/tag-palette-check.mjs` in the app; `--write` rewrites `tokens.json`). Rules, in both themes:

- **Neighbors**: each pair of neighboring slots (1-2, 2-3 … 7-8) passes at ΔE ≥ 19 in normal vision and at ΔE ≥ 8.4 under simulated protanopia, deuteranopia and tritanopia. The order is the safety mechanism: do not reorder.
- **Fill** (the base color) at least 3:1 on `surface`. In dark, the script lightens the base where it does not reach that (brown and magenta).
- **Chip**: `tag-N-ink` on `tag-N-bg` and on `surface` at least 4.5:1.
- **Minimum distance** of ΔE 10 (CIEDE2000) between any two slots and between each slot and `negative`: no tag looks like an error.
- Red and the second green left the palette. Violet stays out on purpose: it is the accent color and would be confused with selection.
- Text never uses the chart mark color: labels and amounts stay in `ink` and `ink-muted`; in chips, `tag-N-ink` on `tag-N-bg`. Every chart has a text label or the table view.

### The color belongs to the tag

- Each top-level tag gets the next free slot when created; the user can change it. Subtags inherit the slot of the tree's root.
- **The tag color is the same everywhere**: chip, bar, stacked column, legend dot, chart tooltip. The app resolves it with `tagSlotColor(slot)`. The ranking decides the order of the marks, never the color: a tag does not change color because it moved up or down the list. Without a slot, the color is the neutral one (`tag-none`).
- More than eight trees: the slots repeat in the chips (the written name identifies), and in charts the tags beyond the eighth become "outras" in `tag-none`.

### Shades within a tree

- When a chart shows **children of the same tag** (the detail of a click) or **compares tags of the same tree**, the marks use shades of the tree's slot, so they keep reading as "of the same family". The app resolves it with `tagToneColor(slot, index, total)`.
- The shades are steps of `color-mix(in oklab, var(--tag-N) X%, white|black)`, in this order: the slot itself, 45% white, 40% black and 72% white. Since they use the token, they follow the theme on their own, without JavaScript.
- The first item (or a lone item) is always the slot color. Past the fourth shade, the shades repeat: that is why the **written label stays on every series**, and color is never the only clue.
- "Direto em X" (what was entered on the tag itself, without a subtag) comes in as the next shade.

## Sequential and diverging

- **Sequential** (`seq-1` to `seq-7`, violet): continuous magnitude, such as a heat map of spending per day. For ordinal marks in light, start at `seq-3`.
- **Diverging** (`div-neg-3` … `div-mid` … `div-pos-3`): blue for inflow or above target, orange for outflow or below, gray at zero. Blue and orange instead of green and red for color-blindness safety; the + or − sign always goes with them.
- **Budget usage** is not a scale: the limit is a property of the spending row (below).

## Spending row (spend and limit together)

The questions "how much did I spend on X?" and "am I within what I planned for X?" have a single visual answer: the **SpendRow** component, the same on Home, "Relatórios › Gastos" and wherever else spending by tag appears.

| State | When | Bar | Note on the right |
|---|---|---|---|
| No limit | the tag has no limit in the month | tag color, proportional to the largest value in the list, no track | empty ("+ Definir limite" on hover and focus) |
| Within | below 80% of the limit | `positive` on a `surface-sunken` track | "de R$ Y" in `ink-muted` |
| Near | from 80% to 100% (the core's threshold) | `warning` | "restam R$ Z" in `warning`, 700 |
| Over | passed the limit | full, `negative` | "R$ X acima" in `negative`, 700 |

- Color is never the only clue: the note says the state and the accessible label says everything.
- Order: over, near, within; a divider; then the tags without a limit by amount. A text summary comes first ("1 limite estourado · 1 perto").
- Subtags with their own limit show the limit inside the parent's row.
- Limits on rows only when the period is **one month**. The limit over time lives in "Mês a mês": a dashed stepped line with the limit in force in each month (changes and one-month exceptions), no line in months without a limit, months over it also marked in text, and a "Limite" column in the table view.
- "Planejar › Orçamento" is configuration only (limits, "Neste mês", "+ Novo limite"); it does not show progress.

## Shapes by question

| Question | Shape |
|---|---|
| Where did the money go this month? | CategoryBars (composition + sorted bars), a click opens subcategories |
| How much per tag of a free group? | horizontal bars; warn that free tags can overlap |
| Budget × actual | SpendRow per tag in the month; history in "Mês a mês" with the dashed stepped limit |
| Net worth over time | 2px line in `accent`, optional soft area, last point highlighted |
| Projected cash flow | balance line: actual solid, future dashed in `forecast`, today's marker band |
| A single number | MetricCard, no chart |

## Marks and axes

- 2px lines; 14px bars with a 4px end, anchored to the baseline; 2px gap (`space-0-5`) between segments and neighboring bars.
- Grid in `viz-grid`, baseline and axes in `viz-axis`, axis labels 12/600 in `ink-muted`. One scale per chart, never two vertical axes.
- Selective direct labels (maximum, last point, focused item), never a number on every mark.
- Every mark has a hover tooltip with amount, percentage and comparison; keyboard focus walks the marks.
- A legend whenever there are two series or more. "Ver como tabela" on every chart.
- 45° hatching (`tag-none` with a stroke in `ink-muted`) marks uncategorized and serves as reinforcement in print and high contrast.
