<script lang="ts">
  import Button from "$lib/components/Button.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import Select from "$lib/components/Select.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import { hasChoice, noChoice, type GroupChoice } from "$lib/importGroups";
  import { m } from "$lib/paraglide/messages";
  import { findTag, swapInSelection } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";

  interface Props {
    choice?: GroupChoice;
    /** Tags offered on the number keys. */
    likely: number[];
    /** Accounts a line can be a transfer with; value 0 makes it an ordinary entry. */
    accounts: { value: number; label: string }[];
  }

  let { choice = $bindable(noChoice), likely, accounts }: Props = $props();

  type Field = "tags" | "payee" | "transfer";
  let field = $state<Field | "">("");
  let root = $state<HTMLElement>();

  const likelyShown = $derived(likely.flatMap((id) => findTag(tagState.tree, id) ?? []));

  function toggle(id: number) {
    const tagIds = choice.tagIds.includes(id)
      ? choice.tagIds.filter((t) => t !== id)
      : swapInSelection(tagState.tree, choice.tagIds, id);
    choice = { ...choice, tagIds, skip: false };
  }

  function skip() {
    field = "";
    choice = choice.skip ? noChoice : { ...noChoice, skip: true };
  }

  function drop() {
    choice = noChoice;
    done();
  }

  /** The keys of the group view that belong to the choice; true when one was taken. */
  export function key(name: string): boolean {
    const nth = Number(name);
    if (nth >= 1 && nth <= likelyShown.length) toggle(likelyShown[nth - 1].id);
    else if (name === "g") field = "tags";
    else if (name === "f") field = "payee";
    else if (name === "t") field = "transfer";
    else if (name === "x") skip();
    else if (name === "escape" && (field || hasChoice(choice))) drop();
    else return false;
    return true;
  }

  // Closing a field gives the keys back to the view around it.
  function done() {
    field = "";
    root?.closest<HTMLElement>("[role=region]")?.focus({ preventScroll: true });
  }
</script>

<div class="choices" role="group" aria-label={m.imp_groups_choice()} bind:this={root}>
  <div class="line">
    <Button variant="secondary" size="sm" aria-keyshortcuts="G" onclick={() => (field = "tags")}
      >{m.imp_tags_label()}</Button
    >
    <Button variant="secondary" size="sm" aria-keyshortcuts="F" onclick={() => (field = "payee")}
      >{m.imp_payee_label()}</Button
    >
    <Button variant="secondary" size="sm" aria-keyshortcuts="T" onclick={() => (field = "transfer")}
      >{m.imp_groups_other_account()}</Button
    >
    <Button
      variant={choice.skip ? "soft" : "secondary"}
      size="sm"
      aria-keyshortcuts="X"
      aria-pressed={choice.skip}
      onclick={skip}>{m.imp_groups_out()}</Button
    >
    {#if hasChoice(choice)}
      <Button variant="quiet" size="sm" aria-keyshortcuts="Escape" onclick={drop}>{m.imp_groups_drop()}</Button>
    {/if}
  </div>

  {#if likelyShown.length > 0 && !field}
    <div class="line">
      {#each likelyShown as tag, i (tag.id)}
        <Button
          variant={choice.tagIds.includes(tag.id) ? "soft" : "quiet"}
          size="sm"
          aria-pressed={choice.tagIds.includes(tag.id)}
          onclick={() => toggle(tag.id)}
        >
          <span class="fp-muted">{i + 1}</span>
          <TagChip {tag} />
        </Button>
      {/each}
    </div>
  {/if}

  {#if field}
    <div class="line">
      <span class="field">
        {#if field === "tags"}
          <TagPicker
            startOpen
            multiple
            allowCreate
            label={m.imp_tags_label()}
            selected={[...choice.tagIds]}
            onchange={(tagIds) => (choice = { ...choice, tagIds, skip: false })}
            placeholder={m.imp_tags_placeholder()}
            emptyText={m.imp_tags_empty()}
          />
        {:else if field === "payee"}
          <PayeeField
            startFocused
            allowCreate
            label={m.imp_payee_label()}
            value={choice.payee ?? null}
            placeholder={m.imp_payee_placeholder()}
            onchange={(payee) => (choice = { ...choice, payee: payee ?? undefined, skip: false })}
          />
        {:else}
          <Select
            label={m.imp_groups_other_account()}
            options={[{ value: -1, label: m.imp_groups_account_keep() }, ...accounts]}
            bind:value={
              () => choice.counterpartId ?? -1,
              (v) => (choice = { ...choice, counterpartId: Number(v) < 0 ? undefined : Number(v), skip: false })
            }
          />
        {/if}
      </span>
      <Button variant="quiet" size="sm" onclick={done}>{m.imp_tags_done()}</Button>
    </div>
  {/if}

  {#if choice.tagIds.length > 0 && field !== "tags"}
    <div class="line">
      <span class="fp-muted">{m.imp_groups_your_choice()}</span>
      {#each choice.tagIds as id (id)}
        {@const tag = findTag(tagState.tree, id)}
        {#if tag}<TagChip {tag} />{/if}
      {/each}
    </div>
  {/if}
</div>

<style>
  .choices {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  .line {
    display: flex;
    align-items: flex-end;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-2);
  }
  .field {
    flex: 1;
    min-width: 0;
  }
</style>
