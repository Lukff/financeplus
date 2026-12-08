<script lang="ts">
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { logFailure } from "$lib/logFailure";
  import { shortcuts } from "$lib/shortcuts.svelte";
  import { amountQuery } from "$lib/search";
  import { untrack } from "svelte";
  import Info from "@lucide/svelte/icons/info";
  import Search from "@lucide/svelte/icons/search";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import Wallet from "@lucide/svelte/icons/wallet";
  import { RegisterService } from "$bindings";
  import type { AllEntry } from "$bindings";
  import { accountState } from "$lib/accounts.svelte";
  import { displayName } from "$lib/accounts";
  import type { AllEntriesLink } from "$lib/allEntries";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatBRL, formatDate, formatCount } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import type { PayeeSelection } from "$lib/payees";
  import { registerPath } from "$lib/register";
  import { router } from "$lib/router.svelte";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import { txDetails } from "$lib/txDetails.svelte";
  import Amount from "$lib/components/Amount.svelte";
  import DateInput from "$lib/components/DateInput.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import FilterBar, { type FilterPill } from "$lib/components/FilterBar.svelte";
  import PageHead from "$lib/components/PageHead.svelte";
  import PayeeField from "$lib/components/PayeeField.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import Select from "$lib/components/Select.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import TagPicker from "$lib/components/TagPicker.svelte";
  import TextField from "$lib/components/TextField.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import type { TagNode } from "$bindings";

  interface Props {
    initial: AllEntriesLink;
  }

  let { initial }: Props = $props();

  const PAGE = 500;

  let text = $state(untrack(() => initial.text ?? ""));
  let debouncedText = $state(untrack(() => initial.text ?? ""));
  let dateFrom = $state(untrack(() => initial.from ?? ""));
  let dateTo = $state(untrack(() => initial.to ?? ""));
  let tagIds = $state<number[]>(untrack(() => (initial.tagId ? [initial.tagId] : [])));
  let onlyUntagged = $state(untrack(() => !!initial.untagged));
  let payeeFilter = $state<PayeeSelection>(null);
  let initialPayee = untrack(() => initial.payeeId ?? 0);
  let accountFilter = $state<number>(untrack(() => initial.accountId ?? 0));

  let entries = $state<AllEntry[]>([]);
  let total = $state(0);
  let sum = $state(0);
  let loaded = $state(false);
  let loadError = $state("");

  $effect(() => {
    const value = text;
    const timer = setTimeout(() => (debouncedText = value.trim()), 250);
    return () => clearTimeout(timer);
  });

  const realAccounts = $derived(
    accountState.list.filter((a) => (a.type === "asset" || a.type === "liability") && !a.root && !a.placeholder),
  );
  const accountOptions = $derived([
    { value: 0, label: m.entries_filter_account_all() },
    ...realAccounts.map((a) => ({ value: a.id, label: displayName(a) })),
  ]);

  const tagNames = $derived.by(() => {
    const names = new Map<number, string>();
    const walk = (nodes: TagNode[]) => nodes.forEach((n) => (names.set(n.id, n.name), walk(n.children ?? [])));
    walk(tagState.tree);
    return names;
  });

  function query(offset: number) {
    return {
      text: debouncedText,
      // A typed "45,90" also finds the entries of that amount.
      amount: amountQuery(debouncedText),
      dateFrom,
      dateTo,
      tagId: onlyUntagged ? null : (tagIds[0] ?? null),
      untagged: onlyUntagged,
      payeeId: payeeFilter?.id ?? (initialPayee || null),
      accountId: accountFilter || null,
      limit: PAGE,
      offset,
    };
  }

  let generation = 0;
  async function load(append: boolean) {
    const gen = ++generation;
    try {
      const page = await RegisterService.All(query(append ? entries.length : 0));
      if (gen !== generation) return;
      entries = append ? [...entries, ...(page.entries ?? [])] : (page.entries ?? []);
      total = page.total;
      sum = page.sum;
      loadError = "";
    } catch (error) {
      if (gen === generation) loadError = errorMessage(error);
    } finally {
      if (gen === generation) loaded = true;
    }
  }

  $effect(() => {
    void [debouncedText, dateFrom, dateTo, tagIds, onlyUntagged, payeeFilter, accountFilter, ledgerActivity.changes];
    untrack(() => load(false));
  });
  $effect(() => {
    void ledgerActivity.changes;
    accountState.refresh().catch(logFailure);
    tagState.refresh().catch(logFailure);
  });

  const filtered = $derived(
    !!dateFrom ||
      !!dateTo ||
      !!debouncedText ||
      tagIds.length > 0 ||
      onlyUntagged ||
      !!payeeFilter ||
      !!initialPayee ||
      accountFilter !== 0,
  );

  const pills = $derived.by(() => {
    const out: FilterPill[] = [];
    if (tagIds.length)
      out.push({
        key: "tags",
        label: `${m.register_filter_tag()}: ${tagIds.map((id) => tagNames.get(id) ?? "?").join(", ")}`,
        onremove: () => (tagIds = []),
      });
    if (onlyUntagged)
      out.push({ key: "untagged", label: m.register_filter_untagged(), onremove: () => (onlyUntagged = false) });
    if (payeeFilter)
      out.push({
        key: "payee",
        label: `${m.register_filter_payee()}: ${payeeFilter.name}`,
        onremove: () => (payeeFilter = null),
      });
    if (accountFilter) {
      const name = accountOptions.find((o) => o.value === accountFilter)?.label ?? "";
      out.push({
        key: "account",
        label: `${m.entries_filter_account()}: ${name}`,
        onremove: () => (accountFilter = 0),
      });
    }
    return out;
  });

  function clearFilters() {
    dateFrom = dateTo = text = debouncedText = "";
    tagIds = [];
    onlyUntagged = false;
    payeeFilter = null;
    initialPayee = 0;
    accountFilter = 0;
  }

  const label = (e: AllEntry) => e.description || e.payee?.name || "";
  const accountsText = (e: AllEntry) => (e.accountNames ?? []).join(" → ");

  let deleteOpen = $state(false);
  let deleteTarget = $state<AllEntry | null>(null);
  let reconciledOpen = $state(false);

  async function remove(confirmReconciled: boolean): Promise<boolean> {
    if (!deleteTarget) return false;
    try {
      await RegisterService.Delete(deleteTarget.transactionId, confirmReconciled);
    } catch (error) {
      if (!confirmReconciled && payloadOf(error)?.code === "reconciled_split") {
        reconciledOpen = true;
        return true;
      }
      toasts.push({ title: errorMessage(error), tone: "error" });
      return false;
    }
    toasts.push({ title: m.register_deleted(), tone: "success" });
    return true;
  }
