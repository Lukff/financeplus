<script lang="ts">
  import { onMount, tick, untrack } from "svelte";
  import Plus from "@lucide/svelte/icons/plus";
  import { PayeeService } from "$bindings";
  import type { PayeeItem } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { cleanPayeeName, foldName, offersCreate, MAX_PAYEE_NAME, type PayeeSelection } from "$lib/payees";
  import { highlight } from "$lib/tags";

  interface Props {
    label: string;
    /**
     * The chosen payee: an existing one (id > 0), a new name to create when the entry is saved
     * (id 0, only with allowCreate) or null.
     */
    value?: PayeeSelection;
    /** Lets the user type a name that does not exist yet: it is created when the entry is saved. */
    allowCreate?: boolean;
    placeholder?: string;
    hint?: string;
    disabled?: boolean;
    /** Takes the focus as the field appears, for one the user asked for with a button. */
    startFocused?: boolean;
    onchange?: (value: PayeeSelection) => void;
  }

  let {
    label,
    value = $bindable(null),
    allowCreate = false,
    placeholder,
    hint,
    disabled = false,
    startFocused = false,
    onchange,
  }: Props = $props();

  const uid = $props.id();
  const inputId = `payee-${uid}`;
  const listId = `payee-list-${uid}`;
  const optionId = (i: number) => `payee-opt-${uid}-${i}`;

  let text = $state(untrack(() => value?.name ?? ""));
  let open = $state(false);
  let active = $state(0);
  let results = $state.raw<PayeeItem[]>([]);
  let searchError = $state("");
  let root = $state<HTMLElement>();
  let box = $state<HTMLElement>();
  let pop = $state<{ top?: number; bottom?: number; left: number; width: number }>({ left: 0, width: 280 });

  // The last value this component set itself (compared by content, as a $state parent hands back a
  // proxy); anything else arriving through the prop (a form reset, an edit being loaded) replaces
  // the text.
  let emitted: PayeeSelection = untrack(() => value);
  $effect(() => {
    const incoming = value;
    untrack(() => {
      if (incoming?.id === emitted?.id && incoming?.name === emitted?.name) return;
      emitted = incoming;
      text = incoming?.name ?? "";
    });
  });

  const clean = $derived(cleanPayeeName(text));
  const creates = $derived(allowCreate && offersCreate(results, clean));
  const count = $derived(results.length + (creates ? 1 : 0));

  $effect(() => {
    if (active >= count) active = Math.max(0, count - 1);
  });

  function emit(next: PayeeSelection) {
    emitted = next;
    value = next;
    onchange?.(next);
  }

  let searchSeq = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  async function search(query: string) {
    const seq = ++searchSeq;
    try {
      const found = (await PayeeService.Search(query, 8)) ?? [];
      if (seq !== searchSeq) return;
      results = found;
      searchError = "";
    } catch (error) {
      if (seq === searchSeq) searchError = errorMessage(error);
    }
  }

  function place() {
    if (!box) return;
    const r = box.getBoundingClientRect();
    const width = Math.max(r.width, 240);
    const left = Math.max(8, Math.min(r.left, window.innerWidth - width - 8));
    if (window.innerHeight - r.bottom < 240 && r.top > window.innerHeight - r.bottom) {
      pop = { bottom: window.innerHeight - r.top + 4, left, width };
    } else {
      pop = { top: r.bottom + 4, left, width };
    }
  }

  function show() {
    if (disabled || open) return;
    place();
    open = true;
    active = 0;
    search(clean);
  }

  let input = $state<HTMLInputElement>();
  onMount(() => {
    if (startFocused) input?.focus({ preventScroll: true });
  });

  function hide() {
    open = false;
    clearTimeout(timer);
  }

  function oninput() {
    if (!open) show();
    active = 0;
    clearTimeout(timer);
    timer = setTimeout(() => search(clean), 120);
    if (!clean) emit(null);
    else if (value && foldName(value.name) === foldName(clean)) return;
    else emit(allowCreate ? { id: 0, name: clean } : null);
  }

  function pick(item: PayeeItem) {
    text = item.name;
    emit({ id: item.id, name: item.name });
    hide();
  }

  function useTyped() {
    emit({ id: 0, name: clean });
    hide();
  }

  function choose(index: number) {
    if (index < results.length) pick(results[index]);
    else if (creates) useTyped();
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!open) {
        show();
        return;
      }
      if (!count) return;
      active = (active + (event.key === "ArrowDown" ? 1 : -1) + count) % count;
      document.getElementById(optionId(active))?.scrollIntoView({ block: "nearest" });
    } else if (event.key === "Enter" && open && count) {
      event.preventDefault(); // choosing a line never submits the surrounding form
      choose(active);
    } else if (event.key === "Escape" && open) {
      event.preventDefault();
      event.stopPropagation(); // closes the list, not the dialog around it
      hide();
    } else if (event.key === "Tab") {
      hide();
    }
  }

  // Without create-on-the-fly only an existing payee counts: leaving the field with stray text
  // empties it, and with a pick shows the picked name again.
  async function onblur() {
    await tick();
    if (root?.contains(document.activeElement)) return;
    hide();
    if (!allowCreate) text = value?.name ?? "";
  }

  $effect(() => {
    if (!open) return;
    const outside = (event: MouseEvent) => {
      if (root && !root.contains(event.target as Node)) hide();
    };
    const anchor = box?.getBoundingClientRect();
    const scrolled = (event: Event) => {
      if (event.target instanceof Node && root?.contains(event.target)) return;
      const now = box?.getBoundingClientRect();
      if (anchor && now && Math.abs(now.top - anchor.top) < 1 && Math.abs(now.left - anchor.left) < 1) return;
      hide();
    };
    window.addEventListener("mousedown", outside);
    window.addEventListener("scroll", scrolled, true);
    window.addEventListener("resize", place);
    return () => {
      window.removeEventListener("mousedown", outside);
      window.removeEventListener("scroll", scrolled, true);
      window.removeEventListener("resize", place);
    };
  });
