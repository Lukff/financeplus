# SidePanel

Painel lateral de detalhes do lançamento em foco, com os campos em linguagem simples e a camada contábil (partidas) guardada num bloco tracejado que se expande.

**Marcação:** `aside.fp-panel` (largura `size-panel`) com cabeçalho (contexto + fechar), tipo em Badge, título, `fp-amount--lg`, `.fp-flow` (Saiu de → Foi para), campos e `details.fp-advanced` > `summary` + `.fp-splits` > `.fp-split`. Svelte: props `transaction`, `selectionInfo` ("2 de 3 selecionados"), `advancedOpen` (bind, lembrado por usuário); eventos `close`, `change`.

- Abre com Enter na linha em foco ou com clique; fecha com Esc. Entra com `duration-slow`.
- De → Para usa os nomes que o usuário reconhece (Nubank → Gastos). Os nomes das contas raiz (Ativos, Despesas) aparecem só dentro do modo avançado.
- Modo avançado começa fechado. Fechado, o resumo mostra "2 partidas · equilibrado"; aberto, lista conta, tipo (Débito ou Crédito) e valor, com a tag de cada partida, e oferece "Dividir em categorias".
- Uma transação desequilibrada mostra "Faltam R$ X para fechar" em `negative` e bloqueia salvar.
- Campos editáveis direto no painel; cada mudança salva sozinha e mostra um Toast com Desfazer.
