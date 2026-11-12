<script lang="ts">
  import { router } from "$lib/router.svelte";

  interface Tab {
    id: string;
    label: string;
    /** Where the tab lives; opening it is a navigation, so deep links and the browser back work. */
    path: string;
  }

  interface Props {
    tabs: Tab[];
    current: string;
    label: string;
    /** Prefix of the tab and panel ids. */
    id: string;
  }

  let { tabs, current, label, id }: Props = $props();

  function onkeydown(event: KeyboardEvent) {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const at = tabs.findIndex((t) => t.id === current);
    const next = tabs[(at + step + tabs.length) % tabs.length];
    router.go(next.path);
    queueMicrotask(() => document.getElementById(`${id}-tab-${next.id}`)?.focus());
  }
</script>

<div class="fp-tabs" role="tablist" aria-label={label}>
  {#each tabs as t (t.id)}
    <button
      type="button"
      class="fp-tab"
      role="tab"
      id="{id}-tab-{t.id}"
      aria-selected={t.id === current}
      aria-controls="{id}-panel"
      tabindex={t.id === current ? 0 : -1}
      onclick={() => router.go(t.path)}
      {onkeydown}>{t.label}</button
    >
  {/each}
</div>
