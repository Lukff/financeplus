# Visualização de dados

Paleta e regras dos gráficos e das cores de tags. Os valores foram verificados num validador de paleta (separação para daltonismo entre cores vizinhas e contraste) contra `surface` e `bg` dos dois temas.

## Paleta categórica das tags

| Slot | Matiz | Claro | Escuro | Exemplo |
|---|---|---|---|---|
| 1 | azul | `tag-1` #2a78d6 | #2a78d6 | moradia |
| 2 | laranja | `tag-2` #e8612c | #e8612c | alimentação |
| 3 | verde | `tag-3` #1b9a6c | #1b9a6c | transporte |
| 4 | rosa | `tag-4` #d4558c | #d4558c | casa |
| 5 | âmbar | `tag-5` #b07d00 | #b07d00 | saúde |
| 6 | verde-água | `tag-6` #0089a3 | #0089a3 | renda |
| 7 | marrom | `tag-7` #8a5a2b | #906031 | lazer |
| 8 | magenta | `tag-8` #a23c9b | #a741a0 | assinaturas |
| — | cinza | `tag-none` | | sem tag (com hachura), outras |

Cada slot tem ainda o fundo do chip (`tag-N-bg`) e o texto do chip (`tag-N-ink`), derivados da cor-base para os dois temas. Os valores exatos estão em `tokens.json`.

### Validação

Os valores saem de um script que deriva as cores escuras e as do chip a partir das cores-base claras e falha se uma regra quebrar (`frontend/scripts/tag-palette-check.mjs` no app; `--write` regrava o `tokens.json`). Regras, nos dois temas:

- **Vizinhos**: cada par de slots vizinhos (1-2, 2-3 … 7-8) passa em ΔE ≥ 19 na visão normal e em ΔE ≥ 8,4 sob simulação de protanopia, deuteranopia e tritanopia. A ordem é o mecanismo de segurança: não reordene.
- **Preenchimento** (a cor-base) a pelo menos 3:1 sobre `surface`. No escuro, o script clareia a base onde ela não chega (marrom e magenta).
- **Chip**: `tag-N-ink` sobre `tag-N-bg` e sobre `surface` a pelo menos 4,5:1.
- **Distância mínima** de ΔE 10 (CIEDE2000) entre quaisquer dois slots e entre cada slot e `negative`: nenhuma tag parece um erro.
- O vermelho e o segundo verde saíram da paleta. O violeta continua fora de propósito: é a cor do acento e se confundiria com seleção.
- Texto nunca usa a cor da marca de gráfico: rótulos e valores ficam em `ink` e `ink-muted`; nos chips, `tag-N-ink` sobre `tag-N-bg`. Todo gráfico tem rótulo em texto ou a vista em tabela.

### A cor pertence à tag

- Cada tag de nível superior recebe o próximo slot livre ao ser criada; o usuário pode trocar. Subtags herdam o slot da raiz da árvore.
- **A cor da tag é a mesma em toda parte**: chip, barra, coluna empilhada, ponto da legenda, dica do gráfico. O app resolve com `tagSlotColor(slot)`. O ranking decide a ordem das marcas, nunca a cor: uma tag não muda de cor porque subiu ou desceu na lista. Sem slot, a cor é a neutra (`tag-none`).
- Mais de oito árvores: os slots se repetem nos chips (o nome escrito identifica), e nos gráficos as tags além da oitava viram "outras" em `tag-none`.

### Tons dentro de uma árvore

- Quando um gráfico mostra **filhos de uma mesma tag** (o detalhe de um clique) ou **compara tags da mesma árvore**, as marcas usam tons do slot da árvore, para continuarem lendo como "da mesma família". O app resolve com `tagToneColor(slot, índice, total)`.
- Os tons são passos de `color-mix(in oklab, var(--tag-N) X%, white|black)`, nesta ordem: o próprio slot, 45% de branco, 40% de preto e 72% de branco. Como usam o token, acompanham o tema sozinhos, sem JavaScript.
- O primeiro item (ou um item sozinho) é sempre a cor do slot. Passando do quarto tom, os tons se repetem: por isso o **rótulo escrito fica em toda série**, e a cor nunca é a única pista.
- "Direto em X" (o que foi lançado na própria tag, sem subtag) entra como o próximo tom.

