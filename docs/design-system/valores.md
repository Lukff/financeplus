# Valores e números

Como mostrar dinheiro em qualquer tela. O componente Amount implementa estas regras.

## Formato

- Sempre `Intl.NumberFormat('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })`: `1.234,56`.
- "R$ " fica nos números soltos (cartões, painel, totais, diálogos). Em colunas de tabela, o cabeçalho diz que é valor e as células trazem só o número.
- Sinal de menos é `−` (U+2212). Hífen desalinha e some em algumas fontes.
- Algarismos tabulares sempre; valores alinhados à direita em qualquer coluna.

## Sinal e cor por tipo

| Tipo | Exemplo | Sinal | Cor | Pista extra |
|---|---|---|---|---|
| Despesa | `−287,43` | − | `ink` | categoria na linha |
| Receita | `+9.200,00` | + | `positive` | o sinal |
| Transferência | `−1.000,00` | conforme a conta | `ink-muted` | chip com setas "para Tesouro Selic" |
| Previsto | `−2.100,00` | conforme | `forecast` | relógio tracejado, linha com `forecast-soft` |
| Previsto estimado | `≈ −210,00` | conforme | `forecast` | prefixo ≈ |
| Previsto sem valor | `valor a definir` | — | `forecast` | texto no lugar do número |
| Ignorado ou duplicado | `−180,00` riscado | conforme | `ink-muted` 60% | selo Duplicada |

- O sinal é do ponto de vista da conta aberta: no registro do Nubank, um gasto sai (−); no registro do cartão, uma compra aumenta a fatura e também aparece com − (é dinheiro gasto); um estorno aparece com +. As contas devedoras têm regras próprias, na seção Valores em contas devedoras.
- Saldos de contas e totais de grupos não levam sinal quando positivos. Saldo negativo de conta corrente leva − e o texto "no vermelho" ao lado.
- Passivos (cartão, empréstimo) mostram o valor devido sem sinal, com a palavra que dá o sentido: "a pagar", "vence 27/10". No registro de uma conta devedora valem as regras da seção Valores em contas devedoras.

## Realizado e previsto

- Previsto nunca se mistura com realizado sem marca: fica em grupo próprio no topo do registro, com fundo `forecast-soft`, cor `forecast` e o selo ou ícone de previsto.
- Saldos futuros aparecem como "Previsto em 10/11: R$ 2.873,27", com borda tracejada em `forecast`.
- Quando um lançamento importado casa com um previsto, o selo "Casa com previsto" (tracejado) mostra o par antes de confirmar.

## Hierarquia

- Um número `text-display` por tela, no máximo.
- No painel de detalhes: `text-amount-lg`. Em tabelas: `text-amount` (13/800). Em resumos dentro de cartões: 18–20px, 800.
- Variação mostra seta, sinal e período: "+R$ 1.184,20 desde 30/09". Verde só quando a direção é boa para o usuário.

## Valores em contas devedoras

Cartão de crédito e empréstimo. Por baixo, o livro guarda a dívida como crédito; na tela, ninguém precisa ler isso. A regra vale só para a apresentação: o núcleo contábil não muda. Contas que o usuário tem (corrente, carteira, investimento, a receber) mantêm a leitura de sempre.

| Lançamento no registro da conta devedora | Sinal | Cor | Leitura |
|---|---|---|---|
| Compra ou saque | − | `ink` | dinheiro gasto, como qualquer despesa |
| Pagamento vindo de uma conta própria | + | neutro, o da transferência (`ink-muted`) | dinheiro que muda de lugar; não é receita |
| Estorno ou reembolso | + | `ink`, nunca `positive` | volta o que foi gasto; não é ganho |

- O saldo se chama **"Devo agora"** no cabeçalho da conta e **"Devo depois"** na coluna corrida do registro. Nunca "Saldo": numa dívida a palavra sugere dinheiro disponível.
- "Devo agora" é o número da tela (`text-amount-lg`).
- Faturas e o cartão "O que eu devo" do Início continuam como eram: o valor devido sem sinal, em `ink`, com a palavra que dá o sentido.

## Outras moedas

O livro tem uma moeda principal (BRL ou USD) escolhida na criação. Contas correntes, poupança, carteira, investimento, a receber e empréstimo podem usar outra moeda.

| Item | Regra |
|---|---|
| Símbolos | **`R$`** para BRL e **`$`** para USD, tanto em `pt-BR` quanto em `en` (`−$ 100,00` ou `−$ 100.00`). |
| Casas decimais | Segue o padrão ISO 4217 da moeda (0 casas para JPY, 3 para BHD, 2 para as demais). Em moedas de 0 casas, a digitação corre da direita para a esquerda sem separador decimal. |
| Conta na moeda principal | Nada extra: sem badge de moeda e sem conversão. |
| Conta em outra moeda | Mostra sempre o valor na própria moeda, com badge discreto (`USD`) quando o contexto não a identifica; o equivalente aproximado (`≈`) na moeda principal aparece só ao lado de saldos, nunca em cada linha do registro. |