</script>

<div class="fp-field" bind:this={root}>
  <label class="fp-label" for={inputId}>{label}</label>
  <div class={["fp-control", disabled && "off"]} bind:this={box}>
    <input
      bind:this={input}
      id={inputId}
      class="fp-input"
      type="text"
      role="combobox"
      aria-expanded={open}
      aria-controls={open ? listId : undefined}
      aria-activedescendant={open && count ? optionId(active) : undefined}
      aria-autocomplete="list"
      autocomplete="off"
      maxlength={MAX_PAYEE_NAME}
      {placeholder}
      {disabled}
      bind:value={text}
      onfocus={show}
      onclick={show}
      {oninput}
      {onkeydown}
      {onblur}
    />
  </div>
  {#if hint}<span class="fp-hint">{hint}</span>{/if}

  {#if open}
    <div
      class="fp-popover pop"
      style:top={pop.top === undefined ? undefined : `${pop.top}px`}
      style:bottom={pop.bottom === undefined ? undefined : `${pop.bottom}px`}
      style:left="{pop.left}px"
      style:width="{pop.width}px"
    >
      <div class="list" role="listbox" id={listId} aria-label={label}>
        {#each results as item, i (item.id)}
          {@const parts = highlight(item.name, clean)}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div
            id={optionId(i)}
            role="option"
            tabindex="-1"
            aria-selected={value?.id === item.id}
            class={["fp-option", i === active && "fp-option--active"]}
            onmousedown={(event) => event.preventDefault()}
            onmousemove={() => (active = i)}
            onclick={() => pick(item)}
          >
            <span class="name"
              >{parts.before}{#if parts.match}<mark>{parts.match}</mark>{/if}{parts.after}</span
            >
          </div>
        {/each}
        {#if creates}
          {@const i = results.length}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <div
            id={optionId(i)}
            role="option"
            tabindex="-1"
            aria-selected="false"
            class={["fp-option", "fp-option--create", i === active && "fp-option--active"]}
            onmousedown={(event) => event.preventDefault()}
            onmousemove={() => (active = i)}
            onclick={useTyped}
          >
            <Plus class="fp-ico fp-ico--sm" aria-hidden="true" />
            {m.payee_picker_create({ name: clean })}
          </div>
        {/if}
        {#if !count}
          <p class="fp-muted empty">{clean ? m.payee_picker_none() : m.payee_picker_empty()}</p>
        {/if}
      </div>
      {#if searchError}<p class="fp-hint fp-hint--error err" role="alert">{searchError}</p>{/if}
      <div class="fp-listfoot"><span>{m.tag_picker_keys()}</span></div>
    </div>
  {/if}
</div>

<style>
  .off {
    opacity: 0.6;
  }
  .pop {
    position: fixed;
    z-index: var(--z-popover);
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .list {
    max-height: 240px;
    overflow: auto;
  }
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .empty {
    margin: 0;
    padding: 10px;
    font-size: 0.78125rem;
  }
  .err {
    margin: 0;
    padding: 0 10px;
  }
</style>
