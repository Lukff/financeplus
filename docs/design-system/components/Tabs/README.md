# Tabs

Abas para trocar de vista dentro de uma tela: em pílula para vistas diferentes, e abas de filtro com contagem para recortes de uma mesma lista.

**Marcação:** `div.fp-tabs[role=tablist]` com `button.fp-tab[role=tab]` e `aria-selected`; filtros com `button.fp-ftab` + `.fp-ftab-n` (contagem), tons `--warning` e `--forecast`. Svelte: props `tabs` (`{id, label, count?, tone?}`), `value` (bind), `variant` (`pill` | `filter`).

- Pílula (Relatórios): a ativa fica em `ink` com texto `bg`, forte de propósito, porque troca a tela inteira.
- Filtro (Importação, Para revisar): a ativa em `accent-soft`; a contagem atualiza ao vivo e zero não esconde a aba.
- ← e → movem entre abas, Home e End vão às pontas. A aba ativa recebe o foco ao entrar no grupo.
- Até seis abas. Mais que isso vira Select.
- Abas que trocam de página (Planejar: Contas fixas, Orçamento, Sugestões; Organizar: Tags, Favorecidos, Regras) são **navegações**: cada aba é um link com `?aba=`, a ativa leva `aria-current="page"` e o voltar do app funciona. É o mesmo visual de pílula.
