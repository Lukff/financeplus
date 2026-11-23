import { describe, expect, it } from "vitest";
import { createSuggester, tokens, type HistoryEntry } from "./suggestions";

// The mock port must answer like internal/categorize/suggest.go; these cases mirror its tests.

const many = (description: string, payeeId: number, tagId: number, n: number): HistoryEntry[] =>
  Array.from({ length: n }, () => ({ description, payeeId, tagIds: [tagId] }));
const noRule = { tagIds: [], tagRuleIds: [] };

describe("mock history suggestions", () => {
  it("reads descriptions like categorize.Tokens", () => {
    expect(tokens("Café São João - Parcela 2/6")).toEqual(["cafe", "joao", "parcela", "sao"]);
    expect(tokens("uber*trip uber")).toEqual(["trip", "uber"]);
    expect(tokens("12/05 123")).toEqual([]);
  });

  it("puts rules first, then the payee, then the description", () => {
    const s = createSuggester([...many("MERCADO BOM", 7, 1, 4), ...many("POSTO SHELL", 0, 2, 4)]);
    expect(
      s.suggest({ tagIds: [3, 9], tagRuleIds: [42, 43] }, { description: "POSTO SHELL", payeeId: 7 }),
    ).toMatchObject({ tagId: 3, source: "rule", confidence: "high", ruleId: 42 });
    expect(s.suggest(noRule, { description: "POSTO SHELL", payeeId: 7 })).toMatchObject({
      tagId: 1,
      source: "payee",
      confidence: "high",
      support: 4,
      total: 4,
    });
    expect(s.suggest(noRule, { description: "Posto Shell", payeeId: 0 })).toMatchObject({
      tagId: 2,
      source: "history",
      confidence: "high",
    });
    expect(s.suggest(noRule, { description: "FARMACIA", payeeId: 0 }).tagId).toBe(0);
  });

  it("keeps the thresholds: one example and conflicts are low", () => {
    const one = createSuggester(many("X", 7, 1, 1));
    expect(one.suggest(noRule, { description: "", payeeId: 7 })).toMatchObject({
      confidence: "low",
      support: 1,
      total: 1,
    });
    const conflict = createSuggester([...many("X", 7, 1, 3), ...many("X", 7, 4, 2)]);
    expect(conflict.suggest(noRule, { description: "", payeeId: 7 })).toMatchObject({
      tagId: 1,
      confidence: "low",
      support: 3,
      total: 5,
    });
    const eighty = createSuggester([...many("X", 7, 1, 4), ...many("X", 7, 4, 1)]);
    expect(eighty.suggest(noRule, { description: "", payeeId: 7 }).confidence).toBe("high");
    const lookalike = createSuggester(many("PADARIA PAO QUENTE LTDA", 0, 1, 5));
    expect(lookalike.suggest(noRule, { description: "Padaria Pao Quente", payeeId: 0 })).toMatchObject({
      tagId: 1,
      confidence: "low",
      support: 5,
    });
    expect(lookalike.suggest(noRule, { description: "padaria pão quente ltda", payeeId: 0 }).confidence).toBe("high");
  });

  it("breaks ties by the most recent use", () => {
    const s = createSuggester([
      { description: "LOJA CENTRO", payeeId: 0, tagIds: [3] },
      { description: "LOJA CENTRO", payeeId: 0, tagIds: [1] },
    ]);
    expect(s.suggest(noRule, { description: "loja centro", payeeId: 0 })).toMatchObject({
      tagId: 1,
      confidence: "low",
      support: 1,
      total: 2,
    });
  });

  it("counts a multi-tag transaction once in the totals and once for each tag", () => {
    const history: HistoryEntry[] = Array.from({ length: 4 }, () => ({
      description: "MERCADO BOM",
      payeeId: 7,
      tagIds: [1, 5],
    }));
    const s = createSuggester(history);
    // Tag 1 is carried by every transaction of the payee: a 100% share, not 50% of 8 tag uses.
    expect(s.suggest(noRule, { description: "x", payeeId: 7 })).toMatchObject({
      tagId: 1,
      confidence: "high",
      support: 4,
      total: 4,
    });
    expect(s.suggest(noRule, { description: "mercado bom", payeeId: 0 })).toMatchObject({
      tagId: 1,
      source: "history",
      confidence: "high",
      support: 4,
      total: 4,
    });
  });

  it("ignores history entries without tags", () => {
    const s = createSuggester([{ description: "X", payeeId: 7, tagIds: [] }]);
    expect(s.suggest(noRule, { description: "x", payeeId: 7 }).tagId).toBe(0);
  });
});
