<script lang="ts">
  import { tick, type Snippet } from "svelte";
  import { m } from "$lib/paraglide/messages";
  import Button from "./Button.svelte";

  interface Props {
    open: boolean;
    /** The question, naming the object: "Excluir o livro “Testes”?". */
    title: string;
    /** The consequence and the way out. */
    description?: string;
    tone?: "default" | "danger";
    wide?: boolean;
    /** Without it the dialog is informational and has a single close button. */
    confirmLabel?: string;
    cancelLabel?: string;
    /** Whether Esc and a click on the scrim cancel. Turn off for choices the user must make. */
    dismissible?: boolean;
    onconfirm?: () => void;
    oncancel?: () => void;
    children?: Snippet;
  }

  let {
    open = $bindable(),
    title,
    description,
    tone = "default",
    wide = false,
    confirmLabel,
    cancelLabel,
    dismissible = true,
    onconfirm,
    oncancel,
    children,
  }: Props = $props();

  const uid = $props.id();
  const titleId = `dialog-title-${uid}`;
  const descriptionId = `dialog-desc-${uid}`;

  let dialog = $state<HTMLElement>();

  const FOCUSABLE = 'a[href], button:not([disabled]), input:not([disabled]), select, textarea, [tabindex]:not([tabindex="-1"])';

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

  function cancel() {
    open = false;
    oncancel?.();
  }

  function confirm() {
    open = false;
    onconfirm?.();
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key === "Escape" && dismissible) {
      event.stopPropagation();
      cancel();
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
  <div class="fp-scrim backdrop" role="presentation" onmousedown={onScrimMousedown}>
    <div
      bind:this={dialog}
      class={["fp-dialog", wide && "fp-dialog--wide"]}
      role="dialog"
      aria-modal="true"
      aria-labelledby={titleId}
      aria-describedby={description ? descriptionId : undefined}
      tabindex="-1"
      {onkeydown}
    >
      <h2 class="fp-dialog-title" id={titleId}>{title}</h2>
      {#if description}<p class="fp-dialog-body" id={descriptionId}>{description}</p>{/if}
      {@render children?.()}
      <div class="fp-dialog-actions">
        <Button variant={confirmLabel ? "quiet" : "secondary"} onclick={cancel}>
          {cancelLabel ?? (confirmLabel ? m.action_cancel() : m.action_close())}
        </Button>
        {#if confirmLabel}
          <Button variant={tone === "danger" ? "danger" : "primary"} onclick={confirm}>{confirmLabel}</Button>
        {/if}
      </div>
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
</style>
