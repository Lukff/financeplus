# DateInput

Date field in dd/mm/aaaa format, typeable from the keyboard, with the "Hoje", "Ontem" and "Anteontem" shortcuts and an optional calendar.

**Markup:** `.fp-field` > `.fp-control` with `input.fp-input.fp-tnum` and a calendar IconButton; shortcuts in `.fp-quick` with `aria-pressed`; calendar in `.fp-popover` > `.fp-cal` (today: `.is-today`, chosen: `aria-pressed="true"`, other months: `.is-out`). Svelte: props `value` (ISO `2026-10-19`, bind), `label`, `quick` (bool), `min`, `max`.

- Accepts short entries: "19" uses the current month and year; "19/10" uses the current year.
- ↑ and ↓ add or take one day; PgUp and PgDn, one month; H goes back to today.
- The calendar opens with Alt+↓ or the button, starts on Sunday and closes with Esc.
- Months appear as "out/2026" in filters and headers, "outubro de 2026" in the calendar.
- Time is optional and separate (it only orders entries of the same day).
