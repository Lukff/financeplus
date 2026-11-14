# Dialog

Janela modal para decisões que interrompem: confirmar algo irreversível, resolver divergência de sincronização, criar um livro.

**Marcação:** `.fp-scrim` (véu, `z-dialog`) > `.fp-dialog[role=dialog][aria-modal=true]` com `aria-labelledby` e `aria-describedby` > ícone opcional, `h2.fp-dialog-title`, `p.fp-dialog-body`, conteúdo e `.fp-dialog-actions`. `--wide` para 560px. Svelte: props `open` (bind), `title`, `tone` (`default` | `danger`), `confirmLabel`, `cancelLabel`; eventos `confirm`, `cancel`.

- O título é a pergunta, com o nome do objeto ("Excluir o livro “Testes de importação”?").
- O texto diz a consequência e a saída ("Uma cópia fica em Backups por 30 dias").
- Botões à direita: Cancelar (`quiet`) e a ação com o verbo e o objeto. Em exclusões, `danger`; o foco inicial vai para Cancelar.
- Esc e clique no véu cancelam, exceto na divergência, que exige escolha.
- Foco preso dentro do diálogo e devolvido ao elemento que o abriu.

Diálogos que **criam** algo (lançamento, agendamento, conta, limite) seguem também o padrão de Diálogos de criação: poucos controles ao abrir, "Mais opções", valor principal em `lg`, um anel de foco. O rodapé aceita uma nota ("Falta: nome e valor").
