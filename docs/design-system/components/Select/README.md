# Select

Seletor de uma opção, fechado como botão e aberto como combobox com busca; é o campo de conta (Saiu de, Foi para) e de qualquer lista com mais de cinco itens.

**Marcação:** fechado, `button.fp-control` com `aria-haspopup="listbox"`; aberto, `.fp-control` com `input[role=combobox]` e `.fp-popover[role=listbox]` com `.fp-listhead`, `.fp-option[role=option]`, `.fp-option-end` e `.fp-listfoot`. Svelte: props `label`, `options` (`{value, label, group?, icon?, end?}`), `value` (bind), `searchable` (padrão: mais de 5 opções), `placeholder`.

- Contas aparecem agrupadas em linguagem simples: "O que eu tenho", "O que eu devo". Nunca Ativos e Passivos na interface comum.
- O saldo vai em `.fp-option-end` com algarismos tabulares.
- O trecho digitado fica em `mark` (texto `accent-ink`, peso 800).
- Digitar já abre a lista; ↑↓ navegam, Enter confirma, Esc fecha e devolve o foco.
- Até cinco opções fixas: prefira `.fp-segment` (veja QuickEntry).
- No seletor nativo, um nome escolhido maior que o campo termina em reticências.
