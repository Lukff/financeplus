<script lang="ts">
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Tag from "@lucide/svelte/icons/tag";
  import { TagService } from "$bindings";
  import type { TagGroupNode, TagNode } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { m } from "$lib/paraglide/messages";
  import { groupLabel } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagDialog from "./TagDialog.svelte";
  import TagGroupDialog from "./TagGroupDialog.svelte";

  let loadError = $state("");
  /** Per group: the last problem toggling "only one tag per entry" (shown next to the switch). */
  let exclusiveError = $state<Record<number, string>>({});

  // Usage counts change when an entry is saved from the quick entry dialog while this screen is open.
  $effect(() => {
    void quickEntry.saved;
    tagState.refresh().then(
      () => (loadError = ""),
      (error) => (loadError = errorMessage(error)),
    );
  });

  const label = (g: TagGroupNode) => groupLabel(g, m.tags_category_group());
  const usageText = (n: number) => (n === 1 ? m.tags_usage_one() : m.tags_usage({ count: String(n) }));

  // Dialogs
  let groupOpen = $state(false);
  let groupTarget = $state<TagGroupNode | null>(null);
  let tagOpen = $state(false);
  let tagGroup = $state<TagGroupNode | null>(null);
  let tagTarget = $state<TagNode | null>(null);
  let tagParent = $state(0);
  let deleteTagOpen = $state(false);
  let deleteTagTarget = $state<TagNode | null>(null);
  let deleteGroupOpen = $state(false);
  let deleteGroupTarget = $state<TagGroupNode | null>(null);

  function newGroup() {
    groupTarget = null;
    groupOpen = true;
  }
  function editGroup(group: TagGroupNode) {
    groupTarget = group;
    groupOpen = true;
  }
  function newTag(group: TagGroupNode, parentId = 0) {
    tagGroup = group;
    tagTarget = null;
    tagParent = parentId;
    tagOpen = true;
  }
  function editTag(group: TagGroupNode, tag: TagNode) {
    tagGroup = group;
    tagTarget = tag;
    tagOpen = true;
  }

  async function setExclusive(group: TagGroupNode, exclusive: boolean, box: HTMLInputElement) {
    exclusiveError = { ...exclusiveError, [group.id]: "" };
    try {
      await TagService.SetGroupExclusive(group.id, exclusive);
    } catch (error) {
      exclusiveError = { ...exclusiveError, [group.id]: errorMessage(error) };
    }
    await tagState.refresh().catch(() => {});
    box.checked = tagState.groups.find((g) => g.id === group.id)?.exclusive ?? group.exclusive; // back to the truth
  }

  async function confirmDeleteTag(): Promise<boolean> {
    const tag = deleteTagTarget;
    if (!tag) return false;
    try {
      await TagService.DeleteTag(tag.id, tag.usage > 0);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      await tagState.refresh().catch(() => {});
      return false;
    }
    await tagState.refresh().catch(() => {});
    toasts.push({ title: m.tags_deleted({ name: tag.name }), tone: "success" });
    return true;
  }

  async function confirmDeleteGroup(): Promise<boolean> {
    const group = deleteGroupTarget;
    if (!group) return false;
    try {
      await TagService.DeleteGroup(group.id);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      return false;
    }
    await tagState.refresh().catch(() => {});
    toasts.push({ title: m.tags_group_deleted({ name: label(group) }), tone: "success" });
    return true;
  }

  const hasChildren = (tag: TagNode | null) => (tag?.children?.length ?? 0) > 0;
  const deleteCategory = $derived(tagGroup?.kind === "category" && deleteTagTarget !== null);
</script>

