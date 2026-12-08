<script lang="ts">
  import { onMount } from "svelte";
  import { keepFresh } from "$lib/ledgerActivity.svelte";
  import { hasFiles } from "$lib/fileDrag";
  import { errorMessage } from "$lib/errors";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { AppService } from "$bindings";
  import { onQuitRequested } from "$lib/appClose";
  import { closeGuard } from "$lib/closeGuard.svelte";
  import { isStatementsPath } from "$lib/cards";
  import { accountIdFromPath, registerLinkFromPath } from "$lib/register";
  import { importPath } from "$lib/importing";
  import { reviewState } from "$lib/review.svelte";
  import { routes, tabParam } from "$lib/routes";
  import { router } from "$lib/router.svelte";
  import { shortcuts } from "$lib/shortcuts.svelte";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { sidebar } from "$lib/sidebar.svelte";
  import { budgetAlerts } from "$lib/budgetAlerts.svelte";
  import { syncStatus } from "$lib/sync.svelte";
  import { initTheme } from "$lib/theme.svelte";
  import { adoptEarlierLocale, initLocale, locale } from "$lib/locale.svelte";
  import { APP_LOCALES, type AppLocale } from "$lib/locale";
  import { contentWidth, initContentWidth } from "$lib/contentWidth.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import { initTextSize, textSize } from "$lib/textSize.svelte";
  import { announceNewVersion } from "$lib/updates";
  import CloseGuardDialog from "./screens/CloseGuardDialog.svelte";
  import Sidebar from "$lib/components/Sidebar.svelte";
  import TitleBar from "$lib/components/TitleBar.svelte";
  import { appWindow } from "$lib/appWindow.svelte";
  import ShortcutsDialog from "$lib/components/ShortcutsDialog.svelte";
  import ToastHost from "$lib/components/ToastHost.svelte";
  import ImportDrop from "./screens/ImportDrop.svelte";
  import LedgerPicker from "./screens/LedgerPicker.svelte";
  import QuickEntryDialog from "./screens/QuickEntryDialog.svelte";
  import InstallmentPlanDialog from "./screens/InstallmentPlanDialog.svelte";
  import { allEntriesLinkFromPath } from "$lib/allEntries";
  import TransactionDetailsDialog from "./screens/TransactionDetailsDialog.svelte";
  import CommandBarHost from "./screens/CommandBarHost.svelte";
  import { commandBar } from "$lib/commandBar.svelte";
  import { createRequest } from "$lib/createRequest.svelte";
  import { canReceiveFrom, canSendFrom } from "$lib/sync";
  import { theme } from "$lib/theme.svelte";
  import { THEME_PREFERENCES, type ThemePreference } from "$lib/theme";
  import { allEntriesPath } from "$lib/allEntries";

  let helpOpen = $state(false);

  $effect(initTheme);
  $effect(initLocale);
  $effect(initTextSize);
  onMount(() => void textSize.load());
  $effect(adoptEarlierLocale);
  onMount(() => void locale.load());
  $effect(initContentWidth);
  $effect(() => router.listen());
  $effect(() => shortcuts.listen());
  $effect(() => appWindow.track());
  $effect(() => appWindow.setTitle(ledgerState.current?.name));
  onMount(announceNewVersion);
  // The webview's own find bar never opens: Ctrl+F belongs to the app (the filter of a register) and
  // does nothing elsewhere. WebView2 already has browser keys off (Wails sets
  // AreBrowserAcceleratorKeysEnabled to false); this also covers the dev server in a browser.
  // Registered after the shortcuts listener, so the filter shortcut still runs first.
  $effect(() => {
    const onKeydown = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === "f") event.preventDefault();
    };
    window.addEventListener("keydown", onKeydown);
    return () => window.removeEventListener("keydown", onKeydown);
  });
  $effect(() => {
    ledgerState.init().catch((error) => {
      ledgerState.ready = true; // fall through to the picker, which shows the problem
      toasts.push({ title: errorMessage(error), tone: "error" });
    });
  });

  // Ledger-wide figures follow the screens, the ledger's writes and the window coming back into
  // focus: the sync state (the cloud program delivers files on its own), the "estourou" badge of
  // Planejar and the queue count behind the badge of Contas (and the strip on Início).
  const ledgerOpen = () => !!ledgerState.current;
  const screen = () => router.path;
  keepFresh(() => syncStatus.refresh(), ledgerOpen, screen);
  keepFresh(() => budgetAlerts.refresh(), ledgerOpen, screen);
  keepFresh(() => reviewState.refresh(), ledgerOpen, screen);

  // Dropping a file anywhere must never make the webview open it: the browser default is cancelled
  // for every drag of files, on every screen and before a ledger is open. ImportDrop and the
  // importer's own drop zone decide what a drop means.
  const keepFileOut = (event: DragEvent) => {
    if (hasFiles(event)) event.preventDefault();
  };

  // The window's close button: the Go shell hands the request over, and the app quits once the
  // user has decided what to do about unsent changes.
  $effect(() => onQuitRequested(() => void closeGuard.request(() => AppService.Quit())));

  // The text filter of the screen on show (registers and the all-entries list mark theirs).
  const filterField = () => document.querySelector<HTMLInputElement>("main input[data-filter-text]");

  // Screen shortcuts only make sense inside an open ledger; the picker has no screens.
  const inLedger = (run: () => void) => () => {
    if (ledgerState.current) run();
  };

  $effect(() => {
    const cleanups = [
      shortcuts.register({
        id: "help",
        keys: "?",
        fixed: true,
        group: "general",
        label: () => m.shortcut_help(),
        run: () => (helpOpen = true),
      }),
      shortcuts.register({
        id: "command-bar",
        keys: "ctrl+k",
        group: "general",
        label: () => m.shortcut_command_bar(),
        bar: false,
        run: inLedger(() => {
          // Not over another dialog: the bar would open behind its focus trap.
          if (!commandBar.open && document.querySelector('[role="dialog"][aria-modal="true"]')) return;
          commandBar.toggle("command");
        }),
      }),
      shortcuts.register({
        id: "search",
        keys: "/",
        group: "general",
        label: () => m.shortcut_search(),
        bar: false,
        run: inLedger(() => {
          if (!commandBar.open && document.querySelector('[role="dialog"][aria-modal="true"]')) return;
          commandBar.toggle("search");
        }),
      }),
      shortcuts.register({
        id: "filter.focus",
        keys: "ctrl+f",
        group: "general",
        label: () => m.shortcut_focus_filter(),
        when: () => !!filterField(),
        run: () => {
          const field = filterField();
          field?.focus();
          field?.select();
        },
      }),
      shortcuts.register({
        id: "sidebar.toggle",
        keys: "ctrl+b",
        group: "general",
        label: () => m.shortcut_toggle_sidebar(),
        run: inLedger(() => sidebar.toggle()),
      }),
      shortcuts.register({
        id: "width.toggle",
        keys: "ctrl+shift+l",
        group: "general",
        label: () => m.shortcut_toggle_width(),
        keywords: () => m.cmd_width_keywords(),
        checked: () => contentWidth.width === "full",
        run: inLedger(() => contentWidth.toggle()),
      }),
      shortcuts.register({
        id: "entry.new",
        keys: "n",
        group: "general",
        label: () => m.shortcut_new_entry(),
        keywords: () => m.cmd_entry_keywords(),
        run: inLedger(() => quickEntry.show()),
      }),
      shortcuts.register({
        id: "import",
        keys: "i",
        group: "general",
        label: () => m.shortcut_import(),
        // From an account's register the importer opens with that account chosen.
        run: inLedger(() => router.go(importPath(accountIdFromPath(router.path) ?? 0))),
      }),
      shortcuts.register({
        id: "entry.expense",
        keys: "g",
        group: "general",
        label: () => m.shortcut_new_expense(),
        keywords: () => m.cmd_entry_keywords(),
        run: inLedger(() => quickEntry.show({ kind: "expense" })),
      }),
      shortcuts.register({
        id: "entry.income",
        keys: "r",
        group: "general",
        label: () => m.shortcut_new_income(),
        keywords: () => m.cmd_entry_keywords(),
        run: inLedger(() => quickEntry.show({ kind: "income" })),
      }),
      shortcuts.register({
        id: "entry.transfer",
        keys: "t",
        group: "general",
        label: () => m.shortcut_new_transfer(),
        keywords: () => m.cmd_entry_keywords(),
        run: inLedger(() => quickEntry.show({ kind: "transfer" })),
      }),
      ...routes.map((route, index) =>
        shortcuts.register({
          id: `go:${route.path}`,
          keys: `ctrl+${index + 1}`,
          group: "navigation",
          label: () => m.shortcut_go_to({ screen: route.label() }),
          run: inLedger(() => router.go(route.path)),
        }),
      ),
    ];
    return () => cleanups.forEach((cleanup) => cleanup());
  });

  // Commands of the bar that have no key of their own.
  $effect(() => {
    const syncState = () => syncStatus.status?.state;
    const goSync = (kind: "send" | "receive") => () => {
      syncStatus.requested = kind;
      router.go("/sincronizacao");
    };
    const themeLabels: Record<ThemePreference, () => string> = {
      light: () => m.settings_theme_light(),
      dark: () => m.settings_theme_dark(),
      system: () => m.settings_theme_system(),
    };
    const localeNames: Record<AppLocale, string> = {
      "pt-BR": "Português (Brasil)",
      en: "English",
    };
    const cleanups = [
      commandBar.register({
        id: "account.new",
        group: "actions",
        label: () => m.accounts_new(),
        run: () => {
          createRequest.pending = "account";
          router.go("/contas");
        },
      }),
      commandBar.register({
        id: "tag.new",
        group: "actions",
        label: () => m.tags_new_tag(),
        run: () => {
          createRequest.pending = "tag";
          router.go("/organizar");
        },
      }),
      commandBar.register({
        id: "sync.send",
        group: "actions",
        label: () => m.cmd_sync_send(),
        keywords: () => m.cmd_sync_keywords(),
        available: () => canSendFrom(syncState()),
        run: goSync("send"),
      }),
      commandBar.register({
        id: "sync.receive",
        group: "actions",
        label: () => m.cmd_sync_receive(),
        keywords: () => m.cmd_sync_keywords(),
        available: () => canReceiveFrom(syncState()),
        run: goSync("receive"),
      }),
      commandBar.register({
        id: "ledger.switch",
        group: "actions",
        label: () => m.cmd_switch_ledger(),
        run: () => void switchLedger(),
      }),
      commandBar.register({
        id: "go:/lancamentos",
        group: "screens",
        label: () => m.cmd_go_entries(),
        run: () => router.go(allEntriesPath()),
      }),
      commandBar.register({
        id: "go:/sincronizacao",
        group: "screens",
        label: () => m.cmd_go_sync(),
        keywords: () => m.cmd_sync_keywords(),
        available: () => !!syncState() && syncState() !== "off",
        run: () => router.go("/sincronizacao"),
      }),
      commandBar.register({
        id: "go:/configuracoes#moedas",
        group: "screens",
        label: () => m.cmd_go_rates(),
        keywords: () => m.cmd_go_rates_keywords(),
        run: () => {
          router.go("/configuracoes");
          // Settings loads on demand: wait (up to about a second) for the section before scrolling.
          let tries = 60;
          const scroll = () => {
            const el = document.getElementById("moedas");
            if (el) el.scrollIntoView({ block: "start" });
            else if (tries-- > 0) requestAnimationFrame(scroll);
          };
          requestAnimationFrame(scroll);
        },
      }),
      ...THEME_PREFERENCES.map((preference) =>
        commandBar.register({
          id: `theme:${preference}`,
          group: "settings",
          label: () => m.cmd_theme({ name: themeLabels[preference]() }),
          keywords: () => m.cmd_theme_keywords(),
          current: () => theme.preference === preference,
          run: () => theme.set(preference),
        }),
      ),
      ...APP_LOCALES.map((loc) =>
        commandBar.register({
          id: `locale:${loc}`,
          group: "settings",
          label: () => m.cmd_locale({ name: localeNames[loc] }),
          keywords: () => m.cmd_locale_keywords(),
          current: () => locale.current === loc,
          run: () => locale.set(loc),
        }),
      ),
    ];
    return () => cleanups.forEach((cleanup) => cleanup());
  });

  const route = $derived(router.route);
  // The budget is a card screen, the other tabs of Planejar are tables.
  const layout = $derived(
    route?.id === "plan" && tabParam(router.path) === "orcamento" ? "wide" : (route?.layout ?? "wide"),
  );
  const registerId = $derived(accountIdFromPath(router.path));
  const registerLink = $derived(registerLinkFromPath(router.path));
  const showDev = $derived((import.meta.env.DEV || __MOCK_BINDINGS__) && router.path === "/dev/componentes");

  async function switchLedger() {
    try {
      await closeGuard.request(() => ledgerState.close());
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }
</script>

<svelte:window ondragover={keepFileOut} ondrop={keepFileOut} />

<div class="frame" class:titled={appWindow.custom}>
  {#if appWindow.custom}
    <TitleBar
      commandShortcut={shortcuts.hint("command-bar")}
      oncommand={ledgerState.current ? () => commandBar.toggle("command") : undefined}
      maximized={appWindow.maximized}
      onminimize={() => appWindow.minimize()}
      onmaximize={() => appWindow.toggleMaximize()}
      onclose={() => appWindow.close()}
    />
  {/if}
  <div class="frame-body">
    {#if !ledgerState.ready}
      <!-- Waiting for the first answer from Go. -->
    {:else if !ledgerState.current}
      <LedgerPicker />
    {:else}
      <div class="shell">
        <Sidebar
          collapsed={sidebar.collapsed}
          current={route?.sidebar ?? route?.id}
          ledger={ledgerState.current}
          pending={{ plan: budgetAlerts.over, accounts: reviewState.count }}
          onswitch={switchLedger}
          onnew={() => quickEntry.show()}
          ontoggle={() => sidebar.toggle()}
        />
        <main>
          <div class="fp-page" data-layout={layout}>
            {#key ledgerState.generation}
              {#if showDev}
                {#await import("./screens/DevComponents.svelte") then { default: DevComponents }}
                  <DevComponents />
                {/await}
              {:else if route?.id === "home"}
                {#await import("./screens/Home.svelte") then { default: Home }}
                  <Home />
                {/await}
              {:else if route?.id === "accounts"}
                {#if registerId !== null}
                  {#if isStatementsPath(router.path)}
                    {#await import("./screens/Statements.svelte") then { default: Statements }}
                      <!-- A new link (another filter) opens a fresh register. -->
                      {#key router.path}
                        <Statements accountId={registerId} />
                      {/key}
                    {/await}
                  {:else}
                    {#await import("./screens/Register.svelte") then { default: Register }}
                      <!-- A new link (another filter) opens a fresh register. -->
                      {#key router.path}
                        <Register
                          accountId={registerId}
                          initialTagId={registerLink.tagId}
                          initialUntagged={registerLink.untagged}
                          initialPayeeId={registerLink.payeeId}
                          initialBatchId={registerLink.batchId}
                          initialPlanId={registerLink.planId}
                          initialScheduleId={registerLink.scheduleId}
                          initialFrom={registerLink.from}
                          initialTo={registerLink.to}
                          initialTransactionId={registerLink.transactionId}
                        />
                      {/key}
                    {/await}
                  {/if}
                {:else}
                  {#await import("./screens/Accounts.svelte") then { default: Accounts }}
                    <Accounts />
                  {/await}
                {/if}
              {:else if route?.id === "plan"}
                {#await import("./screens/Planejar.svelte") then { default: Planejar }}
                  <Planejar />
                {/await}
              {:else if route?.id === "organize"}
                {#await import("./screens/Organizar.svelte") then { default: Organizar }}
                  <Organizar />
                {/await}
              {:else if route?.id === "entries"}
                {#await import("./screens/AllEntries.svelte") then { default: AllEntries }}
                  {#key router.path}<AllEntries initial={allEntriesLinkFromPath(router.path)} />{/key}
                {/await}
              {:else if route?.id === "import"}
                {#await import("./screens/Import.svelte") then { default: Import }}
                  <Import />
                {/await}
              {:else if route?.id === "reports"}
                {#await import("./screens/Reports.svelte") then { default: Reports }}
                  <Reports />
                {/await}
              {:else if route?.id === "settings"}
                {#await import("./screens/Settings.svelte") then { default: Settings }}
                  <Settings />
                {/await}
              {:else if route?.id === "sync"}
                {#if router.path === "/sincronizacao/escolher"}
                  {#await import("./screens/SyncChoice.svelte") then { default: SyncChoice }}
                    <SyncChoice />
                  {/await}
                {:else}
                  {#await import("./screens/Sync.svelte") then { default: Sync }}
                    <Sync />
                  {/await}
                {/if}
              {:else if route}
                {#await import("./screens/Placeholder.svelte") then { default: Placeholder }}
                  {#key route.id}
                    <Placeholder {route} />
                  {/key}
                {/await}
              {/if}
            {/key}
          </div>
        </main>
      </div>
    {/if}
  </div>
</div>

{#if ledgerState.current}
  <QuickEntryDialog />
  <TransactionDetailsDialog />
  <ImportDrop />
  <InstallmentPlanDialog />
{/if}
{#if ledgerState.current}
  <CloseGuardDialog />
{/if}
{#if ledgerState.current}
  <CommandBarHost />
{/if}
<ShortcutsDialog bind:open={helpOpen} />
<ToastHost />

<style>
  /* The app's own title bar on top; everything else fills the rest of the window. */
  .frame {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  /* Screens that size themselves to the window (the register) subtract the bar. */
  .frame.titled {
    --titlebar-height: var(--size-control);
  }
  .frame-body {
    flex: 1;
    min-height: 0;
  }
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
    padding: var(--page-pad);
  }
</style>
