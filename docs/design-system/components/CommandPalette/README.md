> **Planejado: ainda não existe no app.** Hoje não há Ctrl+K nem "/"; o que o app tem é a lista de atalhos (?) e Ctrl+1…6 para as telas. Esta página descreve o desenho para quando for construída; não mostre o atalho na interface antes disso.

# CommandPalette

Busca universal e lançador de comandos aberto com Ctrl+K de qualquer tela: contas, tags, lançamentos, telas e ações.

**Marcação:** `.fp-scrim` (alinhado ao topo, `z-palette`) > `.fp-palette[role=dialog]` > `.fp-palette-input` (ícone, `input[role=combobox]`, kbd Esc) + `.fp-palette-list[role=listbox]` com `.fp-listhead` por tipo, `.fp-option` e `.fp-listfoot`. Svelte: props `open` (bind), `providers` (fontes de resultado: contas, tags, lançamentos, comandos, telas), evento `run`.

- Resultados agrupados nesta ordem: Contas, Ações, Telas, Tags, Lançamentos. No máximo cinco por grupo, com "Ver todos" no fim.
- Começar com `>` mostra só comandos; com `#`, só tags; com `R$` ou um número, procura por valor.
- Ações mostram o atalho próprio à direita, para o usuário aprender a pular a paleta.
- Enter executa, Ctrl+Enter abre em segundo plano quando faz sentido, Esc fecha e devolve o foco.
- Busca local e instantânea, sem espera visível; a lista abre com os itens recentes antes de digitar.
