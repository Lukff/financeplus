# UX3: Spending and budgets together

> Track archived from [`backlog.md`](../backlog.md). Stories UX3-S1 to UX3-S5 are done; the user checked the three screens in the real window (definition of done met, 13/11/2026). Story IDs (for example `UX3-S1`) stay valid.


Today the same two questions ("how much did I spend on X?" and "am I within what I planned for X?") are
answered in four places with four looks: the Início cards "Orçamento" and "Gastos do mês", Planejar ›
Orçamento and Relatórios › Gastos. UX3 makes the limit a property of the spending row: one row per tag
everywhere (name, amount, bar), and when the tag has a limit the bar runs up to the limit and the text says
"de R$ Y". Tracking lives in Relatórios › Gastos and on Início; Planejar › Orçamento keeps only the
configuration. Agreed with the user on 12/11/2026; the approved mockup is the canvas "Gastos e orçamento —
proposta" (https://claude.ai/artifact/2SQXbZ4ZWTPNgWxbbX7sRu).

### UX3-S1: One spending row, with or without a limit

**As a** user, **I want** a tag's spending to look the same everywhere **so that** I read it at a glance.

**Acceptance criteria:**
- [x] `SpendRow` component (UX2 style, in `lib/components`): tag dot, name, `Amount`, optional "de R$ Y",
  and a bar. Without a limit the bar is proportional to the largest amount in the list; with a limit it is
  progress to the limit. Tone only changes near the limit (warning, from the existing budget threshold) or
  over it (negative, with "R$ X acima"); never color alone (text says it).
- [x] Pure status logic (within / near / over, remaining, overshoot) in a tested TS module, reusing the
  budget rules already in the core.
- [x] Shown in `DevComponents`; browser test for the three states if it needs layout.

### UX3-S2: Relatórios › Gastos shows the limits

- [x] "Para onde foi o dinheiro" uses `SpendRow`; tags with a limit show it, subtags with their own
  limit show it inside the parent.
- [x] A "Mostrar limites" switch (on by default), kept with the report filters.
- [x] Limits show on the rows only when the period is one month (decided with the user on 12/11/2026). For
  a longer period the rows show plain spending and the switch reads "Limites só em um mês"; the limit over
  time is what "Mês a mês" shows (UX3-S3).
- [x] On a tag without a limit, hover and focus show "+ Definir limite", which opens the same limit dialog
  as Planejar › Orçamento.

### UX3-S3: Mês a mês draws the limit

- [x] When one tag is chosen in "Mês a mês", each month shows the limit that was in force **in that month**
  (decided with the user on 12/11/2026): a dashed step line that follows changes of the limit and one-month
  exceptions, with no line in months without a limit. A sentence sums it up ("Passou do limite em 2 de 6
  meses: ago e nov"); months over their limit are marked without color alone. The chart table view gets a
  "Limite" column with the month's value (empty where there was none).

### UX3-S4: Início has one "Gastos do mês" card

- [x] One card replaces "Orçamento" and "Gastos do mês": the month total, a summary ("1 limite estourado ·
  1 perto"), tags with a limit first (over, near, within), then a divider and the largest tags without a
  limit, and "Ver gastos" to Relatórios › Gastos.
- [x] Saved Início layouts that had either old card get the new one in the first of their places
  (`HomeLayout` migration), and Personalizar lists only the new card.

### UX3-S5: Planejar › Orçamento is configuration only

- [x] The tab lists the monthly limits (tags and subtags), their total, a "Neste mês" column for one-month
  exceptions ("R$ 500 só em dez"), "+ Novo limite" and the row menu (edit, change only this month, remove).
- [x] The tracking parts (progress, status chips) leave this tab; its intro points to Relatórios › Gastos
  and Início.
- [x] Pomar updated: the spending row and its states in the Data visualization section (SpendRow card,
  "Linha de gasto" in Dados; ProgressBar marked as replaced, 13/11/2026).

### UX3 definition of done

The five stories are done; Início, Relatórios › Gastos and Planejar › Orçamento read the same row; the
user checks the three screens in the real window. **Done:** checked by the user in the real window on
13/11/2026.
