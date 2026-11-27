# M7: One-off forecasts

> Milestone archived from [`backlog.md`](../backlog.md). Stories S1 to S5 were built and approved by the user on 27/11/2026 and checked in the real Windows window the same day, with the user following (one-off forecasts created, listed, filtered, confirmed, edited and discarded; Home, the register and archived tags). The dialog overflow found in that check was fixed in the same session.
> Story IDs (for example `M7-S1`) stay valid.

**Goal:** plan an expense, income or transfer that happens once (an event, a trip, a yearly tax)
as a forecast entry of its own, seen in every forward-looking view and kept apart from recurring
bills.

**Status:** detailed 27/11/2026 with the user; UI study approved the same day. S1 to S5 done 27/11/2026.

**Decided with the user (27/11/2026):**
- A one-off forecast is a transaction with `status = 'forecast'`, no `schedule_id` and no
  installment plan. No migration; no hidden one-occurrence schedule.
- Created from `Novo lançamento` ("Previsto") and from a new Planejar tab ("Avulsos"); Gastei,
  Recebi and Transferi can all be forecast.
- Amount: fixed; estimated (the typed approximate amount, counted in projections, flagged as
  "may change"); unknown (no amount, zero in projections, "Definir valor").
- Two splits only: with "Previsto" on, the advanced splits section is hidden. An event is several
  loose forecasts sharing a tag, never one forecast split in parts, and there is no group concept.
- Overdue: stays visible as "Atrasado" with confirm, adjust amount and discard; never removed on
  its own.

**Approved UI study:**
- `Novo lançamento`: under the type segment, a "Previsto" switch row ("Ainda não aconteceu. Entra
  nas projeções e no Início até você confirmar."). On: an "O valor é" small segment (`sempre o
  mesmo`, `uma estimativa`, `ainda não sei`, the schedule dialog's texts); "ainda não sei" hides the
  amount and says it counts as zero; the date row becomes "Data prevista" with "Em 1 semana",
  "Em 1 mês" and a date field; the save button reads "Salvar previsto"; a footer hint says forecasts
  have no advanced splits.
- Planejar › Avulsos (between Contas fixas and Orçamento): tag filter and "Novo previsto" on top;
  a card with "Total previsto" (count, and how many still have no amount) and "Já confirmado com a
  tag" (posted entries with the filtered tag); a table like the Contas fixas upcoming list (Data,
  Descrição, Tags, Conta, Valor, confirm, menu) with the red "Atrasado" group first and "Próximos"
  below; estimated rows show the "estimado" badge and "≈"; unknown ones show "Definir valor".
  Empty state: "Nenhum previsto avulso", suggesting a tag to group an event's costs.
- Transfers take no tags, so a forecast transfer never enters a tag filter or its total.

**Builds on:** forecast transactions and the NULL "unknown" amount (M4), `ForecastActions` and the
Contas fixas upcoming list, `QuickEntryDialog`, cash flow (`db.ListForecastSplits`), statement
previews, import promotion (`import_promotions`, two splits), Home upcoming
(`db.ListScheduleForecasts`).

**Dependency order:** S1 → S2 → S3 → S4; S5 after the rest. Pomar changes go in the story that
builds the screen; the published Pomar view is updated once, after the user approves them.

### M7-S1: One-off forecasts in the core

**As a** user, **I want** a forecast that is not tied to a rule to behave like any other forecast.

- [x] Create, edit, confirm (date defaults to the forecast date, editable; amount required when
  estimated or unknown), adjust amount and discard (a plain delete after confirmation, no undo) for
  forecasts without `schedule_id`; today `scheduleForecast()` refuses them. Two splits only.
- [x] Home upcoming includes one-off forecasts; the Contas fixas due list (`DueForecasts`) does
  not.
- [x] Cash flow, statement previews, the register's "Previstos" and import matching (same day
  window and tolerance) count them; import promotion and its undo restore a one-off as it was.
- [x] Never counted in balances or realized figures; Go table tests for each path and the ledger
  invariants.

### M7-S2: "Previsto" in Novo lançamento

**As a** user, **I want** to mark a new entry as planned **so that** I record it where I already
record everything.

- [x] The switch, "O valor é", "Data prevista" and "Salvar previsto" as in the approved study, for
  Gastei, Recebi and Transferi (new entries only; installments are hidden while it is on, and the
  quick entry has no advanced splits section to hide).
- [x] Pomar: the `QuickEntry` README shows the forecast state (the dialog is a screen, not a
  `DevComponents` entry; it reuses `Switch` and `Segment`, already in the catalog).
- [x] Texts through Paraglide; E2E on the mock build for the three amount kinds and a transfer
  (`e2e/entry-forecast.spec.ts`).

### M7-S3: Planejar › Avulsos

**As a** user, **I want** one place to review my one-off forecasts **so that** I see an event's
costs and what is still open.

- [x] The tab, list, overdue group, row actions (shared with Contas fixas: `ForecastActions` with
  `oneOff`, which offers "Descartar" and no "Pular esta") and empty state as in the approved study;
  "Novo previsto" opens `Novo lançamento` with "Previsto" on.
- [x] Tag filter (the tag and its descendants) with "Total previsto" and "Já confirmado com a tag",
  shown only while a tag is picked; unknown amounts count as zero and are counted apart.
- [x] Never lists schedule or installment forecasts (Go test); E2E for the filter, totals, confirm
  and discard (`e2e/oneoffs.spec.ts`).

### M7-S4: Overdue one-offs in Home and the register

**As a** user, **I want** a one-off forecast whose date passed to keep asking for my attention.

- [x] Home upcoming and the register show overdue one-offs as "Atrasado" with the same actions as
  schedule forecasts; nothing removes them on its own. Home has no row actions: its "Resolver" leads
  to Avulsos when the oldest overdue entry is a one-off. The register's "Atrasado" badge marks any
  overdue forecast of the account.
- [x] Editing a one-off keeps it a forecast (date, amount kind, payee, tags, account): "Editar
  previsto" (the row's pencil in the register and Avulsos, and the transaction details) opens
  `Novo lançamento` on it with "Previsto" on; turning it off posts it.
- [x] E2E for confirm and discard from the register, Home's overdue block and its "Resolver" link,
  and the edit (`e2e/oneoffs-overdue.spec.ts`; confirm and discard from Avulsos in
  `e2e/oneoffs.spec.ts`).

### M7-S5: Archive tags *(after the rest of the milestone)*

**As a** user, **I want** to archive an event's tag once it is over **so that** it stops being
suggested without losing its history.

- [x] "Ocultar nas listas de escolha" (`tags.hidden`) becomes "Arquivar" (the dialog checkbox and a
  row action "Arquivar" / "Desarquivar"); archived tags stay on their splits and in reports, as
  hidden ones did.
- [x] The Tags screen gathers archived tags in a collapsed "Arquivadas" group at the end of the
  tree (an archived tag with a live subtag stays in the tree, marked); unarchiving puts the tag back
  where it was.
- [x] Texts, `docs/decisions/tags-categorization.md` and E2E (`e2e/tags-archive.spec.ts`) updated.

**Definition of done:** a user plans an event's costs as one-off forecasts with a tag, sees them
in Planejar, Home, cash flow and statement previews, confirms or imports them as they happen, and
archives the tag afterwards.
