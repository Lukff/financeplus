<script lang="ts">
  // "Próximas contas" on the Home: the next 5 bills with a known amount, scheduled ones and card
  // statement due dates, soonest first.
  import CalendarClock from "@lucide/svelte/icons/calendar-clock";
  import { HomeService } from "$bindings";
  import { CardLoader } from "$lib/cardLoader.svelte";
  import { formatBRL, formatDate } from "$lib/format";
  import { upcomingKey, upcomingLink, type UpcomingRow } from "$lib/homeDashboard";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import HomeCard from "./HomeCard.svelte";

  const LIMIT = 5;
  const loader = new CardLoader<UpcomingRow[]>();

  $effect(() => {
    void quickEntry.saved;
    loader.run(async () => ((await HomeService.Upcoming(LIMIT)) ?? []) as UpcomingRow[]);
  });

  const rows = $derived(loader.data ?? []);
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
    <ul class="next">
      {#each rows as row (upcomingKey(row))}
        <li data-testid="home-upcoming-row" data-kind={row.kind}>
          <span class="fp-tnum date">{formatDate(row.date)}</span>
          <span class="what">
            <a class="link" href={`#${upcomingLink(row)}`}>{row.kind === "statement" ? m.home_dash_upcoming_statement({ name: row.description }) : row.description}</a>
            {#if row.estimated}<small class="fp-muted">{m.home_dash_upcoming_estimated()}</small>{/if}
          </span>
          <span class="fp-num fp-amount">{formatBRL(row.amount)}</span>
        </li>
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
  .next li {
    display: grid;
    grid-template-columns: 78px minmax(0, 1fr) auto;
    gap: var(--space-3);
    align-items: baseline;
    padding: 4px 0;
  }
  .what {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .link {
    color: inherit;
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  .link:hover {
    text-decoration: underline;
  }
</style>
