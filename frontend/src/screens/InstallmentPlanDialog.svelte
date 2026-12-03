<script lang="ts">
  import { InstallmentService } from "$bindings";
  import type { PlanItemView, PlanView } from "$bindings";
  import { monthLabel } from "$lib/cards";
  import { errorMessage } from "$lib/errors";
  import { formatBRL, formatDate } from "$lib/format";
  import { m } from "$lib/paraglide/messages";
  import { planDialog } from "$lib/planDialog.svelte";
  import { registerPath } from "$lib/register";
  import { router } from "$lib/router.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Menu from "$lib/components/Menu.svelte";
  import TextLink from "$lib/components/TextLink.svelte";
  import Ban from "@lucide/svelte/icons/ban";
  import Ruler from "@lucide/svelte/icons/ruler";
  import Dialog from "$lib/components/Dialog.svelte";
  import AnticipateDialog from "./AnticipateDialog.svelte";
  import EditInstallmentsDialog from "./EditInstallmentsDialog.svelte";
  import ResizePlanDialog from "./ResizePlanDialog.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Amount from "$lib/components/Amount.svelte";

  let loaded = $state.raw<PlanView | null>(null);
  // Only the plan being asked for: the one opened before, or a late answer about it, is never shown.
  const plan = $derived(loaded?.id === planDialog.planId ? loaded : null);
  let error = $state("");
  let anticipateOpen = $state(false);
  let editOpen = $state(false);
  let resizeOpen = $state(false);
  let cancelOpen = $state(false);
  let detachOpen = $state(false);
  let detachTarget = $state.raw<PlanItemView | null>(null);

  async function load() {
    const id = planDialog.planId;
    error = "";
    try {
      const answer = await InstallmentService.Plan(id);
      if (id === planDialog.planId) loaded = answer;
    } catch (e) {
      if (id !== planDialog.planId) return;
      loaded = null;
      error = errorMessage(e);
    }
  }

  $effect(() => {
    if (planDialog.open && planDialog.planId) load();
  });

  const forecast = $derived((plan?.installments ?? []).filter((i) => i.forecast));
  const canChangeFuture = $derived(forecast.length > 0);

  /** The register and statements reload after any change, and so does this dialog. */
  async function changed(title: string) {
    toasts.push({ title, tone: "success" });
    await load();
  }

  function viewRegister() {
    if (!plan) return;
    planDialog.open = false;
    router.go(registerPath(plan.cardId, { planId: plan.id }));
  }

  async function cancelRemaining() {
    if (!plan) return false;
    try {
      await InstallmentService.CancelRemaining(plan.id);
      await changed(m.toast_inst_cancelled());
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }

  function askDetach(item: PlanItemView) {
    detachTarget = item;
    detachOpen = true;
  }

  async function detach() {
    if (!detachTarget) return false;
    try {
      const left = await InstallmentService.Detach(detachTarget.transactionId);
      toasts.push({ title: m.toast_inst_detached(), tone: "success" });
      if (!left) planDialog.open = false;
      else await load();
    } catch (e) {
      error = errorMessage(e);
      return false;
    }
  }
</script>

<Dialog
  bind:open={planDialog.open}
  xwide
  title={plan ? m.inst_plan_title({ name: plan.description }) : m.inst_details_title()}
>
  {#if error}<p class="fp-hint fp-hint--error" role="alert">{error}</p>{/if}
  {#if plan}
    <div class="summary" data-testid="plan-summary">
      <span>{m.inst_plan_summary({ count: String(plan.count), total: formatBRL(plan.total) })}</span>
      <span data-testid="plan-paid">{m.inst_paid({ amount: formatBRL(plan.paid) })}</span>
      <span data-testid="plan-left">{m.inst_left({ amount: formatBRL(plan.left) })}</span>
      {#if plan.discountTotal > 0}<span data-testid="plan-discount"
          >{m.inst_discount_total({ amount: formatBRL(plan.discountTotal) })}</span
        >{/if}
    </div>
    {#if plan.ended}<p class="fp-hint">{m.inst_ended()}</p>{/if}

    <table class="fp-htable" aria-label={m.inst_details_title()}>
      <thead>
        <tr>
          <th>{m.inst_col_no()}</th>
          <th>{m.inst_col_date()}</th>
          <th>{m.inst_col_month()}</th>
          <th class="fp-num">{m.inst_col_amount()}</th>
          <th>{m.inst_col_state()}</th>
          <th></th>
        </tr>
      </thead>
      <tbody>
        {#each plan.installments ?? [] as it (it.transactionId)}
          <tr data-testid="plan-row-{it.no}">
            <td>{it.no}/{plan.count}</td>
            <td class="fp-tnum">{formatDate(it.date)}</td>
            <td>{it.month ? monthLabel(it.month) : ""}</td>
            <td class="fp-num"><Amount value={it.amount} /></td>
            <td>
              {#if it.forecast}<Badge tone="forecast">{m.inst_state_forecast()}</Badge>{:else}<Badge
                  >{m.inst_state_posted()}</Badge
                >{/if}
            </td>
            <td class="act"
              ><Button
                variant="ghost"
                size="sm"
                onclick={() => askDetach(it)}
                aria-label={m.inst_detach_aria({ no: String(it.no) })}>{m.inst_detach()}</Button
              ></td
            >
          </tr>
        {/each}
      </tbody>
    </table>

    {#if (plan.discounts ?? []).length}
      <h3 class="text-title-3">{m.inst_discounts()}</h3>
      <table class="fp-htable" aria-label={m.inst_discounts()}>
        <tbody>
          {#each plan.discounts ?? [] as it (it.transactionId)}
            <tr>
              <td class="fp-tnum">{formatDate(it.date)}</td>
              <td>{it.description}</td>
              <td class="fp-num"><Amount value={it.amount} /></td>
              <td class="act"
                ><Button variant="ghost" size="sm" onclick={() => askDetach(it)}>{m.inst_detach()}</Button></td
              >
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}

    <div class="fp-dialog-actions">
      <TextLink class="tolist" onclick={viewRegister}>{m.inst_view_register()}</TextLink>
      <Menu
        label={m.inst_more_aria({ name: plan.description })}
        items={[
          { label: m.inst_resize(), icon: Ruler, onselect: () => (resizeOpen = true) },
          ...(canChangeFuture
            ? [{ label: m.inst_cancel(), icon: Ban, tone: "negative" as const, onselect: () => (cancelOpen = true) }]
            : []),
        ]}
      />
      <Button variant="secondary" disabled={!canChangeFuture} onclick={() => (editOpen = true)}
        >{m.inst_edit_next()}</Button
      >
      <Button variant="primary" disabled={!canChangeFuture} onclick={() => (anticipateOpen = true)}
        >{m.inst_anticipate()}</Button
      >
    </div>
  {/if}
</Dialog>

{#if plan}
  <AnticipateDialog bind:open={anticipateOpen} {plan} onchanged={() => changed(m.toast_inst_anticipated())} />
  <EditInstallmentsDialog bind:open={editOpen} {plan} onchanged={() => changed(m.toast_inst_saved())} />
  <ResizePlanDialog bind:open={resizeOpen} {plan} onchanged={() => changed(m.toast_inst_saved())} />
{/if}

<Dialog
  bind:open={cancelOpen}
  tone="danger"
  title={m.inst_cancel_title()}
  description={m.inst_cancel_text()}
  confirmLabel={m.inst_cancel_confirm()}
  onconfirm={cancelRemaining}
/>

<Dialog
  bind:open={detachOpen}
  tone="danger"
  title={m.inst_detach_title()}
  description={m.inst_detach_text()}
  confirmLabel={m.inst_detach_confirm()}
  onconfirm={detach}
/>

<style>
  .summary {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-4);
    font-weight: 600;
  }
  .act {
    text-align: right;
    width: 1%;
    white-space: nowrap;
  }
  :global(.tolist) {
    margin-right: auto;
  }
</style>
