<script lang="ts">
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import Combine from "@lucide/svelte/icons/combine";
  import ScanText from "@lucide/svelte/icons/scan-text";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Search from "@lucide/svelte/icons/search";
  import Store from "@lucide/svelte/icons/store";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import { PayeeService } from "$bindings";
  import type { PayeeAlias, PayeeItem } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import { filterPayees } from "$lib/payees";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import TextField from "$lib/components/TextField.svelte";
  import PayeeAliasDialog from "./PayeeAliasDialog.svelte";
  import PayeeDialog from "./PayeeDialog.svelte";
  import PayeeMergeDialog from "./PayeeMergeDialog.svelte";

  let payees = $state.raw<PayeeItem[]>([]);
  let aliases = $state.raw<PayeeAlias[]>([]);
  let loaded = $state(false);
  let loadError = $state("");
  let query = $state("");

  async function load() {
    try {
      [payees, aliases] = await Promise.all([
        PayeeService.List().then((l) => l ?? []),
        PayeeService.ListAliases().then((l) => l ?? []),
      ]);
      loadError = "";
    } catch (error) {
      loadError = errorMessage(error);
    }
    loaded = true;
  }

  // Usage counts change when an entry is saved from the quick entry dialog while this screen is open.
  $effect(() => {
    void ledgerActivity.changes;
    load();
  });

  const shown = $derived(filterPayees(payees, query));
  const uses = (n: number) =>
    n === 1 ? m.payees_uses_one() : n === 0 ? m.payees_uses_none() : m.payees_uses({ count: String(n) });

  let editOpen = $state(false);
  let editTarget = $state<PayeeItem | null>(null);
  let mergeOpen = $state(false);
  let mergeTarget = $state<PayeeItem | null>(null);
  let deleteOpen = $state(false);
  let deleteTarget = $state<PayeeItem | null>(null);

  function newPayee() {
    editTarget = null;
    editOpen = true;
  }
  function rename(p: PayeeItem) {
    editTarget = p;
    editOpen = true;
  }
  function merge(p: PayeeItem) {
    mergeTarget = p;
    mergeOpen = true;
  }
  function remove(p: PayeeItem) {
    deleteTarget = p;
    deleteOpen = true;
  }

  let aliasOpen = $state(false);
  let aliasTarget = $state<PayeeAlias | null>(null);
  let aliasDeleteOpen = $state(false);
  let aliasDeleteTarget = $state<PayeeAlias | null>(null);

  const matchLabel = (type: string) =>
    type === "starts_with"
      ? m.payees_alias_match_starts_with()
      : type === "contains"
        ? m.payees_alias_match_contains()
        : m.payees_alias_match_equals();

  function newAlias() {
    aliasTarget = null;
    aliasOpen = true;
  }
  function editAlias(a: PayeeAlias) {
    aliasTarget = a;
    aliasOpen = true;
  }
  function removeAlias(a: PayeeAlias) {
    aliasDeleteTarget = a;
    aliasDeleteOpen = true;
  }

  async function confirmDeleteAlias(): Promise<boolean> {
    const alias = aliasDeleteTarget;
    if (!alias) return false;
    try {
      await PayeeService.DeleteAlias(alias.id);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      await load();
      return false;
    }
    await load();
    toasts.push({ title: m.payees_alias_deleted(), tone: "success" });
    return true;
  }

  async function confirmDelete(): Promise<boolean> {
    const payee = deleteTarget;
    if (!payee) return false;
    try {
      await PayeeService.Delete(payee.id);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      await load();
      return false;
    }
    await load();
    toasts.push({ title: m.payees_deleted({ name: payee.name }), tone: "success" });
    return true;
  }

  usePageSlot(() => ({ primary: loaded && payees.length > 0 ? newPayeeButton : null, help: m.payees_intro() }));
</script>

