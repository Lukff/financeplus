# Badge

Small status badge, always with icon and word; the list of statuses and when to use each is in the section Badges and status.

**Markup:** `<span class="fp-badge fp-badge--warning">` + 12px Lucide icon + short text; numeric emphasis in `strong`. Tones: neutral (default), `--positive`, `--negative`, `--warning`, `--info`, `--accent`, `--forecast`; dashed outline with `--dashed`; no background with `--plain`. Separate numeric counter: `.fp-count`. Svelte: props `status` (one of the product statuses, which already sets tone, icon and text), or `tone` + `icon` + slot for new cases.

- One or two terms, never a sentence. "Sugestão 92%", "3/10 parcela", "Atrasada".
- Dashed means "something not yet defined": "Sem categoria", "Previsto", "Casa com previsto".
- Red (`negative`) only for what asks for action now: "Atrasada", "Acima do orçamento", "Divergência".
- In table rows, at most one badge per cell; the rest goes to the panel.
