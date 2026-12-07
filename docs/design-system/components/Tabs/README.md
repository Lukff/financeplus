# Tabs

Tabs to switch view within a screen: pill tabs for different views, and filter tabs with a count for slices of the same list.

**Markup:** `div.fp-tabs[role=tablist]` with `button.fp-tab[role=tab]` and `aria-selected`; filters with `button.fp-ftab` + `.fp-ftab-n` (count), tones `--warning` and `--forecast`. Svelte: props `tabs` (`{id, label, count?, tone?}`), `value` (bind), `variant` (`pill` | `filter`).

- Pill (reports): the active one is in `ink` with `bg` text, strong on purpose, because it swaps the whole screen.
- Filter (import, review list): the active one in `accent-soft`; the count updates live and zero does not hide the tab.
- ← and → move between tabs, Home and End go to the ends. The active tab receives focus when entering the group.
- Up to six tabs. More than that becomes a Select.
- Tabs that change page ("Planejar": "Contas fixas", "Orçamento", "Sugestões"; "Organizar": "Tags", "Favorecidos", "Regras"; "Configurações": "Este perfil", "Este computador") are **navigations**: each tab is a link with `?aba=`, the active one carries `aria-current="page"` and the app's back works. It is the same pill look.
