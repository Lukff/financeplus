<script lang="ts">
  import ArrowLeftRight from "@lucide/svelte/icons/arrow-left-right";
  import Minus from "@lucide/svelte/icons/minus";
  import Plus from "@lucide/svelte/icons/plus";
  import { m } from "$lib/paraglide/messages";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import Button from "$lib/components/Button.svelte";
</script>

<section class="screen">
  <h1 class="text-title-1">{m.nav_home()}</h1>

  <div class="fp-card quick">
    <h2 class="fp-card-title">{m.home_quick_title()}</h2>
    <div class="fp-row">
      <Button variant="secondary" icon={Minus} shortcut="G" onclick={() => quickEntry.show({ kind: "expense" })}>
        {m.entry_expense()}
      </Button>
      <Button variant="secondary" icon={Plus} shortcut="R" onclick={() => quickEntry.show({ kind: "income" })}>
        {m.entry_income()}
      </Button>
      <Button variant="secondary" icon={ArrowLeftRight} shortcut="T" onclick={() => quickEntry.show({ kind: "transfer" })}>
        {m.entry_transfer()}
      </Button>
    </div>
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
  .quick {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
</style>
