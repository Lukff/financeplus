# TagChip

Pílula que mostra uma tag com a cor do seu slot; preenchida para a Categoria, vazada para tags de grupos livres.

**Marcação:** `<span class="fp-chip fp-chip--t2"><span>alimentação › mercado</span></span>`; o ponto de cor é desenhado pelo próprio chip. Variantes: `--t1` a `--t8` (slot), `--free` (Projeto, Pessoa e outros grupos não exclusivos), `--transfer`, `--empty` (Sem categoria), `--add`, `--more` (+N), `--lg` (formulários, com `.fp-chip-x` para remover). Svelte: props `tag` (`{name, path, slot, exclusive}`), `size`, `removable`, evento `remove`.

- A cor vem do slot da tag de nível superior; subtags herdam (`alimentação › mercado` usa o slot de alimentação).
- Mostre o caminho completo onde houver espaço; o pai fica em `.fp-chip-parent` (mais leve). Em colunas estreitas, só o último nível e o caminho no `title`.
- Em tabelas, mostre a primeira tag e, se houver outras, um chip `+N` (`--more`) com os caminhos das demais separados por vírgula no `title` e no `aria-label`. Só aparece quando há outras; não mostre "+0".
- Sem categoria é um aviso: tracejado `warning`, sempre clicável para escolher.
- O texto do chip usa `tag-N-ink` sobre `tag-N-bg` (6:1 ou mais nos dois temas); a cor nunca é a única pista, o nome está sempre escrito.
