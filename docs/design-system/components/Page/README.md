# Page

A coluna de conteúdo de toda tela: o título e o conteúdo começam no mesmo lugar em qualquer tela, e passar de uma para outra não faz a página pular.

**Marcação:** `div.fp-page` dentro da área principal (`main`), que dá a margem de `space-8` em volta (uma só, igual em todas as telas e larguras). Cabeçalho: `div.fp-page-head` com o título `h1.fp-page-title` (`text-title-2`) e as ações à direita. Svelte: o `App` envolve cada tela em `.fp-page` com `data-layout="wide"` (cartões) ou `"work"` (tabelas).

- Largura máxima `size-content` (1280px), **centralizada** na área principal (a barra lateral não faz parte dela). Em janela mais estreita, usa a largura toda com a margem `space-8`.
- As duas densidades (ampla e de trabalho) compartilham a origem e a largura; só mudam altura de linha e tamanho de texto.
- O título fica sempre à esquerda; numa tela interna, o link de voltar fica logo acima dele. `fp-page-title` tem a altura de um controle (`size-control`), para um título ao lado de um botão e um título sozinho alinharem.
- Voltar é um link pequeno acima do título, em `ink-muted`, que diz para onde volta ("← Contas"); o nome acessível é "Voltar para Contas".
- Ações à direita do título: as secundárias e por último a primária. Ações raras (ajustar saldo inicial, conciliar) ficam num menu "⋯" depois da primária, para a linha caber em 960px. Se ainda não couberem, quebram para a linha de baixo, alinhadas à direita; o título trunca em uma linha com "…".
- Explicação da tela: um ícone de ajuda (HelpTip, `circle-help`) ao lado do título abre o texto num popover; nenhum parágrafo de introdução na página. Numa tela com abas, cada aba tem a sua.
- Tela vazia: a ação principal sai do cabeçalho e fica só no EmptyState; com dados, volta ao cabeçalho.
- Opções de exibição (mostrar ocultas, modo avançado) ficam num botão "Exibir" no cabeçalho, com Toggles num popover, não numa fileira de caixas.
- Uma segunda linha sob o título é para um número só (o saldo do extrato).
- Uma coluna da tabela sem nada para mostrar não é desenhada.
