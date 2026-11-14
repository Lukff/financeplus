# BatchBar

Barra flutuante que aparece com duas ou mais linhas selecionadas, mostra a contagem e o total da seleção e oferece a edição em lote.

**Marcação:** `<div role="toolbar" aria-label="Edição em lote" class="fp-batchbar">`, centralizada na base do cartão da tabela (`position: absolute; bottom: 16px`, `z-batchbar`). Svelte: props `count`, `total` (número; formatado como valor com sinal), `actions` (lista de `{label, shortcut?, onClick}`) e evento `clear`.

- No registro: Categoria, Tags, Data, Favorecido, Conta.
- Na importação: Definir categoria, Adicionar tag, Favorecido, Não importar.
- O total segue as regras de valores (sinal e algarismos tabulares) e atualiza a cada seleção.
- Esc limpa a seleção; a barra some com `duration-base`.

Não esconda ações destrutivas aqui sem confirmação. Com uma linha selecionada, mostre o painel de detalhes no lugar da barra.