{#snippet node(group: TagGroupNode, tag: TagNode, depth: number)}
  <li>
    <div class={["trow", tag.hidden && "dim"]} style:padding-left="{6 + depth * 22}px">
      <TagChip {tag} showParent={false} />
      {#if tag.hidden}<span class="fp-badge">{m.tags_hidden_badge()}</span>{/if}
      <span class="fp-muted usage" title={m.tags_usage_title()}>{tag.totalUsage > 0 ? usageText(tag.totalUsage) : m.tags_usage_none()}</span>
      <span class="actions">
        <IconButton icon={Plus} size="sm" label={m.tags_new_subtag_aria({ name: tag.name })} onclick={() => newTag(group, tag.id)} />
        <IconButton icon={Pencil} size="sm" label={m.tags_edit_tag_aria({ name: tag.name })} onclick={() => editTag(group, tag)} />
      </span>
    </div>
    {#if tag.children?.length}
      <ul class="tree">
        {#each tag.children as child (child.id)}
          {@render node(group, child, depth + 1)}
        {/each}
      </ul>
    {/if}
  </li>
{/snippet}

<section class="screen">
  <header>
    <h1 class="text-title-2">{m.tags_title()}</h1>
    <Button variant="primary" icon={Plus} onclick={newGroup}>{m.tags_new_group()}</Button>
  </header>
  <p class="fp-muted intro">{m.tags_intro()}</p>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if tagState.loaded}
    <div class="groups">
      {#each tagState.groups as group (group.id)}
        {@const headId = `tag-group-${group.id}`}
        <section class="fp-card" aria-labelledby={headId}>
          <div class="ghead">
            <h2 class="text-title-3" id={headId}>{label(group)}</h2>
            <span class="fp-row gtools">
              <Button variant="quiet" icon={Plus} onclick={() => newTag(group)}>
                {m.tags_new_tag()}<span class="fp-sr"> {m.tags_in_group({ group: label(group) })}</span>
              </Button>
              <IconButton icon={Pencil} size="sm" label={m.tags_edit_group_aria({ name: label(group) })} onclick={() => editGroup(group)} />
            </span>
          </div>

          <label class="exclusive">
            <input
              type="checkbox"
              class="fp-switch"
              role="switch"
              checked={group.exclusive}
              disabled={group.kind === "category"}
              aria-label={m.tags_exclusive_aria({ group: label(group) })}
              onchange={(event) => setExclusive(group, event.currentTarget.checked, event.currentTarget)}
            />
            {m.tags_exclusive()}
          </label>
          <span class="fp-hint hint">{group.kind === "category" ? m.tags_exclusive_category_hint() : m.tags_exclusive_hint()}</span>
          {#if exclusiveError[group.id]}
            <p class="fp-hint fp-hint--error" role="alert">{exclusiveError[group.id]}</p>
          {/if}

          {#if group.tags?.length}
            <ul class="tree root">
              {#each group.tags as tag (tag.id)}
                {@render node(group, tag, 0)}
              {/each}
            </ul>
          {:else}
            <p class="fp-muted empty">{m.tags_group_empty()}</p>
          {/if}
        </section>
      {/each}
    </div>
    {#if tagState.groups.length === 0}
      <div class="fp-card center">
        <EmptyState icon={Tag} title={m.tags_empty_title()} text={m.tags_empty_text()} />
      </div>
    {/if}
  {/if}
</section>

<TagGroupDialog
  bind:open={groupOpen}
  group={groupTarget}
  ondelete={(group) => {
    deleteGroupTarget = group;
    deleteGroupOpen = true;
  }}
/>
<TagDialog
  bind:open={tagOpen}
  group={tagGroup}
  tag={tagTarget}
  parentId={tagParent}
  ondelete={(tag) => {
    deleteTagTarget = tag;
    deleteTagOpen = true;
  }}
/>

{#if hasChildren(deleteTagTarget)}
  <!-- A tag with subtags cannot be deleted: an informational dialog explains the way out. -->
  <Dialog bind:open={deleteTagOpen} title={m.tags_delete_title({ name: deleteTagTarget?.name ?? "" })} description={m.tags_delete_children()} />
{:else}
  <Dialog
    bind:open={deleteTagOpen}
    tone="danger"
    title={m.tags_delete_title({ name: deleteTagTarget?.name ?? "" })}
    description={deleteTagTarget && deleteTagTarget.usage > 0
      ? `${m.tags_delete_used({ name: deleteTagTarget.name, usage: usageText(deleteTagTarget.usage) })}${deleteCategory ? ` ${m.tags_delete_used_category()}` : ""}`
      : m.tags_delete_unused()}
    confirmLabel={deleteTagTarget && deleteTagTarget.usage > 0
      ? m.tags_delete_confirm_used({ usage: usageText(deleteTagTarget.usage) })
      : m.tags_delete_confirm()}
    onconfirm={confirmDeleteTag}
  />
{/if}

<Dialog
  bind:open={deleteGroupOpen}
  tone="danger"
  title={m.tags_group_delete_title({ name: deleteGroupTarget ? label(deleteGroupTarget) : "" })}
  description={m.tags_group_delete_text()}
  confirmLabel={m.tags_group_delete()}
  onconfirm={confirmDeleteGroup}
/>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    flex-wrap: wrap;
  }
  h1,
  h2 {
    margin: 0;
  }
  .intro {
    margin: 0;
    max-width: 70ch;
  }
  .groups {
    display: grid;
    gap: var(--space-4);
    grid-template-columns: repeat(auto-fit, minmax(min(380px, 100%), 1fr));
    align-items: start;
  }
  .ghead {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    margin-bottom: var(--space-2);
  }
  .ghead h2 {
    min-width: 0;
  }
  .gtools {
    flex: none;
    flex-wrap: nowrap;
    gap: var(--space-1);
  }
  .exclusive {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    margin-top: var(--space-1);
    font-size: 13.5px;
    font-weight: 600;
  }
  .hint {
    display: block;
    margin: 2px 0 var(--space-3) 46px;
    /* lines up with the switch's label (36px switch + gap) */
  }
  .empty {
    margin: var(--space-2) 6px;
  }
  .tree {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .tree.root {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .trow {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-height: 36px;
    padding-right: 6px;
    border-radius: var(--radius-md);
  }
  .trow:hover {
    background: var(--surface-hover);
  }
  .trow.dim :global(.fp-chip) {
    opacity: 0.6;
  }
  .trow :global(.fp-chip) {
    /* long tag names shrink with an ellipsis instead of pushing the usage and actions out */
    min-width: 0;
  }
  .usage {
    margin-left: auto;
    flex: none;
    font-size: 12px;
    white-space: nowrap;
  }
  .actions {
    display: flex;
    flex: none;
    gap: 2px;
  }
  .center {
    display: flex;
    justify-content: center;
  }
</style>