## Sequencial e divergente

- **Sequencial** (`seq-1` a `seq-7`, violeta): magnitude contínua, como mapa de calor de gastos por dia. Para marcas ordinais no claro, comece em `seq-3`.
- **Divergente** (`div-neg-3` … `div-mid` … `div-pos-3`): azul para entrada ou acima da meta, laranja para saída ou abaixo, cinza no zero. Azul e laranja no lugar de verde e vermelho por segurança para daltonismo; o sinal + ou − acompanha sempre.
- **Uso de orçamento** não é escala: o limite é uma propriedade da linha de gasto (abaixo).

## Linha de gasto (gasto e limite juntos)

A pergunta "quanto gastei em X?" e "estou dentro do que planejei para X?" têm uma só resposta visual: o componente **SpendRow**, igual em Início, Relatórios › Gastos e onde mais aparecer gasto por tag.

| Estado | Quando | Barra | Nota à direita |
|---|---|---|---|
| Sem limite | a tag não tem limite no mês | cor da tag, proporcional ao maior valor da lista, sem trilho | vazia ("+ Definir limite" no hover e foco) |
| Dentro | abaixo de 80% do limite | `positive` sobre trilho `surface-sunken` | "de R$ Y" em `ink-muted` |
| Perto | de 80% a 100% (limiar do núcleo) | `warning` | "restam R$ Z" em `warning`, 700 |
| Acima | passou do limite | cheia, `negative` | "R$ X acima" em `negative`, 700 |

- A cor nunca é a única pista: a nota diz o estado e o rótulo acessível diz tudo.
- Ordem: acima, perto, dentro; um divisor; depois as tags sem limite por valor. Um resumo em texto vem antes ("1 limite estourado · 1 perto").
- Subtags com limite próprio mostram o limite dentro da linha da mãe.
- Limites nas linhas só quando o período é **um mês**. O limite ao longo do tempo fica no "Mês a mês": linha tracejada em degraus com o limite em vigor em cada mês (mudanças e exceções de um mês), sem linha nos meses sem limite, meses acima marcados também em texto, e coluna "Limite" na vista em tabela.
- Planejar › Orçamento é só configuração (limites, "Neste mês", "+ Novo limite"); não mostra progresso.

## Formas por pergunta

| Pergunta | Forma |
|---|---|
| Para onde foi o dinheiro no mês? | CategoryBars (composição + barras ordenadas), clique abre subcategorias |
| Quanto por tag de um grupo livre? | barras horizontais; avisar que tags livres podem se sobrepor |
| Orçamento × realizado | SpendRow por tag no mês; histórico no "Mês a mês" com o limite tracejado em degraus |
| Patrimônio ao longo do tempo | linha de 2px em `accent`, área suave opcional, ponto final destacado |
| Fluxo de caixa projetado | linha do saldo: realizado sólido, futuro tracejado em `forecast`, faixa do dia de hoje |
| Um único número | MetricCard, sem gráfico |

## Marcas e eixos

- Linhas de 2px; barras de 14px com ponta de 4px presa à base; 2px de vão (`space-0-5`) entre segmentos e barras vizinhas.
- Grade em `viz-grid`, base e eixos em `viz-axis`, rótulos de eixo 12/600 em `ink-muted`. Uma escala por gráfico, nunca dois eixos verticais.
- Rótulos diretos seletivos (máximo, último ponto, item em foco), nunca um número em cada marca.
- Toda marca tem dica no hover com valor, porcentagem e comparação; foco por teclado percorre as marcas.
- Legenda sempre que houver duas séries ou mais. "Ver como tabela" em todo gráfico.
- Hachura em 45° (`tag-none` com traço em `ink-muted`) marca Sem categoria e serve de reforço em impressão e alto contraste.
