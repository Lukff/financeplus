<script lang="ts">
  import PageHead from "$lib/components/PageHead.svelte";
  import { m } from "$lib/paraglide/messages";
  import type { Route } from "$lib/routes";
  import EmptyState from "$lib/components/EmptyState.svelte";

  let { route }: { route: Route } = $props();
</script>

<section class="fp-screen">
  <PageHead title={route.label()} />
  <div class="fp-card fp-card--center">
    <EmptyState icon={route.icon} title={m.placeholder_title()} text={m.placeholder_text()} />
  </div>
</section>
