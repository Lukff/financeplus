<script lang="ts">
  import { m } from "$lib/paraglide/messages";
  import { routes } from "$lib/routes";
  import { router } from "$lib/router.svelte";
  import { shortcuts } from "$lib/shortcuts.svelte";
  import { sidebar } from "$lib/sidebar.svelte";
  import { initTheme } from "$lib/theme";
  import Sidebar from "$lib/components/Sidebar.svelte";
  import ShortcutsDialog from "$lib/components/ShortcutsDialog.svelte";
  import ToastHost from "$lib/components/ToastHost.svelte";
  import DevComponents from "./screens/DevComponents.svelte";
  import Placeholder from "./screens/Placeholder.svelte";

  let helpOpen = $state(false);

  $effect(initTheme);
  $effect(() => router.listen());
  $effect(() => shortcuts.listen());

  $effect(() => {
    const cleanups = [
      shortcuts.register({
        keys: "?",
        group: "general",
        label: () => m.shortcut_help(),
        run: () => (helpOpen = true),
      }),
      shortcuts.register({
        keys: "ctrl+b",
        group: "general",
        label: () => m.shortcut_toggle_sidebar(),
        run: () => sidebar.toggle(),
      }),
      ...routes.map((route, index) =>
        shortcuts.register({
          keys: `ctrl+${index + 1}`,
          group: "navigation",
          label: () => m.shortcut_go_to({ screen: route.label() }),
          run: () => router.go(route.path),
        }),
      ),
    ];
    return () => cleanups.forEach((cleanup) => cleanup());
  });

  const route = $derived(router.route);
  const showDev = $derived(import.meta.env.DEV && router.path === "/dev/componentes");
</script>

<div class="shell">
  <Sidebar collapsed={sidebar.collapsed} current={route?.id} />
  <main class={route?.layout === "work" ? "work" : "wide"}>
    {#if showDev}
      <DevComponents />
    {:else if route}
      {#key route.id}
        <Placeholder {route} />
      {/key}
    {/if}
  </main>
</div>

<ShortcutsDialog bind:open={helpOpen} />
<ToastHost />

<style>
  .shell {
    display: flex;
    height: 100vh;
  }
  main {
    flex: 1;
    min-width: 0;
    overflow: auto;
  }
  main.wide {
    padding: var(--space-8);
  }
  main.work {
    padding: var(--space-4);
  }
</style>
