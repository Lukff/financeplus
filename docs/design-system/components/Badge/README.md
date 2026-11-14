# Badge

Selo pequeno de status, sempre com ícone e palavra; a lista de status e quando usar cada um está na seção Selos e status.

**Marcação:** `<span class="fp-badge fp-badge--warning">` + ícone Lucide de 12px + texto curto; destaque numérico em `strong`. Tons: neutro (padrão), `--positive`, `--negative`, `--warning`, `--info`, `--accent`, `--forecast`; contorno tracejado com `--dashed`; sem fundo com `--plain`. Contador numérico separado: `.fp-count`. Svelte: props `status` (um dos status do produto, que já define tom, ícone e texto), ou `tone` + `icon` + slot para casos novos.

- Um ou dois termos, nunca frase. "Sugestão 92%", "3/10 parcela", "Atrasada".
- Tracejado significa "algo ainda não definido": Sem categoria, Previsto, Casa com previsto.
- Vermelho (`negative`) só para o que pede ação agora: Atrasada, Acima do orçamento, Divergência.
- Em linhas de tabela, no máximo um selo por célula; o resto vai para o painel.
