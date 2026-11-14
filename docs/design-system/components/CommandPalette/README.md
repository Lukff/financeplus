# CommandPalette

Uma barra só para comandos e pesquisa, aberta de qualquer tela: Ctrl+K abre no modo comandos (o padrão, campo vazio), "/" abre no modo pesquisa (com `/` no campo). Digitar ou apagar a `/` troca de modo sem fechar.

**Marcação:** `.fp-scrim` (alinhado ao topo, `z-palette`) > `.fp-palette[role=dialog]` > `.fp-palette-input` (ícone, `input[role=combobox]`, kbd Esc) + `.fp-palette-list[role=listbox]` com `.fp-listhead` por grupo, `.fp-option` e `.fp-listfoot`. O campo não desenha anel de foco: a barra inteira é o controle. Svelte: props `open` e `value` (bind), `sections` (grupos com itens `{id, label, shortcut?, end?}`), `term` (o que destacar), `placeholder`, `empty`, callback `onpick`.

- **Modo comandos:** grupos Ações, Telas, Configurações. Toda tecla de atalho é também um comando, com o atalho à direita para o usuário aprender a pular a barra. Configuração liga/desliga mostra "Ligado"/"Desligado" e alterna na hora; uma escolha entre poucos valores (tema) marca a atual com "Atual".
- **Modo pesquisa:** grupos Contas (com o saldo à direita), Tags (pelo caminho, "Casa > Mercado"), Favorecidos e Lançamentos (data e valor à direita), no máximo cinco por grupo, com "Ver todos (n)" no fim. Um texto que se lê como valor ("45,90", "R$ 45") também acha o lançamento desse valor. Lançamentos e "Ver todos" não entram nos recentes.
- Antes de digitar, cada modo lista os itens escolhidos por último nele (ou sugestões, sem histórico).
- Cada palavra digitada precisa começar uma palavra do rótulo, sem diferenciar maiúsculas nem acentos; o trecho achado fica em `mark`.
- ↑↓ navega, Enter executa, Esc fecha e devolve o foco. Ctrl+K não abre por cima de outro diálogo.
- Busca local e instantânea, sem espera visível.
