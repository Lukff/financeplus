# IconButton

Botão só com ícone para ações repetidas e óbvias (fechar, mais opções, navegar mês); sempre com `aria-label` e `title`.

**Marcação:** `<button class="fp-iconbtn" aria-label="Fechar painel" title="Fechar painel · Esc">` com um ícone Lucide de 16px. Svelte: props `icon`, `label` (obrigatória: vira `aria-label` e `title`, com o atalho no fim), `variant` (`default` | `filled` | `soft` | `accent`), `size` (`sm` | `md`).

- `default`: fechar, voltar, paginação, ações de linha.
- `filled`: menu de três pontos e ações sobre `surface` que precisam de alvo visível.
- `soft`: a ação principal na barra lateral recolhida (Novo lançamento).
- `accent`: o avatar do livro aberto na barra recolhida.

Alvo mínimo de 30px (`size-control-sm`). Se a ação não é universal, use Button com texto.
