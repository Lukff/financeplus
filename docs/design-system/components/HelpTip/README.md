# HelpTip

Help icon next to the title of a screen or tab; opens the explanation in a popover. Replaces the introduction paragraph.

**Markup:** `details` > `summary.fp-iconbtn.fp-iconbtn--sm` with `circle-help` and `aria-label` "Sobre {título}" + `.fp-popover[role=note]` (320px) with the text. Svelte: `HelpTip.svelte` with props `title` and `text`.

- A sentence or two: what the screen is and where to find what is not on it ("O acompanhamento fica em Relatórios › Gastos").
- Closes with Esc or a click outside; hides nothing the user needs in order to act.
