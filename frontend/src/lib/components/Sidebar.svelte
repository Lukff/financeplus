<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { routes, type RouteId } from "$lib/routes";
  import SidebarItem from "./SidebarItem.svelte";

  interface Props {
    collapsed: boolean;
    current?: RouteId;
    /** Pending counts per item. */
    pending?: Partial<Record<RouteId, number>>;
  }

  let { collapsed, current, pending = {} }: Props = $props();
</script>

<nav class={["fp-nav", collapsed && "rail"]} aria-label={m.nav_label()}>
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
</nav>

<style>
  nav {
    flex: 0 0 auto;
    overflow-y: auto;
  }
  .rail {
    width: var(--size-rail);
    align-items: center;
    gap: 6px;
    padding: 14px 0;
  }
</style>
