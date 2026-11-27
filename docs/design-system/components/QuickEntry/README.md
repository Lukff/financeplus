# QuickEntry

Diálogo de lançamento rápido, aberto com N (ou G, R, T, C para já escolher o tipo) de qualquer tela, no modelo De → Para e sem termos contábeis.

**Marcação:** `.fp-scrim` > `form.fp-dialog.fp-dialog--wide[role=dialog]` > título, `.fp-segment` (tipo), MoneyInput sem seletor de sentido, TextField de descrição, linha De → Para com Select e TagPicker, atalhos de data `.fp-quick` e ações. Svelte: props `open` (bind), `type` (`expense` | `income` | `transfer` | `card`), `defaults` (última conta usada, data de hoje); eventos `save`, `saveAndNew`.

- O foco abre no valor. A ordem do Tab segue a frase: quanto, o quê, de onde, para onde (ou categoria), quando.
- Gastei: Saiu de (conta) + Categoria; "Foi para" fica oculto e vale Despesas.
- Recebi: Foi para (conta) + Categoria + "Veio de" opcional (fonte de renda).
- Transferi: Saiu de e Foi para, as duas contas; sem categoria.
- Cartão: Cartão + Categoria + Parcelas (1x a 24x). Com parcelas, mostra "10x de R$ 289,90 · primeira na fatura de nov" e cria os previstos.
- Previsto (só em lançamento novo): Switch "Previsto" logo abaixo do tipo ("Ainda não aconteceu. Entra nas projeções e no Início até você confirmar."). Ligado, aparece "O valor é" (Segment `sm`: sempre o mesmo, uma estimativa, ainda não sei); "uma estimativa" troca o rótulo do valor para "Quanto (estimado)"; "ainda não sei" esconde o valor e diz que conta como zero. "Data" vira "Data prevista" com "Em 1 semana", "Em 1 mês" e o campo de data; parcelas somem; o rodapé diz "Sem divisão avançada em previstos" e o botão vira "Salvar previsto". Vale para Gastei, Recebi e Transferi.
- Favorecido é sugerido pela descrição; a categoria é sugerida pelo favorecido e mostra o selo de Sugestão.
- Enter salva e fecha; Ctrl+Enter salva e limpa para o próximo; Esc fecha (pede confirmação se algo foi digitado).
