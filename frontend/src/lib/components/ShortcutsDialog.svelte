<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { keyLabel } from "$lib/keys";
  import { shortcuts, type ShortcutGroup } from "$lib/shortcuts.svelte";
  import Dialog from "./Dialog.svelte";

  let { open = $bindable() }: { open: boolean } = $props();

  const groups: { id: ShortcutGroup; title: () => string }[] = [
    { id: "general", title: () => m.shortcuts_group_general() },
    { id: "navigation", title: () => m.shortcuts_group_navigation() },
  ];
</script>

<Dialog bind:open title={m.shortcuts_title()}>
  {#each groups as group (group.id)}
    {@const items = shortcuts.list.filter((s) => s.group === group.id)}
    {#if items.length}
      <section>
        <h3 class="text-label fp-muted">{group.title()}</h3>
        <ul>
          {#each items as item (item.id)}
            <li>
              <span>{item.label()}</span>
              {#if item.keys}<kbd class="fp-kbd">{keyLabel(item.keys)}</kbd>{/if}
            </li>
          {/each}
        </ul>
      </section>
    {/if}
  {/each}
</Dialog>

<style>
  section h3 {
    margin: 0 0 var(--space-2);
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    min-height: var(--size-row);
  }
</style>
