# Select

Single-option selector, closed as a button and open as a combobox with search; it is the account field ("Saiu de", "Foi para") and that of any list with more than five items.

**Markup:** closed, `button.fp-control` with `aria-haspopup="listbox"`; open, `.fp-control` with `input[role=combobox]` and `.fp-popover[role=listbox]` with `.fp-listhead`, `.fp-option[role=option]`, `.fp-option-end` and `.fp-listfoot`. Svelte: props `label`, `options` (`{value, label, group?, icon?, end?}`), `value` (bind), `searchable` (default: more than 5 options), `placeholder`.

- Accounts appear grouped in plain language: "O que eu tenho", "O que eu devo". Never "Ativos" and "Passivos" in the ordinary interface.
- The balance goes in `.fp-option-end` with tabular figures.
- The typed part is in `mark` (text `accent-ink`, weight 800).
- Typing already opens the list; ↑↓ navigate, Enter confirms, Esc closes and returns focus.
- Up to five fixed options: prefer `.fp-segment` (see QuickEntry).
- **Native form (what the app builds today):** `.fp-control` > `select.fp-input` + a `chevron-down` icon. The closed field takes the app's look on every system, never the system's own; the open list is still the system's. A chosen name longer than the field ends in an ellipsis. Svelte `Select`: `size="sm"` and `hideLabel` for a selector inside a sentence or a row. A panel of checkboxes that reads as a selector is a Popover whose trigger is `.fp-control.fp-control--trigger`.
