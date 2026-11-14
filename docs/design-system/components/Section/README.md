# Section

Um bloco com título dentro da página: o título em `text-title-3` e, à direita, no máximo uma ação ou uma nota curta.

**Marcação:** `section.fp-section` (coluna com gap `space-3`) > `div.fp-section-head` (título e ação, altura de um controle) + conteúdo. Svelte: `Section.svelte` com `title`, `level` (2 | 3) e o snippet `aside`.

- `h2` logo abaixo do título da página; `h3` dentro de um cartão ou de um diálogo. O nível segue a ordem dos títulos, nunca o tamanho.
- "Nada aqui" dentro de uma seção é o EmptyState compacto, numa linha, não um texto solto.

## Layout da tela

- `fp-screen`: a tela é uma coluna de blocos com um só gap, `space-4`.
- `fp-stack`: pilha de `space-3` (formulários, blocos de um cartão).
- `fp-actions`: fileira de botões alinhada à direita, gap `space-2` (rodapé e barra de ações). Num cartão que explica uma ação, o botão fica à esquerda, sob o texto (`fp-row`).
- `fp-plain`: lista sem marcadores nem recuo.

Uma tela não declara esses nomes de novo no próprio CSS; usa as classes.
