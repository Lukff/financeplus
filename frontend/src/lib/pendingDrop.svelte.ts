/**
 * A statement dropped on the window while another screen was open: the overlay keeps the file and
 * the chosen account here, and the importer takes it from here once it opens.
 */
export interface DroppedStatement {
  name: string;
  /** The content in base64, wherever the drop came from. */
  read: () => Promise<string>;
}

class PendingDrop {
  file = $state.raw<DroppedStatement | null>(null);
  accountId = $state(0);

  /** Hands the file over (once) and forgets it. */
  take(): { file: DroppedStatement; accountId: number } | null {
    if (!this.file) return null;
    const out = { file: this.file, accountId: this.accountId };
    this.file = null;
    this.accountId = 0;
    return out;
  }
}

export const pendingDrop = new PendingDrop();
