<script lang="ts">
  import { onMount, tick } from "svelte";
  import Check from "@lucide/svelte/icons/check";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import Plus from "@lucide/svelte/icons/plus";
  import Search from "@lucide/svelte/icons/search";
  import { TagService } from "$bindings";
  import type { TagNode } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import {
    addToSelection,
    childNamed,
    creationSwap,
    findTag,
    flattenTags,
    hasTopLevelNamed,
    highlight,
    newPath,
    parseTypedPath,
    pickerRows,
    planPath,
    searchText,
    slotColor,
    swapInSelection,
    treeConflict,
  } from "$lib/tags";
  import type { PathPlan } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import Button from "./Button.svelte";
  import TagChip from "./TagChip.svelte";

  interface Props {
    label: string;
    /** The tag trees that can be picked from; defaults to every tag of the open ledger. */
    tags?: readonly TagNode[];
    /**
     * Ids of the picked tags. A single picker holds at most one. A multiple picker holds any
     * number, but never two tags of one tree: the second one is blocked with a hint.
     */
    selected?: number[];
    multiple?: boolean;
    /** Shown on the opener while nothing is picked. */
    placeholder: string;
    /** Shown in the list when there is nothing to pick or create. */
    emptyText?: string;
    /**
     * Lets the user create a tag from the search text: a top-level tag, a subtag inside a tag chosen
     * from the trees, or a path typed with ">" ("Casa > Mercado").
     */
    allowCreate?: boolean;
    hint?: string;
    /** Lets a multiple picker hold several tags of one tree (filters: "any of"); pickers that write tags to a split keep it off. */
    allowSameTree?: boolean;
    /** A multiple picker never holds more than this many tags; picking one more shows `maxText` instead. */
    max?: number;
    maxText?: string;
    disabled?: boolean;
    /** Opens the list as the picker appears, for one the user asked for with a button. */
    startOpen?: boolean;
    onchange?: (selected: number[]) => void;
  }

  let {
    label,
    tags,
    selected = $bindable([]),
    multiple = false,
    placeholder,
    emptyText = "",
    allowCreate = false,
    hint,
    allowSameTree = false,
    max,
    maxText = "",
    disabled = false,
    startOpen = false,
    onchange,
  }: Props = $props();

  const uid = $props.id();
  const labelId = `tagpicker-label-${uid}`;
  const listId = `tagpicker-list-${uid}`;
  const optionId = (i: number) => `tagpicker-opt-${uid}-${i}`;

  let open = $state(false);
  let query = $state("");
  let active = $state(0);
  let createError = $state("");
  let busy = $state(false);
  // Creating a tag inside a tree takes up to three steps in the same list: "list" (search and pick),
  // "parent" (choose the tag it goes inside) and "confirm" (only when it replaces a chosen tag).
  type Step = "list" | "parent" | "confirm";
  let step = $state<Step>("list");
  /** The name typed before choosing the parent, and the creation waiting for the confirmation. */
  let pendingName = $state("");
  let pending = $state<PathPlan | null>(null);
  let confirmFrom = $state<"list" | "parent">("list");
  let root = $state<HTMLElement>();
  let trigger = $state<HTMLButtonElement>();
  let input = $state<HTMLInputElement>();
  let pop = $state<{ top?: number; bottom?: number; left: number; width: number }>({ left: 0, width: 280 });

  const list = $derived(tags ?? tagState.tree);
  const rows = $derived(pickerRows(list, query));
  const trimmed = $derived(query.trim());
  const searchQuery = $derived(searchText(query));
  const typed = $derived(parseTypedPath(query));
  // What the "Criar" line of the list does. A typed path creates the names that do not exist yet,
  // each inside the previous one; a single name is a new top-level tag ("dentro de uma tag…" offers the rest).
  const createPlan = $derived.by<PathPlan | undefined>(() => {
    if (!allowCreate || step !== "list" || !trimmed) return undefined;
    if (typed.names.length >= 2) {
      if (!typed.complete) return undefined;
      const plan = planPath(list, typed.names);
      return plan.create.length ? plan : undefined;
    }
    return hasTopLevelNamed(list, trimmed) ? undefined : { parent: undefined, create: [trimmed], existing: undefined };
  });
  const canCreateIn = $derived(
    allowCreate &&
      step === "list" &&
      !!trimmed &&
      typed.names.length === 1 &&
      flattenTags(list).some((f) => !f.tag.hidden),
  );
  // The already picked tag that blocks a row (multiple pickers only), by tag id.
  const blockedBy = $derived(
    new Map(
      multiple
        ? rows.flatMap((r) => {
            const other =
              selected.includes(r.tag.id) || allowSameTree ? undefined : treeConflict(list, selected, r.tag.id);
            return other ? [[r.tag.id, other] as const] : [];
          })
        : [],
    ),
  );
  type Item = { kind: "tag" | "parent"; id: number } | { kind: "create"; plan: PathPlan } | { kind: "createIn" };
  const items = $derived<Item[]>(
    step === "confirm"
      ? []
      : step === "parent"
        ? rows.map((r): Item => ({ kind: "parent", id: r.tag.id }))
        : [
            ...rows.map((r): Item => ({ kind: "tag", id: r.tag.id })),
            ...(createPlan ? [{ kind: "create", plan: createPlan } as Item] : []),
            ...(canCreateIn ? [{ kind: "createIn" } as Item] : []),
          ],
  );
  const chips = $derived(selected.flatMap((id) => findTag(tagState.tree, id) ?? findTag(list, id) ?? []));
  let notice = $state("");

  // Keep the highlighted line inside the list after the items change.
  $effect(() => {
    if (active >= items.length) active = Math.max(0, items.length - 1);
  });

  function place() {
    if (!trigger) return;
    const r = trigger.closest(".box")?.getBoundingClientRect() ?? trigger.getBoundingClientRect();
    const width = Math.max(r.width, 280);
    const left = Math.max(8, Math.min(r.left, window.innerWidth - width - 8));
    if (window.innerHeight - r.bottom < 300 && r.top > window.innerHeight - r.bottom) {
      pop = { bottom: window.innerHeight - r.top + 4, left, width };
    } else {
      pop = { top: r.bottom + 4, left, width };
    }
  }

  async function show() {
    if (disabled) return;
    query = "";
    active = 0;
    createError = "";
    notice = "";
    step = "list";
    pending = null;
    place();
    open = true;
    await tick();
    input?.focus({ preventScroll: true });
  }

  onMount(() => {
    if (startOpen) show();
  });

  function hide(refocus = true) {
    if (!open) return;
    open = false;
    step = "list";
    pending = null;
    if (refocus) trigger?.focus();
  }

  function setSelected(next: number[]) {
    selected = next;
    onchange?.(next);
  }

  function pick(id: number) {
    if (multiple) {
      const adding = !selected.includes(id);
      const blocker = adding && !allowSameTree ? treeConflict(list, selected, id) : undefined;
      if (blocker) {
        notice = m.tag_picker_same_tree({ tag: blocker.path });
        return;
      }
      if (adding && max !== undefined && selected.length >= max) {
        notice = maxText;
        return;
      }
      notice = "";
      // Same-tree pickers (filters) keep every tag; addToSelection would refuse the second of a tree.
      setSelected(
        adding
          ? allowSameTree
            ? [...selected, id]
            : addToSelection(list, selected, id)
          : selected.filter((s) => s !== id),
      );
      query = "";
      input?.focus({ preventScroll: true });
    } else {
      setSelected([id]);
      hide();
    }
  }

  /** Creates the plan's tags (each inside the previous one) and selects the last, replacing a chosen tag of its tree. */
  async function runCreate(plan: PathPlan) {
    if (busy) return;
    busy = true;
    createError = "";
    const swap = multiple ? creationSwap(list, selected, plan.parent) : undefined;
    let parentId = plan.parent?.id ?? 0;
    let created = 0;
    try {
      for (const name of plan.create) {
        parentId = await TagService.CreateTag({ parentId, name, colorSlot: 0 });
        created++;
      }
    } catch (error) {
      createError = errorMessage(error);
    }
    try {
      if (created) await tagState.refresh();
    } catch (error) {
      createError = errorMessage(error);
    }
    busy = false;
    if (created < plan.create.length) {
      // Nothing is selected after a partial failure; the tags that were made are in the list already.
      if (step === "confirm") step = confirmFrom;
      await tick();
      input?.focus({ preventScroll: true });
      return;
    }
    const made = findTag(tagState.tree, parentId);
    const next = multiple ? swapInSelection(tagState.tree, selected, parentId) : [parentId];
    notice = swap && made ? m.tag_picker_swapped({ old: swap.old.path, tag: made.path }) : "";
    setSelected(next);
    step = "list";
    pending = null;
    query = "";
    active = 0;
    if (!multiple) {
      hide();
      return;
    }
    await tick();
    input?.focus({ preventScroll: true });
  }

  /** Asks for the confirmation when the new tag replaces a chosen one; otherwise creates it right away. */
  function requestCreate(plan: PathPlan, from: "list" | "parent") {
    if (multiple && creationSwap(list, selected, plan.parent)) {
      pending = plan;
      confirmFrom = from;
      step = "confirm";
      tick().then(() => root?.querySelector<HTMLElement>("[data-confirm-button]")?.focus({ preventScroll: true }));
    } else {
      runCreate(plan);
    }
  }

  async function startParentStep() {
    pendingName = trimmed;
    step = "parent";
    query = "";
    active = 0;
    createError = "";
    notice = "";
    await tick();
    input?.focus({ preventScroll: true });
  }

  async function backTo(target: Step) {
    createError = "";
    notice = "";
    if (target === "list" && step === "parent") query = pendingName;
    step = target;
    active = 0;
    await tick();
    input?.focus({ preventScroll: true });
  }

  function chooseParent(id: number) {
    const parent = findTag(list, id);
    if (!parent) return;
    if (childNamed(list, parent, pendingName)) {
      notice = m.tag_picker_parent_taken_hint({ name: pendingName, parent: parent.path });
      return;
    }
    notice = "";
    requestCreate({ parent, create: [pendingName], existing: undefined }, "parent");
  }

  function choose(item: Item | undefined) {
    if (!item) return;
    if (item.kind === "tag") pick(item.id);
    else if (item.kind === "parent") chooseParent(item.id);
    else if (item.kind === "createIn") startParentStep();
    else if (item.kind === "create") requestCreate(item.plan, "list");
  }

  function remove(id: number) {
    setSelected(selected.filter((s) => s !== id));
  }

  function onkeydown(event: KeyboardEvent) {
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      if (!items.length) return;
      active = (active + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
      document.getElementById(optionId(active))?.scrollIntoView({ block: "nearest" });
    } else if (event.key === "Enter") {
      event.preventDefault(); // never submit the surrounding form
      choose(items[active]);
    } else if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation(); // closes the list (or goes one step back), not the dialog around it
      if (step === "parent") backTo("list");
      else hide();
    } else if (event.key === "Tab") {
      hide(false);
    }
  }

  // Outside clicks and any scroll outside the list close it (the list is placed from the opener's position).
  $effect(() => {
    if (!open) return;
    const outside = (event: MouseEvent) => {
      if (root && !root.contains(event.target as Node)) hide(false);
    };
    // A scroll that did not move the opener (a late scroll event from the layout settling, or from
    // focusing the search field) leaves the list where it belongs, so it stays open.
    const anchor = trigger?.getBoundingClientRect();
    const scrolled = (event: Event) => {
      if (event.target instanceof Node && root?.contains(event.target)) return;
      const now = trigger?.getBoundingClientRect();
      if (anchor && now && Math.abs(now.top - anchor.top) < 1 && Math.abs(now.left - anchor.left) < 1) return;
      hide(false);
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

  const swapText = $derived.by(() => {
    if (step !== "confirm" || !pending) return "";
    const swap = creationSwap(list, selected, pending.parent);
    if (!swap) return "";
    const tag = newPath(pending.parent, pending.create);
    return swap.moreSpecific
      ? m.tag_picker_swap_specific({ old: swap.old.path, tag })
      : m.tag_picker_swap_other({ old: swap.old.path, tag });
  });

  function onConfirmKeydown(event: KeyboardEvent) {
    if (event.key !== "Escape") return;
    event.preventDefault();
    event.stopPropagation();
    backTo(confirmFrom);
  }

  const openerText = $derived(chips.length ? (multiple ? m.tag_picker_add() : m.tag_picker_change()) : placeholder);
</script>

<div class="fp-field" bind:this={root}>
  <span class="fp-label" id={labelId}>{label}</span>
  <div class={["fp-control", "box", disabled && "off"]}>
    {#each chips as tag (tag.id)}
      <TagChip {tag} onremove={disabled ? undefined : () => remove(tag.id)} />
    {/each}
    <button
      type="button"
      class="opener"
      bind:this={trigger}
      aria-haspopup="listbox"
      aria-expanded={open}
      aria-controls={open ? listId : undefined}
      aria-labelledby={labelId}
      {disabled}
      onclick={() => (open ? hide() : show())}
    >
      <span class={["text", !chips.length && "placeholder"]}>{openerText}</span>
      <ChevronDown class="fp-ico fp-ico--sm" aria-hidden="true" />
    </button>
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
      {#if step === "confirm" && pending}
        <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
        <div
          class="confirm"
          role="group"
          aria-label={m.tag_picker_confirm_title()}
          data-testid="tag-picker-confirm"
          onkeydown={onConfirmKeydown}
        >
          <p class="line">{m.tag_picker_confirm_create({ tag: newPath(pending.parent, pending.create) })}</p>
          <p class="fp-hint swap" data-testid="tag-picker-swap">{swapText}</p>
          <div class="actions">
            <Button
              variant="primary"
              size="sm"
              data-confirm-button
              disabled={busy}
              onclick={() => pending && runCreate(pending)}
            >
              {m.tag_picker_confirm_swap()}
            </Button>
            <Button variant="quiet" size="sm" onclick={() => backTo(confirmFrom)}>{m.tag_picker_confirm_back()}</Button>
          </div>
        </div>
      {:else}
        {#if step === "parent"}
          <p class="fp-hint head" data-testid="tag-picker-parent-title">
            {m.tag_picker_parent_title({ name: pendingName })}
          </p>
        {/if}
        <div class="fp-control fp-control--sm">
          <Search class="fp-ico" aria-hidden="true" />
          <input
            bind:this={input}
            bind:value={query}
            class="fp-input"
            type="text"
            role="combobox"
            aria-label={step === "parent" ? m.tag_picker_parent_search() : m.tag_picker_search()}
            aria-expanded="true"
            aria-controls={listId}
            aria-activedescendant={items.length ? optionId(active) : undefined}
            aria-autocomplete="list"
            autocomplete="off"
            placeholder={m.tag_picker_search_placeholder()}
            oninput={() => {
              active = 0;
              createError = "";
              notice = "";
            }}
            {onkeydown}
          />
        </div>

        <div
          class="list"
          role="listbox"
          id={listId}
          aria-label={step === "parent" ? m.tag_picker_parent_search() : label}
          aria-multiselectable={multiple && step === "list" ? true : undefined}
        >
          {#each items as item, i (item.kind === "tag" || item.kind === "parent" ? `${item.kind}${item.id}` : item.kind)}
            {#if item.kind === "tag" || item.kind === "parent"}
              {@const row = rows[i]}
              {@const parts = highlight(row.tag.name, searchQuery)}
              {@const isSelected = item.kind === "tag" && selected.includes(row.tag.id)}
              {@const blocker = item.kind === "tag" ? blockedBy.get(row.tag.id) : undefined}
              {@const taken = item.kind === "parent" && !!childNamed(list, row.tag, pendingName)}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <div
                id={optionId(i)}
                role="option"
                tabindex="-1"
                aria-selected={isSelected}
                aria-disabled={blocker || taken ? "true" : undefined}
                class={["fp-option", i === active && "fp-option--active", (blocker || taken) && "blocked"]}
                style:padding-left="{10 + row.depth * 18}px"
                onmousedown={(event) => event.preventDefault()}
                onmousemove={() => (active = i)}
                onclick={() => choose(item)}
              >
                <span class="dot" style:background={slotColor(row.tag.colorSlot)} aria-hidden="true"></span>
                <span class="name"
                  >{parts.before}{#if parts.match}<mark>{parts.match}</mark>{/if}{parts.after}</span
                >
                {#if blocker}
                  <span class="fp-option-end path">{m.tag_picker_same_tree_end({ tag: blocker.name })}</span>
                {:else if taken}
                  <span class="fp-option-end path">{m.tag_picker_parent_taken({ name: pendingName })}</span>
                {:else if trimmed && row.tag.path !== row.tag.name}
                  <span class="fp-option-end path"
                    >{row.tag.path.slice(0, row.tag.path.length - row.tag.name.length - 3)}</span
                  >
                {:else if isSelected}
                  <Check class="fp-ico fp-ico--sm fp-option-end" aria-hidden="true" />
                {/if}
              </div>
            {:else if item.kind === "create"}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <div
                id={optionId(i)}
                role="option"
                tabindex="-1"
                aria-selected="false"
                class={["fp-option", "fp-option--create", i === active && "fp-option--active"]}
                onmousedown={(event) => event.preventDefault()}
                onmousemove={() => (active = i)}
                onclick={() => choose(item)}
              >
                <Plus class="fp-ico fp-ico--sm" aria-hidden="true" />
                <span class="name">{m.tag_picker_create({ name: newPath(item.plan.parent, item.plan.create) })}</span>
                <span class="fp-option-end path">
                  {item.plan.create.length > 1
                    ? m.tag_picker_create_end_many({ count: item.plan.create.length })
                    : item.plan.parent
                      ? m.tag_picker_create_end_inside({ parent: item.plan.parent.path })
                      : m.tag_picker_create_end_main()}
                </span>
              </div>
            {:else}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <div
                id={optionId(i)}
                role="option"
                tabindex="-1"
                aria-selected="false"
                class={["fp-option", "fp-option--create", i === active && "fp-option--active"]}
                onmousedown={(event) => event.preventDefault()}
                onmousemove={() => (active = i)}
                onclick={() => choose(item)}
              >
                <Plus class="fp-ico fp-ico--sm" aria-hidden="true" />
                <span class="name">{m.tag_picker_create_in()}</span>
                <span class="fp-option-end path">“{trimmed}”</span>
              </div>
            {/if}
          {/each}
          {#if !items.length}
            <p class="fp-muted empty">{trimmed || !emptyText ? m.tag_picker_none() : emptyText}</p>
          {/if}
        </div>
      {/if}
      {#if notice}<p class="fp-hint notice" role="status" data-testid="tag-picker-notice">{notice}</p>{/if}
      {#if createError}<p class="fp-hint fp-hint--error err" role="alert">{createError}</p>{/if}
      <div class="fp-listfoot">
        <span
          >{step === "confirm"
            ? m.tag_picker_keys_confirm()
            : step === "parent"
              ? m.tag_picker_keys_parent()
              : m.tag_picker_keys()}</span
        >
      </div>
    </div>
  {/if}
</div>

<style>
  .box {
    height: auto;
    min-height: var(--size-control);
    flex-wrap: wrap;
    gap: 6px;
    padding: 2px 8px 2px 10px;
  }
  .box.off {
    opacity: 0.6;
  }
  .opener {
    flex: 1;
    min-width: 96px;
    display: inline-flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    height: 28px;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--ink-muted);
    font: inherit;
    font-size: 0.84375rem;
    font-weight: 600;
    cursor: pointer;
  }
  .opener:disabled {
    cursor: default;
  }
  .opener .placeholder {
    font-weight: 500;
  }
  .opener:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: var(--radius-sm);
  }
  .pop {
    position: fixed;
    z-index: var(--z-popover);
    display: flex;
    flex-direction: column;
    gap: 4px;
  }
  .list {
    max-height: 260px;
    overflow: auto;
  }
  .dot {
    width: 9px;
    height: 9px;
    flex: 0 0 9px;
    border-radius: 50%;
  }
  .name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .path {
    max-width: 45%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .blocked {
    color: var(--ink-muted);
  }
  .blocked .name,
  .blocked .dot {
    opacity: 0.55;
  }
  .notice {
    margin: 0;
    padding: 0 10px;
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
  .head {
    margin: 0;
    padding: 6px 10px 0;
    font-weight: 600;
  }
  .confirm {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px;
  }
  .confirm .line {
    margin: 0;
    font-weight: 600;
  }
  .confirm .swap {
    margin: 0;
  }
  .confirm .actions {
    display: flex;
    gap: 8px;
  }
</style>
