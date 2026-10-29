<script lang="ts">
  import { errorMessage } from "$lib/errors";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { AppService } from "$bindings";
  import { onQuitRequested } from "$lib/appClose";
  import { closeGuard } from "$lib/closeGuard.svelte";
  import { isStatementsPath } from "$lib/cards";
  import { accountIdFromPath, registerLinkFromPath } from "$lib/register";
  import { routes } from "$lib/routes";
  import { router } from "$lib/router.svelte";
  import { shortcuts } from "$lib/shortcuts.svelte";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { sidebar } from "$lib/sidebar.svelte";
  import { budgetAlerts } from "$lib/budgetAlerts.svelte";
  import { syncStatus } from "$lib/sync.svelte";
  import { initTheme } from "$lib/theme.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import CloseGuardDialog from "./screens/CloseGuardDialog.svelte";
  import Sidebar from "$lib/components/Sidebar.svelte";
  import ShortcutsDialog from "$lib/components/ShortcutsDialog.svelte";
  import ToastHost from "$lib/components/ToastHost.svelte";
  import Accounts from "./screens/Accounts.svelte";
  import Budgets from "./screens/Budgets.svelte";
  import DevComponents from "./screens/DevComponents.svelte";
  import Home from "./screens/Home.svelte";
  import Import from "./screens/Import.svelte";
  import LedgerPicker from "./screens/LedgerPicker.svelte";
  import Placeholder from "./screens/Placeholder.svelte";
  import QuickEntryDialog from "./screens/QuickEntryDialog.svelte";
  import Register from "./screens/Register.svelte";
  import Reports from "./screens/Reports.svelte";
  import InstallmentPlanDialog from "./screens/InstallmentPlanDialog.svelte";
  import Agendados from "./screens/Agendados.svelte";
  import Statements from "./screens/Statements.svelte";
  import Payees from "./screens/Payees.svelte";
  import Settings from "./screens/Settings.svelte";
  import Sync from "./screens/Sync.svelte";
  import SyncChoice from "./screens/SyncChoice.svelte";
  import Tags from "./screens/Tags.svelte";
  import TransactionDetailsDialog from "./screens/TransactionDetailsDialog.svelte";

  let helpOpen = $state(false);

  $effect(initTheme);
  $effect(() => router.listen());
  $effect(() => shortcuts.listen());
  $effect(() => {
    ledgerState.init().catch((error) => {
      ledgerState.ready = true; // fall through to the picker, which shows the problem
      toasts.push({ title: errorMessage(error), tone: "error" });
    });
  });

  // The folder may have changed under us (the cloud program delivers files on its own), and a
  // screen change is a natural moment to notice local changes.
  $effect(() => {
    if (!ledgerState.current) return;
    const onFocus = () => void syncStatus.refresh();
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  });
  $effect(() => {
    void router.path;
    if (ledgerState.current) void syncStatus.refresh();
  });
  // The "estourou" badge of Orçamentos follows the screens and the ledger's writes.
  $effect(() => {
    void router.path;
    if (ledgerState.current) void budgetAlerts.refresh();
  });
  $effect(() => {
    if (!ledgerState.current) return;
    const onFocus = () => void budgetAlerts.refresh();
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  });

  // The window's close button: the Go shell hands the request over, and the app quits once the
  // user has decided what to do about unsent changes.
  $effect(() => onQuitRequested(() => void closeGuard.request(() => AppService.Quit())));

  // Screen shortcuts only make sense inside an open ledger; the picker has no screens.
  const inLedger = (run: () => void) => () => {
    if (ledgerState.current) run();
  };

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
        run: inLedger(() => sidebar.toggle()),
      }),
      shortcuts.register({
        keys: "n",
        group: "general",
        label: () => m.shortcut_new_entry(),
        run: inLedger(() => quickEntry.show()),
      }),
      shortcuts.register({
        keys: "g",
        group: "general",
        label: () => m.shortcut_new_expense(),
        run: inLedger(() => quickEntry.show({ kind: "expense" })),
      }),
      shortcuts.register({
        keys: "r",
        group: "general",
        label: () => m.shortcut_new_income(),
        run: inLedger(() => quickEntry.show({ kind: "income" })),
      }),
      shortcuts.register({
        keys: "t",
        group: "general",
        label: () => m.shortcut_new_transfer(),
        run: inLedger(() => quickEntry.show({ kind: "transfer" })),
      }),
      ...routes.map((route, index) =>
        shortcuts.register({
          keys: `ctrl+${index + 1}`,
          group: "navigation",
          label: () => m.shortcut_go_to({ screen: route.label() }),
          run: inLedger(() => router.go(route.path)),
        }),
      ),
    ];
    return () => cleanups.forEach((cleanup) => cleanup());
  });

  const route = $derived(router.route);
  const registerId = $derived(accountIdFromPath(router.path));
  const registerLink = $derived(registerLinkFromPath(router.path));
  const showDev = $derived(import.meta.env.DEV && router.path === "/dev/componentes");

  async function switchLedger() {
    try {
      await closeGuard.request(() => ledgerState.close());
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }
</script>

{#if !ledgerState.ready}
  <!-- Waiting for the first answer from Go. -->
{:else if !ledgerState.current}
  <LedgerPicker />
{:else}
  <div class="shell">
    <Sidebar
      collapsed={sidebar.collapsed}
      current={route?.id}
      ledger={ledgerState.current}
      pending={{ budgets: budgetAlerts.over }}
      onswitch={switchLedger}
      onnew={() => quickEntry.show()}
      ontoggle={() => sidebar.toggle()}
    />
    <main class={route?.layout === "work" ? "work" : "wide"}>
    {#key ledgerState.generation}
      {#if showDev}
        <DevComponents />
      {:else if route?.id === "home"}
        <Home />
      {:else if route?.id === "accounts"}
        {#if registerId !== null}
          <!-- A new link (another filter) opens a fresh register. -->
          {#key router.path}
            {#if isStatementsPath(router.path)}
              <Statements accountId={registerId} />
            {:else}
            <Register accountId={registerId} initialTagId={registerLink.tagId} initialUntagged={registerLink.untagged} initialPayeeId={registerLink.payeeId} initialBatchId={registerLink.batchId} initialPlanId={registerLink.planId} />
            {/if}
          {/key}
        {:else}
          <Accounts />
        {/if}
      {:else if route?.id === "tags"}
        <Tags />
      {:else if route?.id === "payees"}
        <Payees />
      {:else if route?.id === "scheduled"}
        <Agendados />
      {:else if route?.id === "import"}
        <Import />
      {:else if route?.id === "budgets"}
        <Budgets />
      {:else if route?.id === "reports"}
        <Reports />
      {:else if route?.id === "settings"}
        <Settings />
      {:else if route?.id === "sync"}
        {#if router.path === "/sincronizacao/escolher"}
          <SyncChoice />
        {:else}
          <Sync />
        {/if}
      {:else if route}
        {#key route.id}
          <Placeholder {route} />
        {/key}
      {/if}
    {/key}
    </main>
  </div>
{/if}

{#if ledgerState.current}
  <QuickEntryDialog />
  <TransactionDetailsDialog />
  <InstallmentPlanDialog />
{/if}
{#if ledgerState.current}
  <CloseGuardDialog />
{/if}
<ShortcutsDialog bind:open={helpOpen} />
<ToastHost />

<style>
  .shell {
    display: flex;
    height: 100%;
    overflow: hidden;
  }
  main {
    flex: 1;
    min-width: 0;
    overflow: auto;
    overscroll-behavior: contain;
    /* Containing block for absolutely positioned descendants (the visually hidden .fp-sr inputs):
       without it they anchor to the viewport and make the whole document scrollable. */
    position: relative;
  }
  main.wide {
    padding: clamp(var(--space-4), 3vw, var(--space-8));
  }
  main.work {
    padding: var(--space-4);
  }
</style>
