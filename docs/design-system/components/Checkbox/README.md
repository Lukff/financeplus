# Checkbox

Caixa de seleção nativa tingida com `accent`, para seleção de linhas e opções independentes.

**Marcação:** `<label class="fp-check"><input type="checkbox">Texto</label>`; nas tabelas, o `input` vai direto na célula com `aria-label` ("Selecionar Compra do mês"). Svelte: props `checked` (bind), `indeterminate`, `label`, `disabled`.

- Usamos o controle nativo com `accent-color`: mantém foco, teclado e leitores de tela sem trabalho extra.
- Cabeçalho de tabela: estado misto (`indeterminate`) quando parte das linhas está marcada.
- Espaço marca a linha em foco; Shift+clique seleciona um intervalo; Ctrl+A seleciona tudo que está filtrado.
- Para ligar e desligar uma configuração que vale na hora, use Toggle.
