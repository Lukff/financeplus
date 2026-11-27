<script lang="ts">
  // `value` is an ISO day or "". Without `label` it renders the bare control and needs `ariaLabel`.
  import { tick } from "svelte";
  import CalendarDays from "@lucide/svelte/icons/calendar-days";
  import ChevronLeft from "@lucide/svelte/icons/chevron-left";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import { m } from "$lib/paraglide/messages";
  import { formatMonthLong } from "$lib/format";
  import {
    clampISO,
    displayDate,
    isCompleteDateText,
    monthGrid,
    parseDateText,
    shiftDays,
    shiftMonths,
    todayISO,
  } from "$lib/dateInput";
  import Field from "./Field.svelte";

  interface Props {
    value?: string;
    label?: string;
    ariaLabel?: string;
    hint?: string;
    error?: string;
    id?: string;
    min?: string;
    max?: string;
    /** Allows an empty value; otherwise clearing keeps the last date. */
    clearable?: boolean;
    size?: "sm" | "md";
    hideLabel?: boolean;
    autofocus?: boolean;
    onchange?: (iso: string) => void;
    testid?: string;
  }

  let {
    value = $bindable(""),
    label,
    ariaLabel,
    hint,
    error,
    id: idProp,
    min,
    max,
    clearable = false,
    size = "md",
    hideLabel = false,
    autofocus = false,
    onchange,
    testid,
  }: Props = $props();

  const uid = $props.id();
  const ownId = $derived(idProp ?? `date-${uid}`);
  let text = $state("");
  let invalid = $state(false);
  let open = $state(false);
  let shown = $state(""); // any day of the month the calendar shows
  let input = $state<HTMLInputElement>();
  let box = $state<HTMLDivElement>();
  let popup = $state<HTMLDivElement>();
  let pos = $state<{ top: number; left: number } | null>(null);

  $effect(() => {
    text = displayDate(value);
    invalid = false;
  });

  const weekdays = $derived(m.date_input_weekdays().split(","));
  const grid = $derived(shown ? monthGrid(shown) : []);
  const today = $derived(todayISO());
  const outOfRange = (iso: string) => (min ? iso < min : false) || (max ? iso > max : false);

  // Typed dates are not clamped, so the screen can report a reversed range instead of silently fixing it.
  function set(iso: string, clamp = true) {
    const next = iso && clamp ? clampISO(iso, min, max) : iso;
    invalid = false;
    text = displayDate(next);
    if (next === value) return;
    value = next;
    onchange?.(next);
  }

  function commit() {
    const parsed = parseDateText(text, todayISO());
    if (parsed === null) {
      invalid = true;
      return;
    }
    if (parsed === "" && !clearable) {
      text = displayDate(value);
      return;
    }
    set(parsed, false);
  }

  function onkeydown(event: KeyboardEvent) {
    const base = parseDateText(text, todayISO()) || value || todayISO();
    if (event.altKey && event.key === "ArrowDown") {
      event.preventDefault();
      show();
    } else if (event.key === "ArrowUp" || event.key === "ArrowDown") {
      event.preventDefault();
      set(shiftDays(base, event.key === "ArrowUp" ? 1 : -1));
    } else if (event.key === "PageUp" || event.key === "PageDown") {
      event.preventDefault();
      set(shiftMonths(base, event.key === "PageUp" ? 1 : -1));
    } else if (event.key === "h" || event.key === "H" || event.key === "t" || event.key === "T") {
      event.preventDefault();
      set(todayISO());
    } else if (event.key === "Enter") {
      commit();
    }
  }

  async function show() {
    if (open) return;
    shown = value || clampISO(todayISO(), min, max);
    pos = null;
    open = true;
    await tick();
    if (!popup || !box) return;
    popup.showPopover();
    const r = box.getBoundingClientRect();
    const p = popup.getBoundingClientRect();
    const below = r.bottom + 4 + p.height <= window.innerHeight - 8;
    pos = {
      top: below ? r.bottom + 4 : Math.max(8, r.top - 4 - p.height),
      left: Math.min(Math.max(8, r.left), Math.max(8, window.innerWidth - p.width - 8)),
    };
    await tick();
    popup.querySelector<HTMLButtonElement>('[aria-pressed="true"], .is-today')?.focus();
  }

  function hide(refocus: boolean) {
    if (!open) return;
    open = false;
    pos = null;
    if (refocus) input?.focus();
  }

  function pick(iso: string) {
    set(iso);
    hide(true);
  }

  function onCalendarKey(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      hide(true);
      return;
    }
    const target = event.target as HTMLElement;
    const day = target.dataset.day;
    if (!day) return;
    const step = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }[event.key];
    if (step === undefined) return;
    event.preventDefault();
    const next = shiftDays(day, step);
    shown = next;
    tick().then(() => popup?.querySelector<HTMLButtonElement>(`[data-day="${next}"]`)?.focus());
  }

  function onFocusOut(event: FocusEvent) {
    const to = event.relatedTarget as Node | null;
    if (to && (box?.contains(to) || popup?.contains(to))) return;
    hide(false);
  }
