import { SyncService } from "$bindings";

/**
 * Closing a livro (closing it, switching to another, quitting) asks first when it has changes that
 * were never sent. `request` runs the closing action straight away when there is nothing to ask,
 * otherwise it opens the dialog (CloseGuardDialog) and runs the action only after the user decided.
 */
class CloseGuard {
  open = $state(false);
  proceed: (() => void | Promise<void>) | null = null;

  async request(proceed: () => void | Promise<void>): Promise<void> {
    let ask: boolean;
    try {
      ask = await SyncService.ShouldAskOnClose();
    } catch {
      ask = false; // never trap the user in a livro because the question failed
    }
    if (!ask) {
      await proceed();
      return;
    }
    this.proceed = proceed;
    this.open = true;
  }

  /** Runs the closing action the dialog was holding. */
  async finish() {
    const run = this.proceed;
    this.open = false;
    this.proceed = null;
    await run?.();
  }

  cancel() {
    this.open = false;
    this.proceed = null;
  }
}

export const closeGuard = new CloseGuard();
