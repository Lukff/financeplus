<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import { usePageSlot } from "$lib/pageHead.svelte";
  import { tick } from "svelte";
  import ArrowDown from "@lucide/svelte/icons/arrow-down";
  import ArrowUp from "@lucide/svelte/icons/arrow-up";
  import Copy from "@lucide/svelte/icons/copy";
  import ListChecks from "@lucide/svelte/icons/list-checks";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Wand from "@lucide/svelte/icons/wand-sparkles";
  import { RuleService } from "$bindings";
  import type { Rule } from "$bindings";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { errorMessage } from "$lib/errors";
  import { formatBRL } from "$lib/format";
  import { ledgerActivity } from "$lib/ledgerActivity.svelte";
  import { m } from "$lib/paraglide/messages";
  import { isBroken, moveTarget, reorder } from "$lib/rules";
  import { findTag } from "$lib/tags";
  import { tagState } from "$lib/tags.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import TagChip from "$lib/components/TagChip.svelte";
  import RuleDialog from "./RuleDialog.svelte";
  import RulesApplyDialog from "./RulesApplyDialog.svelte";

  let rules = $state.raw<Rule[]>([]);
  let loaded = $state(false);
  let loadError = $state("");
  let announce = $state("");
  let listEl = $state<HTMLElement>();

  let editOpen = $state(false);
  let editTarget = $state<Rule | null>(null);
  let deleteOpen = $state(false);
  let deleteTarget = $state<Rule | null>(null);
  let applyOpen = $state(false);

  async function load() {
    try {
      rules = (await RuleService.List()) ?? [];
      loadError = "";
    } catch (error) {
      loadError = errorMessage(error);
    } finally {
      loaded = true;
    }
  }

  $effect(() => {
    void ledgerActivity.changes;
    load();
    accountState.refresh().catch(logFailure);
    tagState.refresh().catch(logFailure);
  });

  function newRule() {
    editTarget = null;
    editOpen = true;
  }

  function editRule(r: Rule) {
    editTarget = r;
    editOpen = true;
  }

  function removeRule(r: Rule) {
    deleteTarget = r;
    deleteOpen = true;
  }

  async function confirmDelete(): Promise<boolean> {
    const r = deleteTarget;
    if (!r) return false;
    try {
      await RuleService.Delete(r.id);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      await load();
      return false;
    }
    await load();
    toasts.push({ title: m.rules_deleted(), tone: "success" });
    return true;
  }

  async function duplicate(r: Rule) {
    try {
      await RuleService.Duplicate(r.id, m.rules_copy_name({ name: r.name }));
      toasts.push({ title: m.rules_duplicated(), tone: "success" });
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
    await load();
  }

  async function setEnabled(r: Rule, enabled: boolean) {
    try {
      await RuleService.SetEnabled(r.id, enabled);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
    await load();
  }

  async function move(r: Rule, delta: -1 | 1, refocus: "row" | "button") {
    const from = rules.findIndex((x) => x.id === r.id);
    const to = moveTarget(from, delta, rules.length);
    if (from < 0 || to === null) return;
    rules = reorder(rules, from, to); // optimistic, the reload below confirms it
    try {
      await RuleService.Move(r.id, to);
      announce = m.rules_moved({ name: r.name, position: String(to + 1) });
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
    await load();
    await tick();
    const row = listEl?.querySelector<HTMLElement>(`[data-rule="${r.id}"]`);
    if (refocus === "row") row?.focus();
    else {
      // Keep the focus on the same arrow when it still makes sense, else on the row.
      const button = row?.querySelector<HTMLButtonElement>(delta < 0 ? "[data-move=up]" : "[data-move=down]");
      (button && !button.disabled ? button : row)?.focus();
    }
  }

  function onrowkeydown(event: KeyboardEvent, r: Rule) {
    if (event.target !== event.currentTarget) return;
    if (event.altKey && (event.key === "ArrowUp" || event.key === "ArrowDown")) {
      event.preventDefault();
      move(r, event.key === "ArrowUp" ? -1 : 1, "row");
    } else if (event.key === "Enter") {
      event.preventDefault();
      editRule(r);
    } else if (!event.altKey && (event.key === "ArrowUp" || event.key === "ArrowDown")) {
      event.preventDefault();
      const rows = [...(listEl?.querySelectorAll<HTMLElement>("[data-rule]") ?? [])];
      const at = rows.indexOf(event.currentTarget as HTMLElement);
      rows[Math.max(0, Math.min(rows.length - 1, at + (event.key === "ArrowDown" ? 1 : -1)))]?.focus();
    }
  }

  const accountName = (id: number) => {
    const a = accountState.list.find((x) => x.id === id);
    return a ? displayName(a) : m.rules_missing();
  };

  function conditionsText(r: Rule): string {
    const c = r.conditions;
    const parts: string[] = [];
    if (c.descriptionOp === "contains") parts.push(m.rules_cond_contains({ text: c.description }));
    else if (c.descriptionOp === "starts_with") parts.push(m.rules_cond_starts_with({ text: c.description }));
    else if (c.descriptionOp === "equals") parts.push(m.rules_cond_equals({ text: c.description }));
    if (c.payeeId) parts.push(m.rules_cond_payee({ name: r.payeeName || m.rules_missing() }));
    if (c.direction === "out") parts.push(m.rules_cond_out());
    else if (c.direction === "in") parts.push(m.rules_cond_in());
    const min = c.amountMin;
    const max = c.amountMax;
    if (min !== null && max !== null) parts.push(m.rules_cond_between({ min: formatBRL(min), max: formatBRL(max) }));
    else if (min !== null) parts.push(m.rules_cond_min({ min: formatBRL(min) }));
    else if (max !== null) parts.push(m.rules_cond_max({ max: formatBRL(max) }));
    if (c.accountId) parts.push(m.rules_cond_account({ name: accountName(c.accountId) }));
    return parts.join(", ");
  }

  const actionTags = (r: Rule) => (r.actions.tagIds ?? []).filter((id) => id > 0);
  const tagOf = (id: number) => findTag(tagState.tree, id);

  function problemsText(r: Rule): string {
    const label: Record<string, () => string> = {
      tag_missing: m.rules_problem_tag_missing,
      payee_missing: m.rules_problem_payee_missing,
      set_payee_missing: m.rules_problem_set_payee_missing,
      account_missing: m.rules_problem_account_missing,
      counterpart_unavailable: m.rules_problem_counterpart_unavailable,
    };
    return (r.problems ?? []).map((p) => label[p]?.() ?? p).join(", ");
  }

  usePageSlot(() => ({ primary: loaded && rules.length > 0 ? ruleActions : null, help: m.rules_intro() }));
</script>

{#snippet ruleActions()}
  <Button icon={Wand} variant="secondary" onclick={() => (applyOpen = true)}>{m.rules_apply()}</Button>
  <Button icon={Plus} variant="primary" onclick={newRule}>{m.rules_new()}</Button>
{/snippet}

<div class="rules">
  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if loaded && rules.length === 0}
    <div class="fp-card fp-card--center">
      <EmptyState
        icon={ListChecks}
        title={m.rules_empty_title()}
        text={m.rules_empty_text()}
        actions={[{ label: m.rules_new(), variant: "primary", onclick: newRule }]}
      />
    </div>
  {:else if rules.length > 0}
    <p class="fp-hint hint">{m.rules_reorder_hint()}</p>
    <ol
      class="fp-card fp-card--work fp-plain list"
      aria-label={m.rules_list_label()}
      bind:this={listEl}
      data-testid="rules"
    >
      {#each rules as r, i (r.id)}
        {@const broken = isBroken(r)}
        <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
        <li
          class={["rule", !r.enabled && "off"]}
          tabindex="0"
          data-rule={r.id}
          aria-label={r.name}
          onkeydown={(event) => onrowkeydown(event, r)}
        >
          <span class="pos fp-tnum" aria-hidden="true">{i + 1}</span>
          <div class="main">
            <div class="title">
              <strong class="name" data-testid="rule-name">{r.name}</strong>
              {#if !r.enabled}<Badge>{m.rules_badge_off()}</Badge>{/if}
              {#if broken}<Badge tone="warning" data-testid="rule-broken">{m.rules_badge_broken()}</Badge>{/if}
              {#if r.continue}<Badge tone="info">{m.rules_badge_continue()}</Badge>{/if}
            </div>
            <p class="line"><span class="fp-muted">{m.rules_when()}</span> {conditionsText(r)}</p>
            <p class="line acts">
              <span class="fp-muted">{m.rules_then()}</span>
              {#each actionTags(r) as id (id)}
                {@const tag = tagOf(id)}
                {#if tag}<TagChip {tag} />{:else}<span class="fp-chip fp-chip--empty">{m.rules_act_tag_missing()}</span
                  >{/if}
              {/each}
              {#if r.actions.payeeId}<span>{m.rules_act_payee({ name: r.setPayeeName || m.rules_missing() })}</span
                >{/if}
              {#if r.actions.counterpartId}<span
                  >{m.rules_act_transfer({ name: accountName(r.actions.counterpartId) })}</span
                >{/if}
            </p>
            {#if broken}
              <p class="fp-hint broken">
                <TriangleAlert class="fp-ico fp-ico--sm" aria-hidden="true" />{m.rules_broken_hint({
                  what: problemsText(r),
                })}
              </p>
            {/if}
          </div>
          <div class="controls">
            <Switch
              label={m.rules_enabled_aria({ name: r.name })}
              hideLabel
              checked={r.enabled}
              onchange={(on) => setEnabled(r, on)}
            />
            <RowActions
              label={m.row_menu_aria({ name: r.name })}
              items={[
                ...(i > 0
                  ? [
                      {
                        label: m.rules_up_item(),
                        ariaLabel: m.rules_up_aria({ name: r.name }),
                        icon: ArrowUp,
                        onselect: () => move(r, -1, "row"),
                      },
                    ]
                  : []),
                ...(i < rules.length - 1
                  ? [
                      {
                        label: m.rules_down_item(),
                        ariaLabel: m.rules_down_aria({ name: r.name }),
                        icon: ArrowDown,
                        onselect: () => move(r, 1, "row"),
                      },
                    ]
                  : []),
                {
                  label: m.rules_duplicate_item(),
                  ariaLabel: m.rules_duplicate_aria({ name: r.name }),
                  icon: Copy,
                  onselect: () => duplicate(r),
                },
                {
                  label: m.rules_delete_item(),
                  ariaLabel: m.rules_delete_aria({ name: r.name }),
                  icon: Trash2,
                  tone: "negative",
                  onselect: () => removeRule(r),
                },
              ]}
            >
              {#snippet primary()}<IconButton
                  icon={Pencil}
                  size="sm"
                  label={m.rules_edit_aria({ name: r.name })}
                  onclick={() => editRule(r)}
                />{/snippet}
            </RowActions>
          </div>
        </li>
      {/each}
    </ol>
  {/if}
  <p class="fp-sr" role="status" aria-live="polite">{announce}</p>
</div>

<RuleDialog bind:open={editOpen} rule={editTarget} onsaved={load} />
<RulesApplyDialog bind:open={applyOpen} onapplied={load} />
<Dialog
  bind:open={deleteOpen}
  tone="danger"
  title={m.rules_delete_title({ name: deleteTarget?.name ?? "" })}
  description={m.rules_delete_text()}
  confirmLabel={m.rules_delete_confirm()}
  onconfirm={confirmDelete}
/>

<style>
  .rules {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .hint {
    margin: 0;
  }
  .list {
    display: flex;
    flex-direction: column;
  }
  .rule {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr) auto;
    gap: var(--space-3);
    align-items: start;
    padding: var(--space-3) var(--space-2);
    border-radius: var(--radius-md);
  }
  .rule + .rule {
    border-top: 1px solid var(--line);
  }
  .rule:focus-visible {
    outline: none;
    box-shadow: var(--focus-ring);
  }
  .rule.off .main {
    opacity: 0.6;
  }
  .pos {
    color: var(--ink-muted);
    font-weight: 700;
    line-height: 24px;
    text-align: right;
  }
  .main {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
  .title {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-2);
    line-height: 24px;
  }
  .name {
    overflow-wrap: anywhere;
  }
  .line {
    margin: 0;
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-1) var(--space-2);
  }
  .broken {
    display: flex;
    gap: var(--space-1);
    align-items: center;
    margin: 0;
    color: var(--warning);
  }
  .controls {
    display: flex;
    align-items: center;
    gap: 2px;
  }
</style>
