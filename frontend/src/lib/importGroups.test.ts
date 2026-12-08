import { describe, expect, it } from "vitest";
import type { ImportPlanLine, TagNode } from "$bindings";
import {
  flagsFor,
  importGroups,
  likelyTags,
  noChoice,
  withChoice,
  type GroupingState,
  type LineOutcome,
} from "./importGroups";

const line = (index: number, description: string, status = "new") =>
  ({ index, description, cleanedName: "", status }) as ImportPlanLine;

function state(lines: ImportPlanLine[], extra: Partial<GroupingState> = {}): GroupingState {
  return { lines, order: lines.map((l) => l.index), counterparts: {}, payeeChoices: {}, ...extra };
}

const shape = (s: GroupingState) => importGroups(s).map((g) => [g.kind, g.indices]);

describe("importGroups", () => {
  it("places each line in the first rule that fits and leaves out the imported ones", () => {
    const lines = [
      line(0, "Padaria", "duplicate"),
      line(1, "Padaria", "possible_duplicate"),
      line(2, "Fatura", "transfer_pair"),
      line(3, "Pix"),
      line(4, "Padaria"),
      line(5, "padaria"),
    ];
    expect(shape(state(lines, { counterparts: { 3: 9 } }))).toEqual([
      ["payee", [4, 5]],
      ["transfer", [3]],
      ["possible_duplicate", [1]],
      ["transfer_pair", [2]],
    ]);
  });

  it("groups by the chosen payee over the description, biggest first, single ones last", () => {
    const lines = [line(0, "A 1"), line(1, "B"), line(2, "B"), line(3, "A 2"), line(4, "A 3"), line(5, "C")];
    const payee = { selection: { id: 1, name: "Loja A" }, remember: false };
    const groups = importGroups(state(lines, { payeeChoices: { 0: payee, 3: payee, 4: payee } }));
    expect(groups.map((g) => [g.kind, g.name, g.indices])).toEqual([
      ["payee", "Loja A", [0, 3, 4]],
      ["payee", "B", [1, 2]],
      ["loose", "", [5]],
    ]);
  });
});

describe("flagsFor", () => {
  const create = (...tagIds: number[]): LineOutcome => ({ action: "create", counterpartId: 0, tagIds });

  it("points out the lines that differ from most and those with nothing proposed", () => {
    const outcomes = new Map([
      [0, create(1)],
      [1, create(1)],
      [2, create(2)],
      [3, create()],
    ]);
    expect([...flagsFor("payee", outcomes)]).toEqual([
      [2, "different"],
      [3, "empty"],
    ]);
  });

  it("does not compare lines in a group that mixes payees", () => {
    const outcomes = new Map([
      [0, create(1)],
      [1, create(2)],
      [2, { action: "skip", counterpartId: 0, tagIds: [] } as LineOutcome],
    ]);
    expect(flagsFor("loose", outcomes).size).toBe(0);
  });
});

describe("withChoice", () => {
  const tag = (id: number, rootId: number) => ({ id, rootId, name: `t${id}`, children: [] }) as unknown as TagNode;
  // 1 and 2 share a tree; 3 is of another one.
  const tree = [{ ...tag(1, 1), children: [tag(2, 1)] }, tag(3, 3)] as TagNode[];
  const line: LineOutcome = { action: "create", counterpartId: 0, tagIds: [1] };

  it("replaces only the tag of the same tree", () => {
    expect(withChoice(line, { ...noChoice, tagIds: [2] }, tree).tagIds).toEqual([2]);
    expect(withChoice(line, { ...noChoice, tagIds: [3] }, tree).tagIds).toEqual([1, 3]);
  });

  it("drops the tags of a line that becomes a transfer and brings none back for an ordinary one", () => {
    const transfer = withChoice(line, { ...noChoice, counterpartId: 7 }, tree);
    expect(transfer).toEqual({ action: "create", counterpartId: 7, tagIds: [] });
    expect(withChoice(transfer, { ...noChoice, counterpartId: 0 }, tree).counterpartId).toBe(0);
  });

  it("leaves a line that is not created alone, except to skip it", () => {
    const matched: LineOutcome = { action: "match", counterpartId: 0, tagIds: [] };
    expect(withChoice(matched, { ...noChoice, tagIds: [3] }, tree)).toBe(matched);
    expect(withChoice(line, { ...noChoice, skip: true }, tree).action).toBe("skip");
  });

  it("offers the group's most frequent tags", () => {
    expect(likelyTags([line, { ...line, tagIds: [3] }, { ...line, tagIds: [3] }])).toEqual([3, 1]);
  });
});
