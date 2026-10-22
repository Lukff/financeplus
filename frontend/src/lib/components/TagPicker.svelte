<script lang="ts">
  import { tick } from "svelte";
  import Check from "@lucide/svelte/icons/check";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import Plus from "@lucide/svelte/icons/plus";
  import Search from "@lucide/svelte/icons/search";
  import { TagService } from "$bindings";
  import type { TagGroupNode } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { addToSelection, findTag, groupLabel, hasTopLevelNamed, highlight, pickerRows, slotColor } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import TagChip from "./TagChip.svelte";

  interface Props {
    label: string;
    /** The groups whose tags can be picked, in the order they are listed. */
    groups: readonly TagGroupNode[];
    /** Ids of the picked tags. A single picker holds at most one. */
    selected?: number[];
    multiple?: boolean;
    /** Shown on the opener while nothing is picked. */
    placeholder: string;
    /** Shown in the list when there is nothing to pick or create. */
    emptyText?: string;
    /** Lets the user create a top-level tag from the search text. */
    allowCreate?: boolean;
    /**
     * With `allowCreate` and no group to create in (a ledger without custom groups yet), creating
     * a tag first creates a group with this name, so "other tags" can be created on the fly.
     */
    fallbackGroupName?: string;
    /** Group headings in the list. Defaults to showing them when there is more than one group. */
    groupHeads?: boolean;
    hint?: string;
    disabled?: boolean;
    /** Called after the selection changed by the user. */
    onchange?: (selected: number[]) => void;
  }

  let {
    label,
    groups,
    selected = $bindable([]),
    multiple = false,
    placeholder,
    emptyText = "",
    allowCreate = false,
    fallbackGroupName,
    groupHeads,
    hint,
    disabled = false,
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
  let root = $state<HTMLElement>();
  let trigger = $state<HTMLButtonElement>();
  let input = $state<HTMLInputElement>();
  let pop = $state<{ top?: number; bottom?: number; left: number; width: number }>({ left: 0, width: 280 });

  const rows = $derived(pickerRows(groups, query));
  const trimmed = $derived(query.trim());
  // Where a typed name can be created: any group without it, plus the fallback group when the
  // ledger has no custom group yet (a `null` group, created on first use).
  const creates = $derived<(TagGroupNode | null)[]>(
    !allowCreate || !trimmed
      ? []
      : [
          ...groups.filter((g) => !hasTopLevelNamed(g, trimmed)),
          ...(fallbackGroupName && !groups.some((g) => g.kind !== "category") ? [null] : []),
        ],
  );
  type Item = { kind: "tag"; id: number } | { kind: "create"; group: TagGroupNode | null };
  const items = $derived<Item[]>([
    ...rows.map((r): Item => ({ kind: "tag", id: r.tag.id })),
    ...creates.map((g): Item => ({ kind: "create", group: g })),
  ]);
  const chips = $derived(
    selected.flatMap((id) => {
      const hit = findTag(tagState.groups, id) ?? findTag(groups, id);
      return hit ? [hit.tag] : [];
    }),
  );
  const showGroupHeads = $derived(groupHeads ?? groups.length > 1);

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
    place();
    open = true;
    await tick();
    input?.focus({ preventScroll: true });
  }

  function hide(refocus = true) {
    if (!open) return;
    open = false;
    if (refocus) trigger?.focus();
  }

  function setSelected(next: number[]) {
    selected = next;
    onchange?.(next);
  }

  function pick(id: number) {
    if (multiple) {
      const adding = !selected.includes(id);
      setSelected(adding ? addToSelection(groups, selected, id) : selected.filter((s) => s !== id));
      query = "";
      // A group that holds only one tag (the categories) is done after one pick.
      if (adding && findTag(groups, id)?.group.exclusive) hide();
      else input?.focus({ preventScroll: true });
    } else {
      setSelected([id]);
      hide();
    }
  }

  async function create(group: TagGroupNode | null) {
    if (busy) return;
    busy = true;
    createError = "";
    try {
      const groupId = group ? group.id : await TagService.CreateGroup(fallbackGroupName ?? "", false);
      const id = await TagService.CreateTag({ groupId, parentId: 0, name: trimmed, colorSlot: 0 });
      await tagState.refresh();
      pick(id);
      query = "";
    } catch (error) {
      createError = errorMessage(error);
    } finally {
      busy = false;
    }
  }

  function choose(item: Item | undefined) {
    if (!item) return;
    if (item.kind === "tag") pick(item.id);
    else create(item.group);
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
      event.stopPropagation(); // closes the list, not the dialog around it
      hide();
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
      <div class="fp-control fp-control--sm">
        <Search class="fp-ico" aria-hidden="true" />
        <input
          bind:this={input}
          bind:value={query}
          class="fp-input"
          type="text"
          role="combobox"
          aria-label={m.tag_picker_search()}
          aria-expanded="true"
          aria-controls={listId}
          aria-activedescendant={items.length ? optionId(active) : undefined}
          aria-autocomplete="list"
          autocomplete="off"
          placeholder={m.tag_picker_search_placeholder()}
          oninput={() => {
            active = 0;
            createError = "";
          }}
          {onkeydown}
        />
      </div>

      <div class="list" role="listbox" id={listId} aria-label={label} aria-multiselectable={multiple || undefined}>
        {#each items as item, i (item.kind === "tag" ? `t${item.id}` : `c${item.group?.id ?? 0}`)}
          {#if item.kind === "tag"}
            {@const row = rows[i]}
            {#if showGroupHeads && (i === 0 || rows[i - 1].group.id !== row.group.id)}
              <div class="fp-listhead" role="presentation">{groupLabel(row.group, m.tags_category_group())}</div>
            {/if}
            {@const parts = highlight(row.tag.name, query)}
            {@const isSelected = selected.includes(row.tag.id)}
            <!-- svelte-ignore a11y_click_events_have_key_events -->
            <div
              id={optionId(i)}
              role="option"
              tabindex="-1"
              aria-selected={isSelected}
              class={["fp-option", i === active && "fp-option--active"]}
              style:padding-left="{10 + row.depth * 18}px"
              onmousedown={(event) => event.preventDefault()}
              onmousemove={() => (active = i)}
              onclick={() => choose(item)}
            >
              <span class="dot" style:background={slotColor(row.tag.colorSlot)} aria-hidden="true"></span>
              <span class="name">{parts.before}{#if parts.match}<mark>{parts.match}</mark>{/if}{parts.after}</span>
              {#if trimmed && row.tag.path !== row.tag.name}
                <span class="fp-option-end path">{row.tag.path.slice(0, row.tag.path.length - row.tag.name.length - 3)}</span>
              {:else if isSelected}
                <Check class="fp-ico fp-ico--sm fp-option-end" aria-hidden="true" />
              {/if}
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
              {#if !item.group && fallbackGroupName}
                {#if groups.length}
                  {m.tag_picker_create_in({ name: trimmed, group: fallbackGroupName })}
                {:else}
                  {m.tag_picker_create({ name: trimmed })}
                {/if}
              {:else if item.group && (groups.length > 1 || creates.length > 1)}
                {m.tag_picker_create_in({ name: trimmed, group: groupLabel(item.group, m.tags_category_group()) })}
              {:else}
                {m.tag_picker_create({ name: trimmed })}
              {/if}
            </div>
          {/if}
        {/each}
        {#if !items.length}
          <p class="fp-muted empty">{trimmed || !emptyText ? m.tag_picker_none() : emptyText}</p>
        {/if}
      </div>
      {#if createError}<p class="fp-hint fp-hint--error err" role="alert">{createError}</p>{/if}
      <div class="fp-listfoot"><span>{m.tag_picker_keys()}</span></div>
    </div>
  {/if}
</div>

<style>
  .box {
    height: auto;
    min-height: var(--size-control);
    flex-wrap: wrap;
    gap: 6px;
    padding: 4px 8px 4px 10px;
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
    height: 30px;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--ink-muted);
    font: inherit;
    font-size: 13.5px;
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
  .empty {
    margin: 0;
    padding: 10px;
    font-size: 12.5px;
  }
  .err {
    margin: 0;
    padding: 0 10px;
  }
</style>
