<script lang="ts">
  import PageHead from "$lib/components/PageHead.svelte";
  import { m } from "$lib/paraglide/messages";
  import type { Route } from "$lib/routes";
  import EmptyState from "$lib/components/EmptyState.svelte";

  let { route }: { route: Route } = $props();
</script>

<section class="screen">
  <PageHead title={route.label()} />
  <div class="fp-card body">
    <EmptyState icon={route.icon} title={m.placeholder_title()} text={m.placeholder_text()} />
  </div>
</section>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
  }
  .body {
    display: flex;
    justify-content: center;
  }
</style>
