<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Tag from "@lucide/svelte/icons/tag";
  import { TagService } from "$bindings";
  import type { TagNode } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { createRequest } from "$lib/createRequest.svelte";
  import { m } from "$lib/paraglide/messages";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import ListRow from "$lib/components/ListRow.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagDialog from "./TagDialog.svelte";

  let loadError = $state("");

  // Usage counts change when an entry is saved from the quick entry dialog while this screen is open.
  $effect(() => {
    void ledgerActivity.changes;
    tagState.refresh().then(
      () => (loadError = ""),
      (error) => (loadError = errorMessage(error)),
    );
  });

  const usageText = (n: number) => (n === 1 ? m.tags_usage_one() : m.tags_usage({ count: String(n) }));

  let tagOpen = $state(false);
  let tagTarget = $state<TagNode | null>(null);
  let tagParent = $state(0);
  let deleteTagOpen = $state(false);
  let deleteTagTarget = $state<TagNode | null>(null);

  $effect(() => {
    if (createRequest.take("tag")) newTag();
  });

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
      await tagState.refresh().catch(logFailure);
      return false;
    }
    await tagState.refresh().catch(logFailure);
    toasts.push({ title: m.tags_deleted({ name: tag.name }), tone: "success" });
    return true;
  }

  const hasChildren = (tag: TagNode | null) => (tag?.children?.length ?? 0) > 0;

  usePageSlot(() => ({
    primary: tagState.loaded && tagState.tree.length > 0 ? newTagButton : null,
    help: m.tags_intro(),
  }));
</script>

{#snippet node(tag: TagNode, depth: number)}
  <li>
    <ListRow as="div" class={["trow", tag.hidden && "dim"]} style={`padding-left: ${6 + depth * 22}px`}>
      {#snippet start()}<TagChip {tag} showParent={false} />{/snippet}
      {#snippet middle()}
        {#if tag.hidden}<Badge>{m.tags_hidden_badge()}</Badge>{/if}
      {/snippet}
      {#snippet end()}
        <span class="fp-muted usage" title={m.tags_usage_title()}
          >{tag.totalUsage > 0 ? usageText(tag.totalUsage) : m.tags_usage_none()}</span
        >
        <RowActions
          label={m.row_menu_aria({ name: tag.name })}
          items={[
            {
              label: m.tags_new_subtag_item(),
              ariaLabel: m.tags_new_subtag_aria({ name: tag.name }),
              icon: Plus,
              onselect: () => newTag(tag.id),
            },
          ]}
        >
          {#snippet primary()}<IconButton
              icon={Pencil}
              size="sm"
              label={m.tags_edit_tag_aria({ name: tag.name })}
              onclick={() => editTag(tag)}
            />{/snippet}
        </RowActions>
      {/snippet}
    </ListRow>
    {#if tag.children?.length}
      <ul class="tree">
        {#each tag.children as child (child.id)}
          {@render node(child, depth + 1)}
        {/each}
      </ul>
    {/if}
  </li>
{/snippet}

{#snippet newTagButton()}<Button variant="primary" icon={Plus} onclick={() => newTag()}>{m.tags_new_tag()}</Button
  >{/snippet}

<section class="fp-screen">
  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if tagState.loaded}
    {#if tagState.tree.length}
      <section class="fp-card fp-card--work list" aria-label={m.tags_title()}>
        <ul class="tree root">
          {#each tagState.tree as tag (tag.id)}
            {@render node(tag, 0)}
          {/each}
        </ul>
      </section>
    {:else}
      <div class="fp-card fp-card--center">
        <EmptyState
          icon={Tag}
          title={m.tags_empty_title()}
          text={m.tags_empty_text()}
          actions={[{ label: m.tags_new_tag(), variant: "primary", onclick: () => newTag() }]}
        />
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
  <Dialog
    bind:open={deleteTagOpen}
    title={m.tags_delete_title({ name: deleteTagTarget?.name ?? "" })}
    description={m.tags_delete_children()}
  />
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
  .tree :global(.trow) {
    min-height: 36px;
  }
  .tree :global(.trow.dim .fp-chip) {
    opacity: 0.6;
  }
  .tree :global(.trow .fp-chip) {
    /* long tag names shrink with an ellipsis instead of pushing the usage and actions out */
    min-width: 0;
  }
  .usage {
    flex: none;
    font-size: 12px;
    white-space: nowrap;
  }
</style>
