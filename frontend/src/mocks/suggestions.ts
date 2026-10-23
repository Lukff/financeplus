// An in-memory port of the history suggestions (internal/categorize/suggest.go, M2-S8/S11): the same
// sources, order, thresholds and tie-breaks, enough to run the import review in a plain browser.

import { foldName } from "../lib/payees";

export const HIGH_MIN_SUPPORT = 3;
export const HIGH_MIN_SHARE = 0.8;
export const MIN_SIMILARITY = 0.5;
export const HIGH_MIN_SIMILARITY = 0.8;
const COMMON_TOKEN_MIN_DOCS = 50;
const COMMON_TOKEN_SHARE = 0.05;

export interface HistoryEntry {
  description: string;
  payeeId: number;
  /** The tags of the split (the host only hands over tags that still exist), at most one per tree. */
  tagIds: number[];
}

export interface Suggestion {
  tagId: number;
  source: "" | "rule" | "payee" | "history";
  confidence: "" | "high" | "low";
  ruleId: number;
  ruleName: string;
  support: number;
  total: number;
}

export const noSuggestion = (): Suggestion => ({ tagId: 0, source: "", confidence: "", ruleId: 0, ruleName: "", support: 0, total: 0 });

interface Tally {
  tag: number;
  count: number;
  last: number;
}

/** The tags of a set of past transactions (`entries` of them in all). */
interface Tallies {
  entries: number;
  tags: Tally[];
}

interface Doc extends Tallies {
  tokens: string[];
  weights: number;
}

const STOP_WORDS = new Set(["de", "da", "do", "das", "dos", "e", "em", "no", "na", "nos", "nas", "a", "o", "as", "os", "para", "pelo", "pela", "por", "com"]);

/** The same reading as categorize.Tokens: folded, split, no numbers, no one-letter pieces, no function words; sorted, distinct. */
export function tokens(description: string): string[] {
  const out = new Set<string>();
  for (const p of foldName(description).split(/[^\p{L}\p{N}]+/u)) {
    if ([...p].length < 2 || STOP_WORDS.has(p) || /^\p{N}+$/u.test(p)) continue;
    out.add(p);
  }
  return [...out].sort();
}

function addTally(ts: Tallies, tagIds: readonly number[], pos: number) {
  ts.entries++;
  for (const tag of tagIds) {
    const t = ts.tags.find((x) => x.tag === tag);
    if (t) {
      t.count++;
      t.last = pos;
    } else {
      ts.tags.push({ tag, count: 1, last: pos });
      ts.tags.sort((a, b) => a.tag - b.tag);
    }
  }
}

