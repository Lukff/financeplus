<script lang="ts">
  import { untrack } from "svelte";
  import Check from "@lucide/svelte/icons/check";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { TagService } from "$bindings";
  import type { TagNode } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { COLOR_SLOTS, findTag, flattenTags, slotColor, subtreeIds } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import Select from "$lib/components/Select.svelte";
  import TextField from "$lib/components/TextField.svelte";

  interface Props {
    open: boolean;
    /** Set to edit this tag; otherwise a tag is created. */
    tag?: TagNode | null;
    /** Create mode: the parent of the new tag (0 = top level). */
    parentId?: number;
    /** Edit mode: the user asked to delete the tag. */
    ondelete?: (tag: TagNode) => void;
  }

  let { open = $bindable(), tag = null, parentId = 0, ondelete }: Props = $props();

  let name = $state("");
  let parent = $state(0);
  let color = $state(0);
  let colorTouched = $state(false);
  let hidden = $state(false);
  let nameError = $state("");
  let formError = $state("");

  const topLevel = $derived(parent === 0);
  const parentTag = $derived(!tag && parentId ? findTag(tagState.tree, parentId) : undefined);

  // Where an existing tag can move: anywhere except under itself. Moving it into another tree is
  // refused by the core while a split would end up with two tags of that tree.
  const parentOptions = $derived.by(() => {
    if (!tag) return [];
    const blocked = new Set(subtreeIds(tag));
    return [
      { value: 0, label: m.tags_tag_no_parent() },
      ...flattenTags(tagState.tree)
        .filter((f) => !blocked.has(f.tag.id))
        .map((f) => ({ value: f.tag.id, label: `${"  ".repeat(f.depth)}${f.tag.name}` })),
    ];
  });

  $effect(() => {
    if (!open) return;
    untrack(() => {
      name = tag?.name ?? "";
      parent = tag ? tag.parentId : parentId;
      color = tag?.ownColorSlot ?? 0;
      colorTouched = false;
      hidden = tag?.hidden ?? false;
      nameError = formError = "";
    });
  });

  const title = $derived(tag ? m.tags_tag_edit_title() : parentTag ? m.tags_tag_new_in({ parent: parentTag.name }) : m.tags_tag_new_title());

  function showError(error: unknown) {
    const code = payloadOf(error)?.code ?? "";
    if (code === "tag_name_empty" || code === "tag_name_taken") nameError = errorMessage(error);
    else formError = errorMessage(error);
  }

  async function save(): Promise<boolean> {
    nameError = formError = "";
    const clean = name.trim();
    if (!clean) {
      nameError = errorMessage({ code: "tag_name_empty" });
      return false;
    }
    try {
      if (tag) {
        if (clean !== tag.name) await TagService.RenameTag(tag.id, clean);
        if (parent !== tag.parentId) await TagService.MoveTag(tag.id, parent);
        if (topLevel && colorTouched) await TagService.SetTagColor(tag.id, color);
        if (hidden !== tag.hidden) await TagService.SetTagHidden(tag.id, hidden);
      } else {
        await TagService.CreateTag({ parentId, name: clean, colorSlot: parentId === 0 ? color : 0 });
      }
      return true;
    } catch (error) {
      showError(error);
      return false;
    } finally {
      // Even a half-applied edit changed something the screen must show.
      await tagState.refresh().catch(() => {});
    }
  }

  function pickColor(slot: number) {
    color = slot;
    colorTouched = true;
  }

  const colorNone = $derived(tag ? m.tags_color_none() : m.tags_color_auto());
</script>

<Dialog
  bind:open
  {title}
  confirmLabel={tag ? m.tags_tag_save() : m.tags_tag_create()}
  onconfirm={save}
>
  <div class="form">
    <TextField label={m.tags_tag_name()} bind:value={name} error={nameError} autocomplete="off" data-autofocus maxlength={80} />

    {#if tag}
      <Select label={m.tags_tag_parent()} options={parentOptions} bind:value={parent} />
    {/if}

    {#if topLevel}
      <div class="fp-field">
        <span class="fp-label" id="tag-color-label">{m.tags_tag_color()}</span>
        <div class="swatches" role="radiogroup" aria-labelledby="tag-color-label">
          <button
            type="button"
            role="radio"
            aria-checked={color === 0}
            aria-label={colorNone}
            title={colorNone}
            class="swatch none"
            onclick={() => pickColor(0)}
          >
            {#if color === 0}<Check class="fp-ico fp-ico--sm" aria-hidden="true" />{/if}
          </button>
          {#each COLOR_SLOTS as slot (slot)}
            <button
              type="button"
              role="radio"
              aria-checked={color === slot}
              aria-label={m.tags_color_n({ n: String(slot) })}
              title={m.tags_color_n({ n: String(slot) })}
              class="swatch"
              style:background={slotColor(slot)}
              onclick={() => pickColor(slot)}
            >
              {#if color === slot}<Check class="fp-ico fp-ico--sm" aria-hidden="true" />{/if}
            </button>
          {/each}
        </div>
        <span class="fp-hint">{m.tags_tag_color_hint()}</span>
      </div>
    {/if}

    {#if tag}
      <label class="fp-check"><input type="checkbox" bind:checked={hidden} />{m.tags_tag_hidden()}</label>
      <span class="fp-hint">{m.tags_tag_hidden_hint()}</span>
    {/if}

    {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}

    {#if tag && ondelete}
      <div>
        <Button
          variant="danger"
          icon={Trash2}
          onclick={() => {
            open = false;
            ondelete(tag);
          }}>{m.tags_tag_delete()}</Button
        >
      </div>
    {/if}
  </div>
</Dialog>

<style>
  .form {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .swatches {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .swatch {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 2px solid transparent;
    border-radius: 50%;
    color: #fff;
    cursor: pointer;
  }
  .swatch.none {
    background: var(--surface);
    border: 1.5px dashed var(--line-strong);
    color: var(--ink-muted);
  }
  .swatch[aria-checked="true"] {
    box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--ink);
  }
  .swatch:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 3px;
  }
</style>
