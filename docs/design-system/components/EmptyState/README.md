# EmptyState

Estado vazio com ícone num círculo suave, um título curto, uma frase e a próxima ação; sem ilustração.

**Marcação:** `.fp-empty` > `.fp-empty-ico` (ícone Lucide 18px) + `h3` + `p` + ações. Para "nada encontrado", o círculo fica neutro (`surface-sunken` e `ink-muted`). Svelte: props `icon`, `title`, `text`, `actions` (`{label, variant, onClick, shortcut?}`), `tone` (`invite` | `neutral`).

- Título diz o que está vazio no vocabulário do usuário ("Nada em novembro ainda"), não "Sem dados".
- A frase diz o que fazer ou por que está vazio (um filtro ligado).
- Primeira vez de um livro novo: convite para criar a primeira conta, com o mesmo componente.
- No máximo duas ações; a principal é Button `primary`.
- Compacto (`fp-empty--compact`, Svelte `compact`): uma linha com o ícone pequeno à esquerda, para "nada aqui" dentro de uma seção ou de um cartão que tem mais coisas ("Nada previsto para os próximos 30 dias"). Sem ações.
