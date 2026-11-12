<script lang="ts">
  // "Próximas contas" on the Home: overdue entries first ("Atrasada", with a count), then scheduled
  // entries (known, estimated or still to be defined) and card statement due dates, up to 5 rows.
  import CalendarClock from "@lucide/svelte/icons/calendar-clock";
  import { HomeService, ScheduleService } from "$bindings";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { formatBRL, formatDate } from "$lib/format";
  import { mergeUpcoming, type DueRow, type UpcomingMerge, type UpcomingRow } from "$lib/homeDashboard";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import Badge from "$lib/components/Badge.svelte";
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

  const rows = $derived(loader.data?.rows ?? []);
  const overdueCount = $derived(loader.data?.overdueCount ?? 0);
</script>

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
    {#if overdueCount > 0}
      <p class="count" data-testid="home-overdue">
        {overdueCount === 1 ? m.home_dash_upcoming_overdue_one() : m.home_dash_upcoming_overdue_many({ count: String(overdueCount) })}
      </p>
    {/if}
    <ul class="next">
      {#each rows as row (row.key)}
        <ListRow data-testid="home-upcoming-row" data-kind={row.kind} data-overdue={row.overdue}>
          {#snippet start()}
            <span class="fp-tnum date">{formatDate(row.date)}</span>
            <span class="what">
              <a class="link" href={`#${row.link}`}>{row.kind === "statement" ? m.home_dash_upcoming_statement({ name: row.description }) : row.description}</a>
              <!-- The second line is always the row's state: overdue, or an estimated amount. -->
              {#if row.overdue || (row.estimated && !row.unknown)}
                <span class="meta">
                  {#if row.overdue}<Badge tone="negative" data-testid="home-overdue-badge">{m.home_dash_upcoming_overdue_badge()}</Badge>{/if}
                  {#if row.estimated && !row.unknown}<small class="fp-muted">{m.home_dash_upcoming_estimated()}</small>{/if}
                </span>
              {/if}
            </span>
          {/snippet}
          {#snippet end()}
            {#if row.unknown}
              <span class="fp-muted unknown">{m.sched_amount_unknown()}</span>
            {:else}
              <Amount class="fp-num" text={`${row.estimated ? "~ " : ""}${formatBRL(row.amount)}`} />
            {/if}
          {/snippet}
        </ListRow>
      {/each}
    </ul>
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
  .date {
    flex: 0 0 auto;
    align-self: flex-start;
  }
  .meta {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin-top: 2px;
  }
  .count {
    margin: 0;
    font-weight: 700;
  }
  .unknown {
    font-size: 13px;
    text-align: right;
  }
  .what {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .link {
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
