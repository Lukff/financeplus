/** Opens the installment plan dialog from anywhere (a register badge, a statement row, the details). */
class PlanDialogState {
  open = $state(false);
  planId = $state(0);

  show(planId: number) {
    this.planId = planId;
    this.open = true;
  }
}

export const planDialog = new PlanDialogState();
