<script lang="ts">
  import { tick } from "svelte";
  import ChevronsUpDown from "@lucide/svelte/icons/chevrons-up-down";
  import Cloud from "@lucide/svelte/icons/cloud";
  import { nextMenuIndex } from "$lib/menuNav";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { canSendFrom, chipFor, syncDotFor } from "$lib/sync";
  import { syncIcons } from "$lib/syncIcons";
  import { syncStatus } from "$lib/sync.svelte";

  interface Props {
    /** The open ledger: its name is always visible (full form) or in the avatar's title (rail). */
    ledger: { name: string };
    rail?: boolean;
    onswitch: () => void;
  }

  let { ledger, rail = false, onswitch }: Props = $props();

  const uid = $props.id();
  const menuId = `ledger-menu-${uid}`;

  let open = $state(false);
  let root = $state<HTMLElement>();
  let button = $state<HTMLButtonElement>();
  let popup = $state<HTMLElement>();
  let pos = $state<{ top: number; left: number } | null>(null);

  const initial = $derived([...ledger.name][0]?.toUpperCase() ?? "");
  const syncState = $derived(syncStatus.status?.state);
  const dot = $derived(syncDotFor(syncState));
  const chip = $derived(chipFor(syncState));
  const canSend = $derived(canSendFrom(syncState));
  const Icon = $derived(chip ? syncIcons[canSend ? "upload" : chip.icon] : undefined);
  const stateText = $derived(dot ? dot.label.charAt(0).toLowerCase() + dot.label.slice(1) : "");
  const label = $derived(
    dot ? m.ledger_menu_aria_state({ name: ledger.name, state: stateText }) : m.ledger_menu_aria({ name: ledger.name }),
  );

  function entries(): HTMLElement[] {
    return popup ? Array.from(popup.querySelectorAll<HTMLElement>('[role="menuitem"]')) : [];
  }

  async function show() {
    if (open) return;
    // A write that did not refresh the accounts (a tag, a rule) may have left the status behind.
    void syncStatus.refresh();
    pos = null;
    open = true;
    await tick();
    if (!popup || !button) return;
    popup.showPopover();
    const trigger = button.getBoundingClientRect();
    const box = popup.getBoundingClientRect();
    // Full form: under the row, aligned to its start. Rail: beside the avatar.
    const left = rail ? trigger.right + 8 : trigger.left;
    const top = rail ? trigger.top : trigger.bottom + 4;
    pos = {
      left: Math.max(8, Math.min(left, window.innerWidth - box.width - 8)),
      top: Math.max(8, Math.min(top, window.innerHeight - box.height - 8)),
    };
    // Hidden elements cannot take focus: wait for the placement to show the popup.
    await tick();
    entries()[0]?.focus({ preventScroll: true });
  }

  function hide(restoreFocus: boolean) {
    if (!open) return;
    open = false;
    pos = null;
    if (restoreFocus) button?.focus();
  }

  function onTriggerKey(event: KeyboardEvent) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      void show();
    }
  }

  function onKey(event: KeyboardEvent) {
    if (!open) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      hide(true);
      return;
    }
    if (event.key === "Tab") {
      hide(true);
      return;
    }
    const items = entries();
    const next = nextMenuIndex(event.key, items.indexOf(document.activeElement as HTMLElement), items.length);
    if (next !== null) {
      event.preventDefault();
      items[next]?.focus({ preventScroll: true });
    }
  }

  function sendNow() {
    hide(false);
    syncStatus.requested = "send";
    router.go("/sincronizacao");
  }

  function goSync() {
    hide(false);
    router.go("/sincronizacao");
  }

  function switchLedger() {
    // Focus first, so that a dialog opened by the guard returns the focus to the trigger.
    hide(true);
    onswitch();
  }

  // The menu never closes from focusout (see Menu.svelte: it crashes the WebView2 renderer): a press
  // outside closes it right there, and a press inside leaves it alone.
  $effect(() => {
    if (!open) return;
    const onPress = (event: PointerEvent) => {
      if (!root?.contains(event.target as Node)) hide(false);
    };
    const onAway = () => hide(false);
    window.addEventListener("pointerdown", onPress, true);
    window.addEventListener("resize", onAway);
    window.addEventListener("scroll", onAway, true);
    return () => {
      window.removeEventListener("pointerdown", onPress, true);
      window.removeEventListener("resize", onAway);
      window.removeEventListener("scroll", onAway, true);
    };
  });
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class={["root", rail && "rail"]} bind:this={root} onkeydown={onKey}>
  <button
    bind:this={button}
    type="button"
    class="trigger"
    aria-label={label}
    title={rail ? ledger.name : undefined}
    aria-haspopup="menu"
    aria-expanded={open}
    aria-controls={open ? menuId : undefined}
    onclick={() => (open ? hide(true) : void show())}
    onkeydown={onTriggerKey}
  >
    <span class="avatar" aria-hidden="true">
      {initial}
      {#if dot}<span class={["dot", `dot--${dot.tone}`]} data-testid="ledger-dot" data-tone={dot.tone}></span>{/if}
    </span>
    {#if !rail}
      <strong class="name">{ledger.name}</strong>
      <ChevronsUpDown class="fp-ico chev" aria-hidden="true" />
    {/if}
  </button>

  {#if open}
    <!-- The popover keeps the menu above any scroll container or stacking context of the sidebar. -->
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_interactive_supports_focus -->
    <div
      bind:this={popup}
      id={menuId}
      popover="manual"
      role="menu"
      aria-label={m.ledger_menu_aria({ name: ledger.name })}
      class="fp-popover fp-menu-pop menu"
      style:top={pos ? `${pos.top}px` : "0"}
      style:left={pos ? `${pos.left}px` : "0"}
      style:visibility={pos ? "visible" : "hidden"}
      onmousedown={(event) => event.preventDefault()}
    >
      {#if dot && chip && Icon}
        <div class={["note", `note--${dot.tone}`]} data-testid="ledger-menu-note">
          <Icon class="fp-ico note-icon" aria-hidden="true" />
          <div class="note-body">
            <div class="note-text">
              <span class="note-title">{canSend ? m.ledger_menu_unsent_title() : chip.label()}</span>
              <span class="note-hint">{canSend ? m.ledger_menu_unsent_text() : chip.hint()}</span>
            </div>
            {#if canSend}
              <button
                type="button"
                role="menuitem"
                tabindex="-1"
                class="fp-btn fp-btn--primary fp-btn--sm send"
                data-testid="ledger-send-now"
                onclick={sendNow}
              >
                {m.ledger_menu_send_now()}
              </button>
            {/if}
          </div>
        </div>
      {/if}
      <button type="button" role="menuitem" tabindex="-1" class="fp-option" onclick={goSync}>
        <Cloud class="fp-ico" aria-hidden="true" />
        {m.ledger_menu_sync()}
      </button>
      <hr class="fp-menu-sep" />
      <button type="button" role="menuitem" tabindex="-1" class="fp-option" onclick={switchLedger}>
        <ChevronsUpDown class="fp-ico" aria-hidden="true" />
        {m.ledger_menu_switch()}
      </button>
    </div>
  {/if}
</span>

<style>
  .root {
    display: flex;
    min-width: 0;
  }
  .root:not(.rail) {
    flex: 1 1 auto;
  }
  .trigger {
    display: flex;
    align-items: center;
    gap: 10px;
    flex: 1 1 auto;
    min-width: 0;
    height: 44px;
    padding: 0 10px 0 6px;
    border: 0;
    border-radius: var(--radius-lg);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .trigger:hover {
    background: var(--surface-hover);
  }
  .rail .trigger {
    flex: 0 0 auto;
    width: 44px;
    padding: 0;
    justify-content: center;
    background: transparent;
  }
  .avatar {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 30px;
    height: 30px;
    flex: 0 0 30px;
    border-radius: var(--radius-md);
    background: var(--accent);
    color: var(--on-accent);
    font-weight: 800;
    font-size: 0.875rem;
  }
  .dot {
    position: absolute;
    top: -3px;
    right: -3px;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .rail .dot {
    box-shadow: 0 0 0 2px var(--bg);
  }
  .dot--warning {
    background: var(--warning);
  }
  .dot--info {
    background: var(--info);
  }
  .dot--negative {
    background: var(--negative);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 0.875rem;
    font-weight: 700;
  }
  .trigger :global(.chev) {
    flex: 0 0 auto;
    color: var(--ink-muted);
  }
  .menu {
    width: 280px;
    box-sizing: border-box;
    padding: 8px;
  }
  .menu :global(.fp-option) {
    min-height: 36px;
    font-weight: 600;
    cursor: pointer;
  }
  .note {
    display: flex;
    gap: 10px;
    padding: 10px;
    border-radius: var(--radius-md);
    background: var(--warning-soft);
    color: var(--warning);
  }
  .note--info {
    background: var(--info-soft);
    color: var(--info);
  }
  .note--negative {
    background: var(--negative-soft);
    color: var(--negative);
  }
  .note :global(.note-icon) {
    flex: 0 0 18px;
    width: 18px;
    height: 18px;
    margin-top: 1px;
  }
  .note-body {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .note-text {
    display: flex;
    flex-direction: column;
  }
  .note-title {
    font-size: 0.8125rem;
    font-weight: 700;
  }
  .note-hint {
    font-size: 0.75rem;
    font-weight: 600;
    color: var(--ink-muted);
  }
  .send {
    align-self: flex-start;
  }
</style>
