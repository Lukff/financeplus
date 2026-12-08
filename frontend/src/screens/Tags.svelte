<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import Archive from "@lucide/svelte/icons/archive";
  import ArchiveRestore from "@lucide/svelte/icons/archive-restore";
  import ChevronDown from "@lucide/svelte/icons/chevron-down";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Tag from "@lucide/svelte/icons/tag";
  import { TagService } from "$bindings";
  import type { TagNode } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { createRequest } from "$lib/createRequest.svelte";
  import { m } from "$lib/paraglide/messages";
  import { tagState } from "$lib/tags.svelte";
  import { splitArchived } from "$lib/tags";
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

  const split = $derived(splitArchived(tagState.tree));
  let archivedOpen = $state(false);

  async function setArchived(tag: TagNode, archived: boolean) {
    try {
      await TagService.SetTagHidden(tag.id, archived);
      toasts.push({
        title: archived ? m.tags_toast_archived({ name: tag.name }) : m.tags_toast_unarchived({ name: tag.name }),
        tone: "success",
      });
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
    await tagState.refresh().catch(logFailure);
  }

  const hasChildren = (tag: TagNode | null) => (tag?.children?.length ?? 0) > 0;

  usePageSlot(() => ({
    primary: tagState.loaded && tagState.tree.length > 0 ? newTagButton : null,
    help: m.tags_intro(),
  }));
</script>

{#snippet node(tag: TagNode, depth: number, archivedGroup = false)}
  <li>
    <ListRow as="div" class={["trow", tag.hidden && "dim"]} style={`padding-left: ${6 + depth * 22}px`}>
      {#snippet start()}<TagChip {tag} showParent={archivedGroup} />{/snippet}
      {#snippet middle()}
        {#if tag.hidden && !archivedGroup}<Badge>{m.tags_hidden_badge()}</Badge>{/if}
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
            tag.hidden
              ? {
                  label: m.tags_unarchive(),
                  ariaLabel: m.tags_unarchive_aria({ name: tag.name }),
                  icon: ArchiveRestore,
                  onselect: () => setArchived(tag, false),
                }
              : {
                  label: m.tags_archive(),
                  ariaLabel: m.tags_archive_aria({ name: tag.name }),
                  icon: Archive,
                  onselect: () => setArchived(tag, true),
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
    {#if tag.children?.length && !archivedGroup}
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
          {#each split.tree as tag (tag.id)}
            {@render node(tag, 0)}
          {/each}
        </ul>
        {#if split.archived.length > 0}
          <div data-testid="tags-archived">
            <Button
              variant="quiet"
              size="sm"
              icon={archivedOpen ? ChevronDown : ChevronRight}
              aria-expanded={archivedOpen}
              onclick={() => (archivedOpen = !archivedOpen)}
              >{m.tags_archived_group({ count: String(split.archived.length) })}</Button
            >
            {#if archivedOpen}
              <ul class="tree root">
                {#each split.archived as tag (tag.id)}
                  {@render node(tag, 0, true)}
                {/each}
              </ul>
            {/if}
          </div>
        {/if}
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
    font-size: 0.75rem;
    white-space: nowrap;
  }
</style>
