# OptionGrid

Escolha de uma entre muitas opções que precisam de uma palavra cada (o tipo de uma conta nova): uma grade de botões com borda, o escolhido em `accent-soft`.

**Marcação:** `.fp-field` > `.fp-label` + grade (`repeat(n, 1fr)`, gap `space-2`) de `button[aria-pressed]` com a altura de um controle e `radius-md`. Svelte: `OptionGrid.svelte` com props `label`, `options` (`{value, label, short?}`), `value` (bind), `columns`.

- Até cinco opções curtas: use Segment (`fp-segment`). Lista longa ou que cresce: Select.
- Texto curto no botão e o nome inteiro no `title` e no nome acessível quando o nome não cabe.
