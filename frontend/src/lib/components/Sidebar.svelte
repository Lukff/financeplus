<script lang="ts">
  import ChevronsUpDown from "@lucide/svelte/icons/chevrons-up-down";
  import Plus from "@lucide/svelte/icons/plus";
  import PanelLeftClose from "@lucide/svelte/icons/panel-left-close";
  import PanelLeftOpen from "@lucide/svelte/icons/panel-left-open";
  import { keyLabel } from "$lib/keys";
  import { m } from "$lib/paraglide/messages";
  import { routes, type Route, type RouteId } from "$lib/routes";
  import Button from "./Button.svelte";
  import IconButton from "./IconButton.svelte";
  import SidebarItem from "./SidebarItem.svelte";
  import SyncChip from "./SyncChip.svelte";

  interface Props {
    collapsed: boolean;
    current?: RouteId;
    /** The open ledger: its name is always visible (full form) or in the avatar's title (rail). */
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

  const initial = $derived([...ledger.name][0]?.toUpperCase() ?? "");
  const toggleLabel = $derived(collapsed ? m.sidebar_expand() : m.sidebar_collapse());
  const ledgerLabel = $derived(m.ledger_open_aria({ name: ledger.name }));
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

  {#if collapsed}
    <IconButton icon={Plus} variant="soft" label={m.action_new_entry()} shortcut="N" onclick={onnew} />
  {:else}
    <Button variant="primary" size="lg" block icon={Plus} shortcut="N" onclick={onnew}>{m.action_new_entry()}</Button>
  {/if}

  <div class="items">
    {#each routes.filter((r) => !r.foot) as route (route.id)}
      {@render item(route)}
    {/each}
  </div>

  <!-- The foot: the sync status, then the seldom-used destinations (Ctrl+5 and Ctrl+6 as well). -->
  <div class="foot">
    <SyncChip rail={collapsed} />
    <div class="items">
      {#each routes.filter((r) => r.foot) as route (route.id)}
        {@render item(route)}
      {/each}
    </div>
  </div>

  <button
    type="button"
    class={["fp-navitem", "toggle", collapsed && "fp-navitem--rail"]}
    aria-label={toggleLabel}
    aria-expanded={!collapsed}
    title={`${toggleLabel} · ${keyLabel("ctrl+b")}`}
    onclick={ontoggle}
  >
    <!-- Icon only, in both forms: a quiet control (UX1-S18); the label and Ctrl+B live in the tooltip. -->
    {#if collapsed}
      <PanelLeftOpen class="fp-ico fp-ico--lg" aria-hidden="true" />
    {:else}
      <PanelLeftClose class="fp-ico fp-ico--lg" aria-hidden="true" />
    {/if}
  </button>
</nav>

<style>
  nav {
    flex: 0 0 auto;
    overflow-y: auto;
  }
  /* Full form: narrower windows give the content more room, down to a still readable minimum. */
  nav:not(.rail) {
    width: clamp(208px, 24vw, var(--size-sidebar));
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
  .items {
    display: flex;
    flex-direction: column;
    gap: 4px;
    margin-top: var(--space-2);
  }
  .foot {
    margin-top: auto;
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
  }
  .rail .foot {
    align-items: center;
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
  .toggle {
    margin-top: var(--space-2);
    border: 0;
    background: transparent;
    font: inherit;
    font-size: 13px;
    font-weight: 600;
    cursor: pointer;
    text-align: left;
  }
  .toggle:hover {
    background: var(--surface-hover);
    color: var(--ink);
  }
  /* Icon only: as small as the icon, at the start of the foot row. */
  .toggle:not(.fp-navitem--rail) {
    align-self: flex-start;
    width: auto;
  }
</style>
