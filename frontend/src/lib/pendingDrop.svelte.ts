/**
 * A statement dropped on the window while another screen was open (UX1-S15, door 4): the overlay
 * keeps the file and the chosen account here, and the importer takes it from here once it opens.
 */
class PendingDrop {
  file = $state.raw<File | null>(null);
  accountId = $state(0);

  /** Hands the file over (once) and forgets it. */
  take(): { file: File; accountId: number } | null {
    if (!this.file) return null;
    const out = { file: this.file, accountId: this.accountId };
    this.file = null;
    this.accountId = 0;
    return out;
  }
}

export const pendingDrop = new PendingDrop();