</script>

<section class="fp-screen">
  <PageHead
    title={m.entries_title()}
    back={{ to: m.nav_accounts(), label: m.register_back(), onclick: () => router.go("/contas") }}
  >
    {#snippet sub()}
      {#if loaded}
        <span class="fp-muted" data-testid="entries-summary">
          {total === 1 ? m.entries_count_one() : m.entries_count({ count: formatCount(total) })} · {m.entries_total()}
          <Amount value={sum} data-testid="entries-sum" />
        </span>
      {/if}
    {/snippet}
  </PageHead>

  <FilterBar label={m.register_filters_label()} {pills} {filtered} onclear={clearFilters} testid="entries-filters">
    {#snippet main()}
      <div class="fp-field grow">
        <TextField
          label={m.register_filter_text()}
          bind:value={text}
          icon={Search}
          placeholder={m.register_filter_text_placeholder()}
          data-filter-text
          shortcut={shortcuts.hint("filter.focus")}
          autocomplete="off"
        />
      </div>
      <DateInput label={m.register_filter_from()} id="all-from" bind:value={dateFrom} clearable />
      <DateInput label={m.register_filter_to()} id="all-to" bind:value={dateTo} clearable />
    {/snippet}
    {#snippet more()}
      <TagPicker
        label={m.register_filter_tag()}
        bind:selected={tagIds}
        placeholder={m.register_filter_tag_placeholder()}
        disabled={onlyUntagged}
      />
      <Switch label={m.register_filter_untagged()} bind:checked={onlyUntagged} onchange={() => (tagIds = [])} />
      <PayeeField
        label={m.register_filter_payee()}
        bind:value={payeeFilter}
        placeholder={m.register_filter_payee_placeholder()}
      />
      <Select label={m.entries_filter_account()} options={accountOptions} bind:value={accountFilter} />
    {/snippet}
  </FilterBar>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {/if}

  {#if loaded && total === 0}
    <div class="fp-card fp-card--center">
      <EmptyState
        icon={filtered ? Search : Wallet}
        tone="neutral"
        title={filtered ? m.register_empty_filtered_title() : m.entries_empty_title()}
        text={filtered ? m.register_empty_filtered_text() : m.entries_empty_text()}
        actions={filtered ? [{ label: m.register_filter_clear(), onclick: clearFilters }] : []}
      />
    </div>
  {:else if loaded}
    <div
      class="fp-card fp-table-card"
      style="--cols: 5.75rem minmax(160px, 1fr) minmax(100px, 184px) minmax(100px, 200px) 7rem 64px"
    >
      <div class="fp-table" role="table" aria-label={m.entries_title()}>
        <div role="rowgroup">
          <div class="fp-tr fp-tr--head" role="row">
            <span role="columnheader">{m.register_col_date()}</span>
            <span role="columnheader">{m.register_col_description()}</span>
            <span role="columnheader">{m.register_col_tags()}</span>
            <span role="columnheader">{m.entries_col_account()}</span>
            <span role="columnheader" class="fp-num">{m.register_col_amount()}</span>
            <span role="columnheader"></span>
          </div>
        </div>
        <div role="rowgroup">
          {#each entries as e (e.transactionId)}
            <div class="fp-tr fp-tr--body" role="row" data-testid="entries-row">
              <span role="cell" class="fp-tnum">{formatDate(e.date)}</span>
              <span role="cell" title={label(e)}>{label(e)}</span>
              <span role="cell" class="fp-row-actions">
                {#each (e.tags ?? []).slice(0, 1) as tag (tag.id)}<TagChip {tag} />{/each}
                {#if (e.tags ?? []).length > 1}
                  <span
                    class="fp-chip fp-chip--more"
                    title={(e.tags ?? [])
                      .slice(1)
                      .map((t) => t.path)
                      .join(", ")}>+{(e.tags ?? []).length - 1}</span
                  >
                {/if}
              </span>
              <span role="cell" class="fp-muted" title={accountsText(e)}>
                {#if e.accountIds?.length === 1}
                  <TextLink tone="name" href={`#${registerPath(e.accountIds[0])}`}>{accountsText(e)}</TextLink>
                {:else}{accountsText(e)}{/if}
              </span>
              <span role="cell" class={["fp-num", e.transfer && "fp-muted"]}>
                {formatBRL(e.amount, { symbol: false, sign: !e.transfer })}
              </span>
              <span role="cell">
                <RowActions
                  label={m.row_menu_aria({ name: label(e) })}
                  items={[
                    {
                      label: m.register_details_item(),
                      ariaLabel: m.register_details_aria({ description: label(e) }),
                      icon: Info,
                      onselect: () => txDetails.show({ transactionId: e.transactionId }),
                    },
                    {
                      label: m.register_delete_item(),
                      ariaLabel: m.register_delete_aria({ description: label(e) }),
                      icon: Trash2,
                      tone: "negative",
                      onselect: () => ((deleteTarget = e), (deleteOpen = true)),
                    },
                  ]}
                />
              </span>
            </div>
          {/each}
        </div>
      </div>
    </div>
    {#if entries.length < total}
      <p>
        <TextLink onclick={() => load(true)}>{m.entries_more({ count: formatCount(total - entries.length) })}</TextLink>
      </p>
    {/if}
  {/if}
</section>

<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={m.register_delete_title({ description: deleteTarget ? label(deleteTarget) : "" })}
  description={m.register_delete_text()}
  confirmLabel={m.register_delete_confirm()}
  onconfirm={() => remove(false)}
/>

<Dialog
  bind:open={reconciledOpen}
  tone="danger"
  title={m.register_delete_reconciled_title()}
  description={m.register_delete_reconciled_text()}
  confirmLabel={m.register_delete_reconciled_confirm()}
  onconfirm={() => remove(true)}
/>
