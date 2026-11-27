# Dialog

Janela modal para decisões que interrompem: confirmar algo irreversível, resolver divergência de sincronização, criar um livro.

**Marcação:** `.fp-scrim` (véu, `z-dialog`) > `.fp-dialog[role=dialog][aria-modal=true]` com `aria-labelledby` e `aria-describedby` > cabeçalho com `h2.fp-dialog-title` e botão `×` (`IconButton` `sm`, `Esc`) quando dispensável, `p.fp-dialog-body`, conteúdo e `.fp-dialog-actions`. `--wide` para 560px. Svelte: props `open` (bind), `title`, `tone` (`default` | `danger`), `confirmLabel`, `cancelLabel`; eventos `confirm`, `cancel`.

- O título é a pergunta, com o nome do objeto ("Excluir o livro “Testes de importação”?").
- O texto diz a consequência e a saída ("Uma cópia fica em Backups por 30 dias").
- Cabeçalho e rodapé: todo diálogo dispensável traz `×` no topo à direita. Com uma ação pendente, o rodapé tem `Cancelar` (`quiet`) à esquerda da ação, que vai à direita com verbo e objeto; em exclusões usa `danger`, e o foco inicial vai para `Cancelar`.
- Diálogo que só mostra algo (atalhos, formatos, detalhes de uma compra, um aviso de que não dá para excluir) não tem rodapé: `×` e Esc fecham. Se ele oferece outras ações (Editar partes, Alterar senha), o botão de sair delas é `Fechar` (`quiet`), nunca `Cancelar`: não há nada a cancelar.
- Esc, clique no véu e `×` percorrem o mesmo caminho de cancelamento (`beforeCancel` e fechar), exceto na divergência, que exige escolha (`dismissible={false}` esconde `×` e `Cancelar`).
- Quando o conteúdo não cabe, só o corpo rola (`.fp-dialog-scroll`, entre o cabeçalho e os botões): o título e o rodapé ficam no lugar, a barra de rolagem nunca passa pelo cabeçalho nem pelos cantos arredondados, e botões que o próprio conteúdo desenha (`.fp-dialog-actions` dentro do corpo) ficam colados ao pé.
- Foco preso dentro do diálogo e devolvido ao elemento que o abriu.
- O véu é renderizado no fim do `<body>`, com a classe base `fp`, mesmo quando o diálogo é declarado dentro de uma linha de tabela ou de um menu: nada da linha (texto sem quebra, cor de previsto, opacidade) chega ao diálogo. O `.fp-dialog` define a própria cor, o alinhamento e a quebra de texto; títulos longos quebram em linhas, nunca rolam para o lado.

Diálogos que **criam** algo (lançamento, agendamento, conta, limite) seguem também o padrão de Diálogos de criação: poucos controles ao abrir, "Mais opções", valor principal em `lg`, um anel de foco. O rodapé aceita uma nota ("Falta: nome e valor").
