# CardGrid

The grid of summary cards (those on Home). It decides width and height: the card never brings its own.

**Markup:** `div.fp-cardgrid-area` > `div.fp-cardgrid` > one `.fp-card` per cell. Inside the card, in this order: the header, `div.fp-card-body` (the content) and, if the card leads somewhere, `div.fp-card-foot` with the link. Svelte: `CardGrid.svelte`, with the cards as children; `ChartCard` already has this structure (`footer` is the foot).

- Two columns when each has at least 320px (an area of 656px or more), otherwise one. Never three.
- A last card without a pair takes the whole line: there is never a card left next to an empty column.
- The line has the height of the tallest content, up to 420px (`--cardgrid-max-height`); what goes beyond scrolls in the body, with header and foot in place. The cards of the line match each other.
- No fixed height on card or content. A line chart uses `fill`: its height is the minimum, and it grows down to the foot.
- The foot stays at the bottom. An EmptyState in the body is centered in both directions; text, lists and tables start at the top.
