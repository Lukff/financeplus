<script lang="ts">
  import { untrack } from "svelte";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { TagService } from "$bindings";
  import type { TagGroupNode } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { groupLabel } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import TextField from "$lib/components/TextField.svelte";

  interface Props {
    open: boolean;
    /** Set to edit (rename) this group; otherwise a custom group is created. */
    group?: TagGroupNode | null;
    /** Edit mode: the user asked to delete the group. */
    ondelete?: (group: TagGroupNode) => void;
  }

  let { open = $bindable(), group = null, ondelete }: Props = $props();

  let name = $state("");
  let exclusive = $state(false);
  let nameError = $state("");
  let formError = $state("");

  $effect(() => {
    if (!open) return;
    untrack(() => {
      name = group ? groupLabel(group, m.tags_category_group()) : "";
      exclusive = false;
      nameError = formError = "";
    });
  });

  async function save(): Promise<boolean> {
    nameError = formError = "";
    const clean = name.trim();
    try {
      if (group) {
        if (clean !== groupLabel(group, m.tags_category_group())) await TagService.RenameGroup(group.id, clean);
      } else {
        await TagService.CreateGroup(clean, exclusive);
      }
      await tagState.refresh();
      return true;
    } catch (error) {
      const code = payloadOf(error)?.code ?? "";
      if (code === "tag_group_name_empty" || code === "tag_group_name_taken") nameError = errorMessage(error);
      else formError = errorMessage(error);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={group ? m.tags_group_edit_title() : m.tags_group_new_title()}
  confirmLabel={group ? m.tags_group_save() : m.tags_group_create()}
  onconfirm={save}
>
  <div class="form">
    <TextField label={m.tags_group_name()} bind:value={name} error={nameError} autocomplete="off" data-autofocus maxlength={80} />

    {#if !group}
      <label class="fp-check"><input type="checkbox" bind:checked={exclusive} />{m.tags_exclusive()}</label>
      <span class="fp-hint">{m.tags_exclusive_hint()}</span>
    {/if}

    {#if formError}<p class="fp-hint fp-hint--error" role="alert">{formError}</p>{/if}

    {#if group && group.kind !== "category" && ondelete}
      <div>
        <Button
          variant="danger"
          icon={Trash2}
          onclick={() => {
            open = false;
            ondelete(group);
          }}>{m.tags_group_delete()}</Button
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
</style>
