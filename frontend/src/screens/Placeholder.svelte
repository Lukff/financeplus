<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import type { Route } from "$lib/routes";
  import EmptyState from "$lib/components/EmptyState.svelte";

  let { route }: { route: Route } = $props();
</script>

<section class="screen">
  <h1 class={route.layout === "wide" ? "text-title-1" : "text-title-2"}>{route.label()}</h1>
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
  h1 {
    margin: 0;
  }
  .body {
    display: flex;
    justify-content: center;
  }
</style>
