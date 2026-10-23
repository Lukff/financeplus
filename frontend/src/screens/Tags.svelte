<script lang="ts">
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Tag from "@lucide/svelte/icons/tag";
  import { TagService } from "$bindings";
  import type { TagNode } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { quickEntry } from "$lib/quickEntry.svelte";
  import { m } from "$lib/paraglide/messages";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagDialog from "./TagDialog.svelte";

  let loadError = $state("");

  // Usage counts change when an entry is saved from the quick entry dialog while this screen is open.
  $effect(() => {
    void quickEntry.saved;
    tagState.refresh().then(
      () => (loadError = ""),
      (error) => (loadError = errorMessage(error)),
    );
  });

  const usageText = (n: number) => (n === 1 ? m.tags_usage_one() : m.tags_usage({ count: String(n) }));

  // Dialogs
  let tagOpen = $state(false);
  let tagTarget = $state<TagNode | null>(null);
  let tagParent = $state(0);
  let deleteTagOpen = $state(false);
  let deleteTagTarget = $state<TagNode | null>(null);

  function newTag(parentId = 0) {
    tagTarget = null;
    tagParent = parentId;
    tagOpen = true;
  }
  function editTag(tag: TagNode) {
    tagTarget = tag;
    tagOpen = true;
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

  const hasChildren = (tag: TagNode | null) => (tag?.children?.length ?? 0) > 0;
</script>

{#snippet node(tag: TagNode, depth: number)}
  <li>
    <div class={["trow", tag.hidden && "dim"]} style:padding-left="{6 + depth * 22}px">
      <TagChip {tag} showParent={false} />
      {#if tag.hidden}<span class="fp-badge">{m.tags_hidden_badge()}</span>{/if}
      <span class="fp-muted usage" title={m.tags_usage_title()}>{tag.totalUsage > 0 ? usageText(tag.totalUsage) : m.tags_usage_none()}</span>
      <span class="actions">
        <IconButton icon={Plus} size="sm" label={m.tags_new_subtag_aria({ name: tag.name })} onclick={() => newTag(tag.id)} />
        <IconButton icon={Pencil} size="sm" label={m.tags_edit_tag_aria({ name: tag.name })} onclick={() => editTag(tag)} />
      </span>
    </div>
    {#if tag.children?.length}
      <ul class="tree">
        {#each tag.children as child (child.id)}
          {@render node(child, depth + 1)}
        {/each}
      </ul>
    {/if}
  </li>
{/snippet}

<section class="screen">
  <header>
    <h1 class="text-title-2">{m.tags_title()}</h1>
    <Button variant="primary" icon={Plus} onclick={() => newTag()}>{m.tags_new_tag()}</Button>
  </header>
  <p class="fp-muted intro">{m.tags_intro()}</p>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if tagState.loaded}
    {#if tagState.tree.length}
      <section class="fp-card list" aria-label={m.tags_title()}>
        <ul class="tree root">
          {#each tagState.tree as tag (tag.id)}
            {@render node(tag, 0)}
          {/each}
        </ul>
      </section>
    {:else}
      <div class="fp-card center">
        <EmptyState icon={Tag} title={m.tags_empty_title()} text={m.tags_empty_text()} />
      </div>
    {/if}
  {/if}
</section>

<TagDialog
  bind:open={tagOpen}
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
      ? `${m.tags_delete_used({ name: deleteTagTarget.name, usage: usageText(deleteTagTarget.usage) })} ${m.tags_delete_used_untagged()}`
      : m.tags_delete_unused()}
    confirmLabel={deleteTagTarget && deleteTagTarget.usage > 0
      ? m.tags_delete_confirm_used({ usage: usageText(deleteTagTarget.usage) })
      : m.tags_delete_confirm()}
    onconfirm={confirmDeleteTag}
  />
{/if}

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
  h1 {
    margin: 0;
  }
  .intro {
    margin: 0;
    max-width: 70ch;
  }
  .list {
    max-width: 720px;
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
