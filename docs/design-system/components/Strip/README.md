# Strip

Page notice strip: a single place for what applies to the whole screen (projection, review queue, divergence), a badge with icon and word followed by a sentence.

**Markup:** `div.fp-strip` with a variant: `--info` (`info-soft`), `--warning` (`warning-soft`), `--negative` (`negative-soft`) or `--forecast` (`forecast-soft`). Inside, a `fp-badge` (icon and word: "Projeção") and a sentence in `ink`, 12.5px/600. Svelte: props `tone` and the content; optional action as a `quiet` button at the end.

- **One strip per subject, one sentence.** Do not add up badge, sentence and pill saying the same thing (one control per decision).
- The tone follows the status: `forecast` for what has not happened yet (cash flow: "Projeção: não é o saldo real…"), `warning` for a queue that asks for action, `negative` only for what asks for action now, `info` for the neutral.
- It sits at the top of the screen, right below the title and filters, and disappears when there is nothing to say. Do not stack two.
- Radius `radius-lg`, no shadow and no border.
