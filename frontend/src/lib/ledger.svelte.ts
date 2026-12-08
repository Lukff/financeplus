import { setActiveCurrency } from "./currency";
import { logFailure } from "./logFailure";
import { errorMessage } from "$lib/errors";
import { LedgerService, ScheduleService } from "$bindings";
import { accountState } from "$lib/accounts.svelte";
import { budgetAlerts } from "$lib/budgetAlerts.svelte";
import { preferences } from "$lib/preferences.svelte";
import { syncStatus } from "$lib/sync.svelte";
import { tagState } from "$lib/tags.svelte";
import { toasts } from "$lib/toasts.svelte";
import { m } from "$lib/paraglide/messages";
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

  /** Active main currency of the open ledger (defaults to BRL when none is open). */
  get currency(): string {
    return this.current?.currency || "BRL";
  }

  async init() {
    this.current = await LedgerService.Current();
    setActiveCurrency(this.current?.currency ?? "BRL");
    if (this.current) await preferences.load(this.current.id);
    this.ready = true;
  }

  async refresh() {
    this.ledgers = (await LedgerService.List()) ?? [];
  }

  /** The password of the open livro changed through sync: pick up `hasPassword` without remounting the screens. */
  async refreshCurrent() {
    this.current = await LedgerService.Current();
    setActiveCurrency(this.current?.currency ?? "BRL");
    await this.refresh();
  }

  async open(id: string, password = "") {
    accountState.reset(); // never show the previous ledger's accounts
    tagState.reset();
    reportSetState.reset();
    budgetAlerts.reset();
    syncStatus.reset();
    preferences.reset();
    this.current = await LedgerService.Open(id, password);
    setActiveCurrency(this.current.currency);
    if (this.current.passwordLost) {
      // A synced ledger keeps its marker: the folder file confirms the password at the next sync.
      const name = this.current.name;
      const title = this.current.hasPassword
        ? m.ledger_password_lost_synced_notice({ name })
        : m.ledger_password_lost_notice({ name });
      toasts.push({ title, tone: "neutral", timeout: 0 });
    }
    await preferences.load(this.current.id); // before the screens: no flash of the wrong theme or width
    void syncStatus.refresh();
    // The 12-month horizon of the scheduled transactions moves on; the call writes only if something is due.
    ScheduleService.TopUp().catch(logFailure);
  }

  /**
   * Creates a ledger and opens it, like the "create" flow of the picker. With a password the ledger is
   * protected before it opens; if that fails (no keyring here) it still opens, without one, and the
   * error is shown.
   */
  async create(name: string, password = "", currency = "", look = { color: "", icon: "" }) {
    const created = await LedgerService.Create(name, currency, look.color, look.icon);
    if (password) {
      try {
        await LedgerService.SetPassword(created.id, password);
      } catch (error) {
        password = "";
        toasts.push({ title: m.ledger_create_password_failed(), detail: errorMessage(error), tone: "error" });
      }
    }
    await this.open(created.id, password);
    return created;
  }

  async setLook(look: { color: string; icon: string }) {
    const id = this.current?.id;
    if (!id) return;
    const updated = await LedgerService.SetLook(id, look.color, look.icon);
    if (this.current?.id !== id) return; // closed or switched while saving
    this.current = updated;
    void syncStatus.refresh(); // the write raises no ledger-changed event
  }

  async rename(id: string, name: string) {
    const renamed = await LedgerService.Rename(id, name);
    await this.refresh();
    return renamed;
  }

  /** Gives a ledger a password, kept in this computer's keyring (an app lock: the file is not encrypted). */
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

  /** Turns asking for the password on this computer on or off; off needs the current password. */
  async setAskPassword(id: string, ask: boolean, current = "") {
    const updated = await LedgerService.SetAskPassword(id, ask, current);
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
    setActiveCurrency(this.current?.currency ?? "BRL");
    if (this.current) await preferences.load(this.current.id); // the received file may carry other preferences
    this.generation++;
    await syncStatus.refresh();
  }

  /** "Switch ledger": closes the open ledger and goes back to the picker. */
  async close() {
    await LedgerService.Close();
    this.current = null;
    setActiveCurrency("BRL");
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