</script>

{#snippet control(controlId: string, describedBy: string | undefined)}
  <div
    class={["fp-control", size === "sm" && "fp-control--sm", (error || invalid) && "fp-control--error", "date"]}
    bind:this={box}
    data-testid={testid}
  >
    <input
      bind:this={input}
      id={controlId}
      class="fp-input fp-tnum"
      inputmode="numeric"
      autocomplete="off"
      placeholder={m.date_input_placeholder()}
      aria-label={label ? undefined : ariaLabel}
      aria-invalid={error || invalid ? true : undefined}
      aria-describedby={describedBy}
      data-autofocus={autofocus ? "" : undefined}
      bind:value={text}
      oninput={() => {
        if (isCompleteDateText(text)) {
          const parsed = parseDateText(text, todayISO());
          if (parsed) set(parsed, false);
        }
      }}
      {onkeydown}
      onblur={(e) => {
        if (!popup?.contains(e.relatedTarget as Node | null)) commit();
      }}
    />
    <button
      type="button"
      class="fp-iconbtn fp-iconbtn--sm open"
      aria-label={m.date_input_open()}
      aria-haspopup="dialog"
      aria-expanded={open}
      onclick={() => (open ? hide(true) : show())}
    >
      <CalendarDays class="fp-ico" aria-hidden="true" />
    </button>
  </div>
  {#if open}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_interactive_supports_focus -->
    <div
      bind:this={popup}
      popover="manual"
      role="dialog"
      aria-label={label ?? ariaLabel}
      class="fp-popover cal-pop"
      style:top={pos ? `${pos.top}px` : "0"}
      style:left={pos ? `${pos.left}px` : "0"}
      style:visibility={pos ? "visible" : "hidden"}
      onkeydown={onCalendarKey}
      onfocusout={onFocusOut}
    >
      <div class="cal-head">
        <strong class="text-body-strong">{formatMonthLong(shown)}</strong>
        <span class="fp-row nav">
          <button
            type="button"
            class="fp-iconbtn fp-iconbtn--sm"
            aria-label={m.date_input_prev()}
            onclick={() => (shown = shiftMonths(shown, -1))}
          >
            <ChevronLeft class="fp-ico" aria-hidden="true" />
          </button>
          <button
            type="button"
            class="fp-iconbtn fp-iconbtn--sm"
            aria-label={m.date_input_next()}
            onclick={() => (shown = shiftMonths(shown, 1))}
          >
            <ChevronRight class="fp-ico" aria-hidden="true" />
          </button>
        </span>
      </div>
      <div class="fp-cal">
        {#each weekdays as w, i (i)}<span aria-hidden="true">{w}</span>{/each}
        {#each grid as d (d.iso)}
          <button
            type="button"
            data-day={d.iso}
            class={[d.out && "is-out", d.iso === today && "is-today"]}
            aria-pressed={d.iso === value}
            aria-label={m.date_input_day({ day: String(d.day), month: formatMonthLong(d.iso) })}
            disabled={outOfRange(d.iso)}
            tabindex={d.iso === (value || today) ? 0 : -1}
            onclick={() => pick(d.iso)}>{d.day}</button
          >
        {/each}
      </div>
    </div>
  {/if}
{/snippet}

{#if label}
  <Field
    {label}
    hint={invalid ? undefined : hint}
    error={error ?? (invalid ? m.date_input_invalid() : undefined)}
    id={ownId}
    {hideLabel}
  >
    {#snippet children(c)}{@render control(c.id, c.describedBy)}{/snippet}
  </Field>
{:else}
  {@render control(ownId, invalid ? `${ownId}-msg` : undefined)}
  {#if invalid}<span class="fp-hint fp-hint--error" id="{ownId}-msg">{m.date_input_invalid()}</span>{/if}
{/if}

<style>
  .date {
    padding-right: var(--space-1);
  }
  .date .open {
    flex: none;
  }
  .cal-pop {
    position: fixed;
    margin: 0;
    inset: auto;
  }
  .cal-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: var(--space-1) var(--space-1) 0 var(--space-2);
  }
  .nav {
    gap: var(--space-0-5);
  }
  .fp-cal button:disabled {
    opacity: 0.35;
    cursor: default;
  }
</style>