/** Indexes the history (oldest first) and suggests for lines, like categorize.Suggester. */
export function createSuggester(history: readonly HistoryEntry[]) {
  const byPayee = new Map<number, Tallies>();
  const docs: Doc[] = [];
  const byKey = new Map<string, number>();
  const index = new Map<string, number[]>();
  history.forEach((h, pos) => {
    if (h.tagIds.length === 0) return;
    if (h.payeeId) {
      if (!byPayee.has(h.payeeId)) byPayee.set(h.payeeId, { entries: 0, tags: [] });
      addTally(byPayee.get(h.payeeId)!, h.tagIds, pos);
    }
    const toks = tokens(h.description);
    if (toks.length === 0) return;
    const key = toks.join(" ");
    let i = byKey.get(key);
    if (i === undefined) {
      i = docs.length;
      byKey.set(key, i);
      docs.push({ tokens: toks, weights: 0, entries: 0, tags: [] });
      for (const t of toks) {
        if (!index.has(t)) index.set(t, []);
        index.get(t)!.push(i);
      }
    }
    addTally(docs[i], h.tagIds, pos);
  });
  const n = docs.length;
  const idf = new Map<string, number>();
  const common = new Set<string>();
  for (const [t, ds] of index) {
    idf.set(t, Math.log(1 + n / ds.length));
    if (ds.length > COMMON_TOKEN_MIN_DOCS && ds.length > COMMON_TOKEN_SHARE * n) common.add(t);
  }
  const weight = (t: string) => idf.get(t) ?? Math.log(1 + n);
  const weightOf = (toks: string[]) => toks.reduce((s, t) => s + weight(t), 0);
  for (const d of docs) d.weights = weightOf(d.tokens);

  function similarity(toks: string[], lineWeight: number, d: Doc): number {
    let shared = 0;
    let i = 0;
    let j = 0;
    while (i < toks.length && j < d.tokens.length) {
      if (toks[i] === d.tokens[j]) {
        shared += weight(toks[i]);
        i++;
        j++;
      } else if (toks[i] < d.tokens[j]) i++;
      else j++;
    }
    const union = lineWeight + d.weights - shared;
    return union <= 0 ? 0 : shared / union;
  }

  function fromPayee(ts: Tallies): Suggestion {
    const total = ts.entries;
    let best = ts.tags[0];
    for (const t of ts.tags) {
      if (t.count > best.count || (t.count === best.count && t.last > best.last)) best = t;
    }
    const high = best.count >= HIGH_MIN_SUPPORT && best.count >= HIGH_MIN_SHARE * total;
    return { ...noSuggestion(), tagId: best.tag, source: "payee", confidence: high ? "high" : "low", support: best.count, total };
  }

  function fromDescription(description: string): Suggestion {
    const toks = tokens(description);
    if (toks.length === 0 || n === 0) return noSuggestion();
    const cands = new Set<number>();
    for (const t of toks) if (!common.has(t)) for (const d of index.get(t) ?? []) cands.add(d);
    if (cands.size === 0) return noSuggestion();
    const lineWeight = weightOf(toks);
    const scores = new Map<number, { tag: number; score: number; support: number; strong: number; last: number }>();
    let total = 0;
    let sum = 0;
    for (const d of [...cands].sort((a, b) => a - b)) {
      const sim = similarity(toks, lineWeight, docs[d]);
      if (sim < MIN_SIMILARITY) continue;
      total += docs[d].entries;
      sum += sim * docs[d].entries;
      for (const t of docs[d].tags) {
        let sc = scores.get(t.tag);
        if (!sc) scores.set(t.tag, (sc = { tag: t.tag, score: 0, support: 0, strong: 0, last: -1 }));
        sc.score += sim * t.count;
        sc.support += t.count;
        if (sim >= HIGH_MIN_SIMILARITY) sc.strong += t.count;
        if (t.last > sc.last) sc.last = t.last;
      }
    }
    if (scores.size === 0) return noSuggestion();
    let best: ReturnType<typeof scores.get> = undefined;
    for (const sc of scores.values()) {
      if (
        !best ||
        sc.score > best.score ||
        (sc.score === best.score && (sc.support > best.support || (sc.support === best.support && (sc.last > best.last || (sc.last === best.last && sc.tag < best.tag)))))
      ) {
        best = sc;
      }
    }
    const high = best!.strong >= HIGH_MIN_SUPPORT && best!.score >= HIGH_MIN_SHARE * sum;
    return { ...noSuggestion(), tagId: best!.tag, source: "history", confidence: high ? "high" : "low", support: best!.support, total };
  }

  /** The rules' first tag, then the payee's history, then the description's. */
  function suggest(rules: { tagIds: number[]; tagRuleIds: number[] }, line: { description: string; payeeId: number }): Suggestion {
    if (rules.tagIds.length > 0) return { ...noSuggestion(), tagId: rules.tagIds[0], source: "rule", confidence: "high", ruleId: rules.tagRuleIds[0] };
    const ts = line.payeeId ? byPayee.get(line.payeeId) : undefined;
    if (ts && ts.tags.length > 0) return fromPayee(ts);
    return fromDescription(line.description);
  }

  return { suggest };
}
