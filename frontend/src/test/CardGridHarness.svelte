<script lang="ts">
  // Test harness: CardGrid with the three kinds of cell a dashboard has: a card as tall as `content`,
  // a chart card whose chart fills the room left, and an unpaired card with an EmptyState.
  import Inbox from "@lucide/svelte/icons/inbox";
  import ChartCard from "$lib/charts/ChartCard.svelte";
  import ChartFrame from "$lib/charts/ChartFrame.svelte";
  import CardGrid from "$lib/components/CardGrid.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";

  let { width, content }: { width: number; content: number } = $props();
</script>

<div style:width={`${width}px`} data-testid="area">
  <CardGrid>
    <section class="fp-card" data-testid="content">
      <div class="fp-card-body"><div style:height={`${content}px`} style:flex="none">Lista</div></div>
    </section>
    <ChartCard title="Gráfico" testid="chart" table={{ columns: [], rows: [] }}>
      <ChartFrame ariaLabel="Gráfico" hint="" height={100} fill><span></span></ChartFrame>
      {#snippet footer()}<a href="#ver">Ver</a>{/snippet}
    </ChartCard>
    <section class="fp-card" data-testid="last">
      <div class="fp-card-body"><EmptyState icon={Inbox} title="Vazio" /></div>
    </section>
  </CardGrid>
</div>
