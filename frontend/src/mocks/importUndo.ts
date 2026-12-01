// The mock side of what undoing an import batch has to do (bookkeeping.PreviewUndo).

import type { ImportHost, LinkRecord } from "./imports";

/** What the undo reads of a stored batch and of its lines. */
interface UndoBatch {
  id: number;
  accountId: number;
  undoneAt: string;
}

interface UndoLine {
  batchId: number;
  amount: number;
  date: string;
  description: string;
  outcome: string;
  transactionId: number;
  assignedPayeeId: number;
  assignedTagIds: number[];
  assignedCounterpartId: number;
  link?: LinkRecord;
}

export interface UndoPlan {
  batch: UndoBatch;
  /** Transactions the batch created. */
  created: number[];
  /** Active batches that linked one of them; they block the undo. */
  later: number[];
  reconciled: number;
  edited: number;
  retagged: number;
  transferred: number;
  linkChanged: number;
  /** Lines matched to an entry that still exists; the undo only drops those links. */
  matched: number;
  revert: { txId: number; link: LinkRecord }[];
}

export const needsConfirmation = (p: UndoPlan) => p.edited + p.retagged + p.transferred + p.linkChanged > 0;

export function planImportUndo<B extends UndoBatch>(
  b: B,
  batches: readonly UndoBatch[],
  all: readonly UndoLine[],
  host: Pick<ImportHost, "transaction" | "rootId">,
): UndoPlan & { batch: B } {
  const id = b.id;
  const active = new Set(batches.filter((x) => !x.undoneAt).map((x) => x.id));
  const lines = all.filter((l) => l.batchId === id);
  const created = lines
    .filter(
      (l) => l.outcome === "created" && l.transactionId && host.transaction(l.transactionId)?.importBatchId === id,
    )
    .map((l) => l.transactionId);
  const later = [
    ...new Set(
      all
        .filter(
          (l) =>
            l.batchId !== id && active.has(l.batchId) && l.outcome === "created" && created.includes(l.transactionId),
        )
        .map((l) => l.batchId),
    ),
  ].sort((x, y) => x - y);
  const p = {
    batch: b,
    created,
    later,
    reconciled: 0,
    edited: 0,
    retagged: 0,
    transferred: 0,
    linkChanged: 0,
    matched: lines.filter((l) => l.outcome === "matched" && l.transactionId && host.transaction(l.transactionId))
      .length,
    revert: [] as { txId: number; link: LinkRecord }[],
  };
  for (const l of lines) {
    if (l.outcome !== "created" || !l.transactionId) continue;
    const t = host.transaction(l.transactionId);
    if (!t) continue;
    if (t.importBatchId === id) {
      const real = (x: { accountType: string }) => x.accountType === "asset" || x.accountType === "liability";
      // The other account the import itself chose is not a later transfer.
      const cp = l.assignedCounterpartId;
      if (t.splits.some((x) => x.reconciled)) p.reconciled++;
      if (t.splits.some((x) => x.accountId !== b.accountId && real(x) && x.accountId !== cp)) p.transferred++;
      const tagsNow = [...new Set(t.splits.flatMap((x) => x.tagIds))].sort((x, y) => x - y);
      const given = [...l.assignedTagIds].sort((x, y) => x - y);
      if (tagsNow.length !== given.length || tagsNow.some((x, i) => x !== given[i])) p.retagged++;
      const root = host.rootId(l.amount > 0 ? "income" : "expense");
      // A discount recorded for a plan has the plan's own Expenses account, not the root.
      const own = t.planId !== 0 && t.planNo === 0;
      const edited =
        t.date !== l.date ||
        t.time !== "" ||
        t.description !== l.description ||
        t.payeeId !== l.assignedPayeeId ||
        t.notes !== "" ||
        t.splits.length !== 2 ||
        t.splits.some((x) =>
          x.accountId === b.accountId
            ? x.raw !== l.amount
            : cp && x.accountId === cp
              ? x.raw !== -l.amount
              : !real(x) && (cp !== 0 || (!own && x.accountId !== root)),
        );
      if (edited) p.edited++;
      continue;
    }
    // A transfer link: put the moved split back unless it changed since.
    const moved = t.splits.find(
      (x) => x.accountId === b.accountId && x.raw === l.amount && (!l.link || x.id === l.link.splitId),
    );
    if (!moved || t.splits.length !== 2) {
      p.linkChanged++;
      continue;
    }
    if (moved.reconciled) {
      p.reconciled++;
      continue;
    }
    const back = l.link?.previousAccountId || host.rootId(l.amount < 0 ? "income" : "expense");
    p.revert.push({
      txId: l.transactionId,
      link: {
        splitId: moved.id,
        previousAccountId: back,
        previousTagIds: l.link?.previousTagIds ?? [],
        previousPayeeId: l.link?.previousPayeeId ?? 0,
      },
    });
  }
  return p;
}
