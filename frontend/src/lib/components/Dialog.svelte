<script lang="ts">
  import { tick, type Snippet } from "svelte";
  import X from "@lucide/svelte/icons/x";
  import { m } from "$lib/paraglide/messages";
  import { portal } from "$lib/portal";
  import Button from "./Button.svelte";
  import IconButton from "./IconButton.svelte";

  interface Props {
    open: boolean;
    title: string;
    description?: string;
    tone?: "default" | "danger";
    wide?: boolean;
    /** Wider still, for editors with several columns (the transaction details). */
    xwide?: boolean;
    /** The largest size, for a chart opened full width with its table below. */
    full?: boolean;
    /** Without it the dialog is informational and has a single close button. */
    confirmLabel?: string;
    cancelLabel?: string;
    /** Whether Esc and a click on the scrim cancel. Turn off for choices the user must make. */
    dismissible?: boolean;
    confirmDisabled?: boolean;
    /**
     * Runs on confirm. The dialog closes afterwards unless this returns (or resolves to) `false`,
     * so a failed action can keep the dialog open and show its error.
     */
    onconfirm?: () => void | boolean | Promise<void | boolean>;
    oncancel?: () => void;
    /** Runs before Esc, a click on the scrim or the cancel button closes the dialog. Return false to keep it open. */
    beforeCancel?: () => boolean;
    /** The dialog brings its own buttons (inside its content) instead of cancel and confirm. */
    hideActions?: boolean;
    footerNote?: Snippet;
    children?: Snippet;
  }

  let {
    open = $bindable(),
    title,
    description,
    tone = "default",
    wide = false,
    xwide = false,
    full = false,
    confirmLabel,
    cancelLabel,
    dismissible = true,
    confirmDisabled = false,
    onconfirm,
    oncancel,
    beforeCancel,
    hideActions = false,
    footerNote,
    children,
  }: Props = $props();

  const uid = $props.id();
  const titleId = `dialog-title-${uid}`;
  const descriptionId = `dialog-desc-${uid}`;

  let dialog = $state<HTMLElement>();

  const FOCUSABLE =
    'a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex]:not([tabindex="-1"])';

  // Focus moves into the dialog on open and returns to whoever opened it on close.
  $effect(() => {
    if (!open) return;
    const opener = document.activeElement as HTMLElement | null;
    tick().then(() => {
      const target =
        dialog?.querySelector<HTMLElement>("[data-autofocus]") ??
        dialog?.querySelector<HTMLElement>(".fp-dialog-actions button") ??
        dialog?.querySelector<HTMLElement>(FOCUSABLE);
      target?.focus();
    });
    return () => opener?.focus?.();
  });

  // If focus is lost (an element in the dialog was removed), Esc must still work.
  $effect(() => {
    if (!open) return;
    const onWindowKeydown = (event: KeyboardEvent) => {
      if (
        event.key === "Escape" &&
        dismissible &&
        !event.defaultPrevented &&
        document.activeElement === document.body
      ) {
        event.preventDefault();
        cancel();
      }
    };
    window.addEventListener("keydown", onWindowKeydown);
    return () => window.removeEventListener("keydown", onWindowKeydown);
  });

  function cancel() {
    if (beforeCancel && beforeCancel() === false) return;
    open = false;
    oncancel?.();
  }

  let busy = $state(false);

  async function confirm() {
    if (busy) return;
    busy = true;
    try {
      if ((await onconfirm?.()) !== false) open = false;
    } finally {
      busy = false;
    }
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key === "Escape" && dismissible) {
      event.stopPropagation();
      cancel();
      return;
    }
    // Enter in a text field confirms, like pressing the confirm button.
    if (event.key === "Enter" && confirmLabel && !confirmDisabled && event.target instanceof HTMLInputElement) {
      event.preventDefault();
      confirm();
      return;
    }
    if (event.key !== "Tab" || !dialog) return;
    const items = [...dialog.querySelectorAll<HTMLElement>(FOCUSABLE)];
    if (!items.length) return;
    const first = items[0];
    const last = items[items.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }

  function onScrimMousedown(event: MouseEvent) {
    if (dismissible && event.target === event.currentTarget) cancel();
  }
</script>

{#if open}
  <!-- Rendered in <body>, so a dialog opened from a table row or a menu inherits nothing from it. -->
  <div class="fp fp-scrim backdrop" role="presentation" onmousedown={onScrimMousedown} use:portal>
    <div
      bind:this={dialog}
      class={["fp-dialog", wide && "fp-dialog--wide", xwide && "fp-dialog--xwide", full && "fp-dialog--full"]}
      role="dialog"
      aria-modal="true"
      aria-labelledby={titleId}
      aria-describedby={description ? descriptionId : undefined}
      tabindex="-1"
      {onkeydown}
    >
      <div class="title-row">
        <h2 class="fp-dialog-title" id={titleId}>{title}</h2>
        {#if dismissible}
          <IconButton icon={X} size="sm" label={m.action_close()} shortcut="Esc" onclick={cancel} />
        {/if}
      </div>
      {#if description}<p class="fp-dialog-body" id={descriptionId}>{description}</p>{/if}
      {@render children?.()}
      <!-- A dialog that only shows something has no footer: × and Esc close it, and "Cancelar" would cancel nothing. -->
      {#if !hideActions && (confirmLabel || footerNote)}
        <div class="fp-dialog-actions">
          {#if footerNote}<div class="footer-note">{@render footerNote()}</div>{/if}
          {#if dismissible}
            <Button variant="quiet" onclick={cancel}>
              {cancelLabel ?? m.action_cancel()}
            </Button>
          {/if}
          {#if confirmLabel}
            <Button
              variant={tone === "danger" ? "danger" : "primary"}
              disabled={confirmDisabled || busy}
              onclick={confirm}>{confirmLabel}</Button
            >
          {/if}
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: var(--z-dialog);
  }
  .fp-dialog {
    max-height: 100%;
    overflow: auto;
  }
  .fp-dialog.fp-dialog--xwide {
    max-width: 760px;
  }
  .fp-dialog.fp-dialog--full {
    max-width: min(1180px, 100%);
  }
  /* On short windows the content scrolls and the buttons stay in reach at the foot of the dialog.
     The negative margins cancel the dialog padding, so nothing moves when it all fits. */
  .fp-dialog :global(.fp-dialog-actions) {
    position: sticky;
    /* sticky insets are measured inside the dialog padding */
    bottom: -22px;
    z-index: 2;
    margin: -6px -22px -22px;
    padding: 10px 22px 22px;
    background: var(--surface);
  }
  .footer-note {
    margin-right: auto;
    align-self: center;
    min-width: 0;
  }
  .title-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
</style>
