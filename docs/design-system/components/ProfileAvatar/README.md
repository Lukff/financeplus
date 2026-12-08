# ProfileAvatar

Tells one profile from another: a round avatar with the profile's icon on its color, on the start screen cards and on the profile button at the top of the sidebar. The color goes nowhere else (menu, buttons and amounts keep their own).

**Markup:** `span.fp-avatar.fp-avatar--{color}` > Lucide icon. Svelte: `ProfileAvatar.svelte` (`color`, `icon`; empty means the default).

- Colors: violet (default, `accent-soft`), blue, green, orange, pink, cyan (the `tag-n-bg` / `tag-n-ink` pairs).
- Icons: user (default), users, house, briefcase, wallet, piggy-bank, graduation-cap, heart, baby, plane, store, flask-conical.
- Decorative: the profile name is always the accessible name.

## Choosing

`ProfileLookPicker.svelte`: two `.fp-field`s ("Cor", "Ícone"), each a `.fp-swatches` group of `button.fp-swatch[aria-pressed]` with the name in `title` and `aria-label`. Used when creating a profile and in Configurações, "Este perfil".
