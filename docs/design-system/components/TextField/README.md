# TextField

Single-line text field with the label above, hint or error below and a `line-strong` border that turns `accent` on focus.

**Markup:** `.fp-field` > `label.fp-label` + `.fp-control` (border and focus) > `input.fp-input`, and `.fp-hint` or `.fp-hint--error`. Icons and `fp-kbd` go inside `.fp-control`. Svelte: props `label`, `value` (bind), `placeholder`, `hint`, `error`, `icon`, `shortcut`, `size` (`sm` | `md`).

- The label is always visible; the placeholder gives an example, it never replaces the label.
- Warning (`.fp-hint--warning`): a consequence the user should know before saving, in `warning` with a `triangle-alert` icon; it does not mark the field invalid.
- Error: `negative` border, a message with an icon that says what to do, `aria-invalid` and `aria-describedby`.
- Search: magnifier icon and the `/` shortcut on the right.
- Every field of a form or a filter bar has the same height (`size-control`) and the same radius, so fields side by side line up; `fp-control--sm` only inside a table cell.
- Date: always DateInput, never the browser's date field.

The `line-strong` border exists so the field is visible on `surface` and `bg` (3:1). Do not swap it for a filled-only field.
