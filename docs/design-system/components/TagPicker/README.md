# TagPicker

Campo de tags com busca na árvore, resultados agrupados por grupo de tags e criação na hora; respeita grupos exclusivos como Categoria.

**Marcação:** `.fp-control` multilinha com TagChips removíveis e um `input[role=combobox]`; `.fp-popover[role=listbox]` com um `.fp-listhead` por grupo, `.fp-option` com o chip dentro e `.fp-option--create` no fim. Svelte: props `value` (lista de ids, bind), `groups` (`{id, name, exclusive}`), `tags` (árvore `{id, name, parentId, groupId, slot}`), `allowCreate` (padrão `true`), `autofocus`.

- Busca casa qualquer nível: "merc" acha `alimentação › mercado`. O trecho casado fica em `mark`.
- Grupo exclusivo (Categoria): o título diz "uma por lançamento"; escolher outra troca a anterior.
- Tags de grupos livres (Projeto, Pessoa) aparecem como chip vazado (`fp-chip--free`); a Categoria é o chip preenchido.
- Criar: Ctrl+Enter cria a tag com o texto digitado no grupo do resultado em foco; para subtag, digite `pai › filha` ou `pai/filha`.
- → entra nas subtags, ← volta; Backspace com o campo vazio remove o último chip.
- Uma tag nova recebe o próximo slot de cor livre (veja Visualização de dados).
