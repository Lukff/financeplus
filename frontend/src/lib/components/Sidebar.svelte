<script lang="ts">
  import ArrowLeftRight from "@lucide/svelte/icons/arrow-left-right";
  import ChevronsUpDown from "@lucide/svelte/icons/chevrons-up-down";
  import { m } from "$lib/paraglide/messages";
  import { routes, type RouteId } from "$lib/routes";
  import SidebarItem from "./SidebarItem.svelte";

  interface Props {
    collapsed: boolean;
    current?: RouteId;
    /** The open ledger: its name is always visible (full form) or in the avatar's title (rail). */
    ledger: { name: string };
    onswitch: () => void;
    /** Pending counts per item. */
    pending?: Partial<Record<RouteId, number>>;
  }

  let { collapsed, current, ledger, onswitch, pending = {} }: Props = $props();

  const initial = $derived([...ledger.name][0]?.toUpperCase() ?? "");
  const ledgerLabel = $derived(m.ledger_open_aria({ name: ledger.name }));
</script>

<nav class={["fp-nav", collapsed && "rail"]} aria-label={m.nav_label()}>
  {#if collapsed}
    <button type="button" class="fp-iconbtn fp-iconbtn--accent avatar-only" aria-label={ledgerLabel} title={ledger.name} onclick={onswitch}>
      {initial}
    </button>
  {:else}
    <button type="button" class="fp-ledger" aria-label={ledgerLabel} onclick={onswitch}>
      <span class="fp-avatar" aria-hidden="true">{initial}</span>
      <strong class="ledger-name">{ledger.name}</strong>
      <ChevronsUpDown class="fp-ico" aria-hidden="true" />
    </button>
  {/if}

  <div class="items">
    {#each routes as route (route.id)}
      <SidebarItem
        href={`#${route.path}`}
        icon={route.icon}
        label={route.label()}
        count={pending[route.id]}
        current={route.id === current}
        rail={collapsed}
      />
    {/each}
  </div>

  <button
    type="button"
    class={["fp-navitem", "switch", collapsed && "fp-navitem--rail"]}
    aria-label={collapsed ? m.nav_switch_ledger() : undefined}
    title={collapsed ? m.nav_switch_ledger() : undefined}
    onclick={onswitch}
  >
    <ArrowLeftRight class="fp-ico" aria-hidden="true" />
    {#if !collapsed}{m.nav_switch_ledger()}{/if}
  </button>
</nav>

<style>
  nav {
    flex: 0 0 auto;
    overflow-y: auto;
  }
  .items {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-top: var(--space-2);
  }
  .rail {
    width: var(--size-rail);
    align-items: center;
    gap: 6px;
    padding: 14px 0;
  }
  .rail .items {
    align-items: center;
    gap: 6px;
  }
  .ledger-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 700;
  }
  .avatar-only {
    border-radius: 50%;
    font: inherit;
    font-weight: 800;
  }
  .switch {
    margin-top: auto;
    border: 0;
    background: transparent;
    font: inherit;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    text-align: left;
  }
  .switch:hover {
    background: var(--surface-hover);
    color: var(--ink);
  }
</style>
