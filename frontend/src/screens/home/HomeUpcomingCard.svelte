<script lang="ts">
  // "Próximas contas" on the Home: overdue entries first (a red block with a count and "Resolver"), then "A seguir", then scheduled
  // entries (known, estimated or still to be defined) and card statement due dates, up to 5 rows.
  import CalendarClock from "@lucide/svelte/icons/calendar-clock";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import { HomeService, ScheduleService } from "$bindings";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { formatBRL } from "$lib/format";
  import { todayISO } from "$lib/opening";
  import { mergeUpcoming, type DueRow, type UpcomingBill, type UpcomingMerge, type UpcomingRow } from "$lib/homeDashboard";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import ListRow from "$lib/components/ListRow.svelte";
  import HomeCard from "./HomeCard.svelte";

  const LIMIT = 5;
  const MAX_ROWS = 20; // bills asked for before the merge picks the first 5
  const DUE_DAYS = 30;
  const loader = new CardLoader<UpcomingMerge>();

  $effect(() => {
    void quickEntry.saved;
    loader.run(async () => {
      // The bills (statements, known amounts, 90 days) and what is scheduled or overdue (30 days)
      // are two lists; the second failing only leaves its entries out.
      const [upcoming, due] = await Promise.all([HomeService.Upcoming(MAX_ROWS), ScheduleService.Due(DUE_DAYS).catch(() => [])]);
      return mergeUpcoming((due ?? []) as DueRow[], (upcoming ?? []) as UpcomingRow[], LIMIT);
    });
  });

  const today = todayISO();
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
  <ListRow data-testid="home-upcoming-row" data-kind={row.kind} data-overdue={row.overdue}>
    {#snippet start()}
      {#if row.date === today}
        <span class="date today">{m.home_dash_upcoming_today()}</span>
      {:else}
        <span class="fp-tnum date">{shortDate(row.date)}</span>
      {/if}
      <a class="link" href={`#${row.link}`}>{row.kind === "statement" ? m.home_dash_upcoming_statement({ name: row.description }) : row.description}</a>
      {#if row.overdue}<span class="fp-sr" data-testid="home-overdue-badge">{m.home_dash_upcoming_overdue_badge()}</span>{/if}
    {/snippet}
    {#snippet end()}
      {#if row.unknown}
        <span class="fp-muted unknown">{m.sched_amount_unknown()}</span>
      {:else}
        <Amount class="fp-num" text={amount.text} tone={amount.tone} />
      {/if}
    {/snippet}
  </ListRow>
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
    <EmptyState icon={CalendarClock} tone="neutral" title={m.home_dash_upcoming_empty_title()} text={m.home_dash_upcoming_empty_text()} />
  {:else}
    {#if overdueRows.length > 0}
      <div class="overdue" data-testid="home-overdue-block">
        <div class="overdue-head">
          <TriangleAlert size={14} aria-hidden="true" />
          <span class="count" data-testid="home-overdue">
            {overdueCount === 1 ? m.home_dash_upcoming_overdue_one() : m.home_dash_upcoming_overdue_many({ count: String(overdueCount) })}
          </span>
          <a class="resolve" href="#/agendados">{m.home_dash_upcoming_resolve()}</a>
        </div>
        <ul class="next">
          {#each overdueRows as row (row.key)}{@render billRow(row)}{/each}
        </ul>
      </div>
    {/if}
    {#if nextRows.length > 0}
      {#if overdueRows.length > 0}<p class="section-label">{m.home_dash_upcoming_next()}</p>{/if}
      <ul class="next">
        {#each nextRows as row (row.key)}{@render billRow(row)}{/each}
      </ul>
    {/if}
  {/if}
</HomeCard>

<style>
  .next {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .overdue {
    background: var(--negative-soft);
    border-radius: var(--radius-lg);
    padding: 12px 12px 6px;
  }
  .overdue-head {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-bottom: 6px;
    color: var(--negative);
  }
  .count {
    font-size: 13px;
    font-weight: 700;
    color: var(--negative);
  }
  .resolve {
    margin-left: auto;
    font-size: 12px;
    font-weight: 700;
    color: var(--accent-ink);
    text-decoration: none;
  }
  .resolve:hover {
    text-decoration: underline;
  }
  .section-label {
    margin: 0;
    font-size: 12px;
    font-weight: 700;
    color: var(--ink-muted);
  }
  .date {
    flex: 0 0 44px;
    font-size: 12px;
    font-weight: 600;
    color: var(--ink-muted);
  }
  .date.today {
    font-weight: 700;
    color: var(--accent-ink);
  }
  .unknown {
    font-size: 13px;
    text-align: right;
  }
  .link {
    min-width: 0;
    font-size: 14px;
    font-weight: 700;
    color: inherit;
    text-decoration: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .link:hover {
    text-decoration: underline;
  }
</style>
