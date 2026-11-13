<script lang="ts">
  import Plus from "@lucide/svelte/icons/plus";
  import PanelLeftClose from "@lucide/svelte/icons/panel-left-close";
  import PanelLeftOpen from "@lucide/svelte/icons/panel-left-open";
  import { keyLabel } from "$lib/keys";
  import { m } from "$lib/paraglide/messages";
  import { routes, type Route, type RouteId } from "$lib/routes";
  import Button from "./Button.svelte";
  import IconButton from "./IconButton.svelte";
  import SidebarItem from "./SidebarItem.svelte";
  import LedgerMenu from "./LedgerMenu.svelte";

  interface Props {
    collapsed: boolean;
    current?: RouteId;
    /** The open ledger: its name is always visible (full form) or in the avatar's title (rail). The ledger menu also carries its sync state. */
    ledger: { name: string };
    onswitch: () => void;
    /** Opens the quick entry dialog (N). */
    onnew: () => void;
    /** Collapses or expands the sidebar (same as Ctrl+B). */
    ontoggle: () => void;
    /** Pending counts per item. */
    pending?: Partial<Record<RouteId, number>>;
  }

  let { collapsed, current, ledger, onswitch, onnew, ontoggle, pending = {} }: Props = $props();

  const toggleLabel = $derived(collapsed ? m.sidebar_expand() : m.sidebar_collapse());
</script>

{#snippet item(route: Route)}
  <SidebarItem
    href={`#${route.path}`}
    icon={route.icon}
    label={route.label()}
    count={pending[route.id]}
    current={route.id === current}
    rail={collapsed}
  />
{/snippet}

<nav class={["fp-nav", collapsed && "rail"]} aria-label={m.nav_label()}>
  <div class="top">
    <LedgerMenu {ledger} rail={collapsed} {onswitch} />
    <IconButton
      icon={collapsed ? PanelLeftOpen : PanelLeftClose}
      size="sm"
      label={toggleLabel}
      shortcut={keyLabel("ctrl+b")}
      aria-expanded={!collapsed}
      onclick={ontoggle}
    />
  </div>

  {#if collapsed}
    <IconButton icon={Plus} variant="soft" label={m.action_new_entry()} shortcut="N" onclick={onnew} />
  {:else}
    <Button class="new" variant="primary" icon={Plus} shortcut="N" onclick={onnew}>{m.action_new_entry()}</Button>
  {/if}

  <div class="items">
    {#each routes.filter((r) => !r.foot) as route (route.id)}
      {@render item(route)}
    {/each}
  </div>

  <!-- The foot: the seldom-used destinations (Ctrl+5 and Ctrl+6 as well). The sync state lives in the ledger menu. -->
  <div class="items foot">
    {#each routes.filter((r) => r.foot) as route (route.id)}
      {@render item(route)}
    {/each}
  </div>
</nav>

<style>
  nav {
    flex: 0 0 auto;
    overflow-y: auto;
    gap: 16px;
  }
  /* Full form: narrower windows give the content more room, down to a still readable minimum. */
  nav:not(.rail) {
    width: clamp(208px, 24vw, var(--size-sidebar));
    padding: 14px 12px;
  }
  /* The shortcut hints are the first thing to go when the sidebar has less room. */
  @media (max-width: 899px) {
    nav:not(.rail) :global(.fp-kbd) {
      display: none;
    }
  }
  /* On short windows the nav scrolls instead of squashing its buttons. */
  nav > :global(*),
  .items > :global(*) {
    flex-shrink: 0;
  }
  .top {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  /* "Novo lançamento" lines up with the items: same height, same icon column, the shortcut at the end. */
  nav :global(.new) {
    height: 38px;
    padding: 0 12px;
    justify-content: flex-start;
    gap: 12px;
    border-radius: var(--radius-md);
    font-size: 14px;
  }
  nav :global(.new .fp-ico) {
    width: 18px;
    height: 18px;
  }
  nav :global(.new .fp-kbd) {
    margin-left: auto;
  }
  .items {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .foot {
    margin-top: auto;
  }
  .rail {
    width: var(--size-rail);
    align-items: center;
    gap: 12px;
    padding: 14px 0;
  }
  .rail .top {
    flex-direction: column;
    gap: 2px;
  }
  .rail .items {
    align-items: center;
    gap: 6px;
  }
</style>
