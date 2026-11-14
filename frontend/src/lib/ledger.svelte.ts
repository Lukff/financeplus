import { logFailure } from "./logFailure";
import { LedgerService, ScheduleService } from "$bindings";
import { accountState } from "$lib/accounts.svelte";
import { budgetAlerts } from "$lib/budgetAlerts.svelte";
import { preferences } from "$lib/preferences.svelte";
import { syncStatus } from "$lib/sync.svelte";
import { tagState } from "$lib/tags.svelte";
import { reportSetState } from "$lib/reportSets.svelte";
import type { LedgerSummary } from "$bindings";

/**
 * The ledger session as the UI sees it: which ledger is open and the list for the picker.
 * The source of truth is the Go session holder; this mirrors it after each call.
 */
class LedgerState {
  /** False until the first answer from Go, so the picker does not flash while starting. */
  ready = $state(false);
  current = $state.raw<LedgerSummary | null>(null);
  ledgers = $state.raw<LedgerSummary[]>([]);
  /** Bumped when the open ledger's data was replaced under the screens (a receive): they remount. */
  generation = $state(0);

  async init() {
    this.current = await LedgerService.Current();
    if (this.current) await preferences.load(this.current.id);
    this.ready = true;
  }

  async refresh() {
    this.ledgers = (await LedgerService.List()) ?? [];
  }

  async open(id: string, password = "") {
    accountState.reset(); // never show the previous ledger's accounts
    tagState.reset();
    reportSetState.reset();
    budgetAlerts.reset();
    syncStatus.reset();
    preferences.reset();
    this.current = await LedgerService.Open(id, password);
    await preferences.load(this.current.id); // before the screens: no flash of the wrong theme or width
    void syncStatus.refresh();
    // The 12-month horizon of the scheduled transactions moves on; the call writes only if something is due.
    ScheduleService.TopUp().catch(logFailure);
  }

  /** Creates a ledger and opens it, like the "create" flow of the picker. */
  async create(name: string) {
    const created = await LedgerService.Create(name);
    await this.open(created.id);
    return created;
  }

  async rename(id: string, name: string) {
    const renamed = await LedgerService.Rename(id, name);
    await this.refresh();
    return renamed;
  }

  /** Locks a ledger with an open password (an app lock: the file is not encrypted). */
  async setPassword(id: string, password: string) {
    const updated = await LedgerService.SetPassword(id, password);
    await this.refresh();
    return updated;
  }

  async changePassword(id: string, current: string, password: string) {
    const updated = await LedgerService.ChangePassword(id, current, password);
    await this.refresh();
    return updated;
  }

  async removePassword(id: string, current: string) {
    const updated = await LedgerService.RemovePassword(id, current);
    await this.refresh();
    return updated;
  }

  async remove(id: string, confirmName: string) {
    await LedgerService.Delete(id, confirmName);
    await this.refresh();
  }

  /** The open ledger's file was replaced (sync receive): forget what was loaded and reload the screens. */
  async reload() {
    accountState.reset();
    tagState.reset();
    reportSetState.reset();
    budgetAlerts.reset();
    this.current = await LedgerService.Current();
    if (this.current) await preferences.load(this.current.id); // the received file may carry other preferences
    this.generation++;
    await syncStatus.refresh();
  }

  /** "Switch ledger": closes the open ledger and goes back to the picker. */
  async close() {
    await LedgerService.Close();
    this.current = null;
    preferences.reset();
    accountState.reset();
    tagState.reset();
    reportSetState.reset();
    budgetAlerts.reset();
    syncStatus.reset();
    await this.refresh();
  }
}

export const ledgerState = new LedgerState();
