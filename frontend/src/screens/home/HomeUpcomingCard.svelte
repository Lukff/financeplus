<script lang="ts">
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import CalendarClock from "@lucide/svelte/icons/calendar-clock";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { HomeService, ScheduleService } from "$bindings";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { addDays } from "$lib/cards";
  import { formatBRL } from "$lib/format";
  import { todayISO } from "$lib/opening";
  import {
    ONE_OFFS_PATH,
    mergeUpcoming,
    type DueRow,
    type UpcomingBill,
    type UpcomingMerge,
    type UpcomingRow,
  } from "$lib/homeDashboard";
  import { m } from "$lib/paraglide/messages";
  import Amount from "$lib/components/Amount.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import HomeCard from "./HomeCard.svelte";

  const LIMIT = 5;
  const MAX_ROWS = 20; // bills asked for before the merge picks the first 5
  const DUE_DAYS = 30;
  const loader = new CardLoader<UpcomingMerge>();
  const today = todayISO();

  $effect(() => {
    void ledgerActivity.changes;
    loader.run(async () => {
      // The bills (statements, known amounts, 90 days) and what is scheduled or overdue (30 days)
      // are two lists; the second failing only leaves its entries out.
      // One-off forecasts join them the same way (overdue and amount unknown included).
      const [upcoming, due, oneOffs] = await Promise.all([
        HomeService.Upcoming(MAX_ROWS),
        ScheduleService.Due(DUE_DAYS).catch(() => []),
        ScheduleService.OneOffs(0).catch(() => null),
      ]);
      const until = addDays(today, DUE_DAYS);
      const planned: DueRow[] = (oneOffs?.items ?? [])
        .filter((o) => o.date <= until)
        .map((o) => ({ ...o, link: ONE_OFFS_PATH }));
      return mergeUpcoming([...((due ?? []) as DueRow[]), ...planned], (upcoming ?? []) as UpcomingRow[], LIMIT);
    });
  });

  const rows = $derived(loader.data?.rows ?? []);
  const overdueCount = $derived(loader.data?.overdueCount ?? 0);
  const overdueRows = $derived(rows.filter((r) => r.overdue));
  const nextRows = $derived(rows.filter((r) => !r.overdue));

  /** "2026-11-20" -> "20/11" (the card never needs the year). */
  const shortDate = (iso: string) => `${iso.slice(8, 10)}/${iso.slice(5, 7)}`;

  /** Pomar reading: income "+R$" green, expense "−R$" in ink, transfer neutral and unsigned; an estimate gets "~" and the forecast color. */
  function amountOf(row: UpcomingBill): { text: string; tone?: "income" | "transfer" | "forecast" } {
    const body = formatBRL(row.flow === "expense" ? -row.amount : row.amount, { sign: row.flow === "income" });
    if (row.estimated) return { text: `~${body}`, tone: "forecast" };
    return { text: body, tone: row.flow === "income" ? "income" : row.flow === "transfer" ? "transfer" : undefined };
  }
</script>

{#snippet billRow(row: UpcomingBill)}
  {@const amount = amountOf(row)}
  <div
    class="fp-tr fp-tr--body"
    role="row"
    data-testid="home-upcoming-row"
    data-kind={row.kind}
    data-overdue={row.overdue}
  >
    <span role="cell" class={["fp-tnum", row.overdue && "late", row.date === today && "today"]}>
      {row.date === today ? m.home_dash_upcoming_today() : shortDate(row.date)}
    </span>
    <span role="cell">
      <TextLink tone="name" truncate href={`#${row.link}`}
        >{row.kind === "statement"
          ? m.home_dash_upcoming_statement({ name: row.description })
          : row.description}</TextLink
      >
      {#if row.overdue}<span class="fp-sr" data-testid="home-overdue-badge">{m.home_dash_upcoming_overdue_badge()}</span
        >{/if}
    </span>
    <span role="cell" class="fp-num">
      {#if row.unknown}
        <span class="fp-muted">{m.sched_amount_unknown()}</span>
      {:else}
        <Amount text={amount.text} tone={amount.tone} />
      {/if}
    </span>
  </div>
{/snippet}

<HomeCard
  title={m.home_dash_card_upcoming()}
  testid="home-card-upcoming"
  loading={loader.loading}
  error={loader.error}
  linkHref="/agendados"
  linkLabel={m.sched_home_all()}
>
  {#if rows.length === 0}
    <EmptyState
      icon={CalendarClock}
      tone="neutral"
      title={m.home_dash_upcoming_empty_title()}
      text={m.home_dash_upcoming_empty_text()}
    />
  {:else}
    <div class="fp-table upcoming" role="table" aria-label={m.home_dash_card_upcoming()}>
      {#if overdueRows.length > 0}
        <div role="rowgroup" data-testid="home-overdue-block">
          <div class="fp-group late" role="row">
            <span role="cell" data-testid="home-overdue"
              ><TriangleAlert size={14} aria-hidden="true" />
              {overdueCount === 1
                ? m.home_dash_upcoming_overdue_one()
                : m.home_dash_upcoming_overdue_many({ count: String(overdueCount) })}</span
            >
            <span role="cell"
              ><TextLink href={loader.data?.overdueLink === ONE_OFFS_PATH ? `#${ONE_OFFS_PATH}` : "#/agendados"}
                >{m.home_dash_upcoming_resolve()}</TextLink
              ></span
            >
          </div>
          {#each overdueRows as row (row.key)}{@render billRow(row)}{/each}
        </div>
      {/if}
      {#if nextRows.length > 0}
        <div role="rowgroup">
          {#if overdueRows.length > 0}<div class="fp-group" role="row">
              <span role="cell">{m.home_dash_upcoming_next()}</span>
            </div>{/if}
          {#each nextRows as row (row.key)}{@render billRow(row)}{/each}
        </div>
      {/if}
    </div>
  {/if}
</HomeCard>

<style>
  .upcoming {
    --cols: 52px minmax(0, 1fr) auto;
  }
  .late {
    color: var(--negative);
  }
  .today {
    font-weight: 700;
    color: var(--accent-ink);
  }
</style>
