# Selos e status

Cada status do produto tem um selo fixo: tom, ícone e palavra. Use o Badge com o status pronto; não invente variações por tela.

| Status | Tom | Ícone (Lucide) | Texto | Onde aparece |
|---|---|---|---|---|
| Sem categoria | warning, tracejado | `tag` | Sem categoria | registro, importação, lista Para revisar |
| Previsto | forecast, contorno | `clock` tracejado | Previsto | registro, próximos vencimentos, fluxo de caixa |
| Conciliado | positive | `circle-check` | Conciliado | coluna de situação, painel |
| Compensado | neutro | `check` | Compensado | coluna de situação, painel |
| Não conciliado | — | nenhum | (célula vazia) | coluna de situação |
| Duplicada | neutro, linha esmaecida | `copy` | Duplicada · fica de fora | importação |
| Sugestão | neutro; warning abaixo de 80% | `lightbulb` | Sugestão 92% | importação, lançamento rápido |
| Regra | neutro | `zap` | Regra | importação |
| Corrigida | accent | `pencil` | Você corrigiu | importação (dispara o prompt de regra) |
| Casa com previsto | forecast, tracejado | `link` | Parcela prevista da geladeira | importação |
| Parcela | neutro | nenhum | **3/10** parcela | registro, faturas, importação |
| Atrasada | negative | `triangle-alert` | Atrasada | próximos vencimentos, Início |
| Acima do orçamento | negative | `arrow-up-right` | Acima do orçamento | orçamentos, Início |
| Fatura fechada / aberta | neutro | nenhum | Fatura fechada | contas, próximos vencimentos |

## Regras

- Ícone e palavra sempre juntos. Na coluna de situação da tabela (18px), o ícone fica sozinho, mas com `aria-label` e `title`.
- Tracejado quer dizer "ainda não definido": falta categoria, ainda não aconteceu, ainda vai casar.
- Vermelho (`negative`) só para o que pede ação agora. Se nada precisa ser feito, não é vermelho.
- Um selo por célula em tabelas; os demais vão para o painel de detalhes.
- Confiança da sugestão: 80% ou mais em tom neutro; abaixo de 80% em `warning` e entra no filtro "Baixa confiança".
- Contadores (`fp-count`, abas de filtro) herdam o tom do status que contam: Sem categoria em `warning`, Previstas em `forecast`.