{#snippet newPayeeButton()}<Button variant="primary" icon={Plus} onclick={newPayee}>{m.payees_new()}</Button>{/snippet}

<section class="fp-screen">
  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if loaded && payees.length === 0}
    <div class="fp-card fp-card--center">
      <EmptyState
        icon={Store}
        title={m.payees_empty_title()}
        text={m.payees_empty_text()}
        actions={[{ label: m.payees_new(), variant: "primary", onclick: newPayee }]}
      />
    </div>
  {:else if loaded}
    <div class="search">
      <TextField
        label={m.payees_search()}
        bind:value={query}
        icon={Search}
        size="sm"
        placeholder={m.payees_search_placeholder()}
        autocomplete="off"
      />
    </div>
    {#if shown.length === 0}
      <div class="fp-card fp-card--center">
        <EmptyState
          icon={Search}
          tone="neutral"
          title={m.payees_empty_filtered_title()}
          text={m.payees_empty_filtered_text()}
        />
      </div>
    {:else}
      <div class="fp-card fp-table-card payees">
        <div class="fp-table" role="table" aria-label={m.payees_list_label()}>
          <div class="fp-tr fp-tr--head head" role="row">
            <span role="columnheader">{m.payees_col_name()}</span>
            <span role="columnheader" class="fp-num">{m.payees_col_uses()}</span>
            <span role="columnheader"></span>
          </div>
          {#each shown as payee (payee.id)}
            <div class="fp-tr fp-tr--body" role="row">
              <span role="cell" class="pname" title={payee.name}>{payee.name}</span>
              <span role="cell" class="fp-num fp-muted">{uses(payee.uses)}</span>
              <span role="cell" class="rowact">
                <IconButton
                  icon={Pencil}
                  size="sm"
                  label={m.payees_rename_aria({ name: payee.name })}
                  onclick={() => rename(payee)}
                />
                <IconButton
                  icon={Combine}
                  size="sm"
                  label={m.payees_merge_aria({ name: payee.name })}
                  onclick={() => merge(payee)}
                />
                <IconButton
                  icon={Trash2}
                  size="sm"
                  label={m.payees_delete_aria({ name: payee.name })}
                  onclick={() => remove(payee)}
                />
              </span>
            </div>
          {/each}
        </div>
      </div>
    {/if}

    <section class="aliases" aria-labelledby="aliases-title" data-testid="aliases">
      <header class="subhead">
        <h2 id="aliases-title" class="text-title-3">{m.payees_alias_title()}</h2>
        <Button icon={Plus} onclick={newAlias}>{m.payees_alias_new()}</Button>
      </header>
      <p class="fp-muted intro">{m.payees_alias_intro()}</p>
      {#if aliases.length === 0}
        <div class="fp-card fp-card--center">
          <EmptyState
            icon={ScanText}
            tone="neutral"
            title={m.payees_alias_empty_title()}
            text={m.payees_alias_empty_text()}
            actions={[{ label: m.payees_alias_new(), onclick: newAlias }]}
          />
        </div>
      {:else}
        <div class="fp-card fp-table-card payees aliaslist">
          <div class="fp-table" role="table" aria-label={m.payees_alias_list_label()}>
            <div class="fp-tr fp-tr--head head" role="row">
              <span role="columnheader">{m.payees_alias_col_payee()}</span>
              <span role="columnheader">{m.payees_alias_col_match()}</span>
              <span role="columnheader">{m.payees_alias_col_text()}</span>
              <span role="columnheader"></span>
            </div>
            {#each aliases as alias (alias.id)}
              <div class="fp-tr fp-tr--body" role="row" data-alias={alias.id}>
                <span role="cell" class="pname" title={alias.payeeName}>{alias.payeeName}</span>
                <span role="cell" class="fp-muted">{matchLabel(alias.matchType)}</span>
                <span role="cell" class="pname" title={alias.pattern}>{alias.pattern}</span>
                <span role="cell" class="rowact">
                  <IconButton
                    icon={Pencil}
                    size="sm"
                    label={m.payees_alias_edit_aria({ text: alias.pattern })}
                    onclick={() => editAlias(alias)}
                  />
                  <IconButton
                    icon={Trash2}
                    size="sm"
                    label={m.payees_alias_delete_aria({ text: alias.pattern })}
                    onclick={() => removeAlias(alias)}
                  />
                </span>
              </div>
            {/each}
          </div>
        </div>
      {/if}
    </section>
  {/if}
</section>

<PayeeDialog bind:open={editOpen} payee={editTarget} onsaved={load} />
<PayeeMergeDialog bind:open={mergeOpen} from={mergeTarget} {payees} onmerged={load} />
<PayeeAliasDialog bind:open={aliasOpen} alias={aliasTarget} onsaved={load} />
<Dialog
  bind:open={aliasDeleteOpen}
  tone="danger"
  title={m.payees_alias_delete_title({ text: aliasDeleteTarget?.pattern ?? "" })}
  description={m.payees_alias_delete_text({ payee: aliasDeleteTarget?.payeeName ?? "" })}
  confirmLabel={m.payees_alias_delete_confirm()}
  onconfirm={confirmDeleteAlias}
/>

{#if deleteTarget && deleteTarget.uses > 0}
  <!-- A payee that transactions use cannot be deleted: an informational dialog explains the way out. -->
  <Dialog
    bind:open={deleteOpen}
    title={m.payees_delete_title({ name: deleteTarget.name })}
    description={m.payees_delete_in_use({ name: deleteTarget.name, uses: uses(deleteTarget.uses) })}
  />
{:else}
  <Dialog
    bind:open={deleteOpen}
    tone="danger"
    title={m.payees_delete_title({ name: deleteTarget?.name ?? "" })}
    description={m.payees_delete_text()}
    confirmLabel={m.payees_delete_confirm()}
    onconfirm={confirmDelete}
  />
{/if}

<style>
  .subhead {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-4);
    flex-wrap: wrap;
  }
  .intro {
    margin: 0;
    max-width: 70ch;
  }
  .search {
    max-width: 320px;
  }
  .payees {
    --cols: minmax(0, 1fr) 140px 112px;
  }
  .pname {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .rowact {
    display: flex;
    justify-content: flex-end;
    gap: 2px;
  }
  .aliases {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
    margin-top: var(--space-6);
  }
  .aliases header h2 {
    margin: 0;
  }
  .aliaslist {
    --cols: minmax(0, 1fr) 120px minmax(0, 1fr) 80px;
  }
</style>
