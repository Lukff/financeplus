import { describe, expect, it } from "vitest";
import type { Rule, TagNode } from "$bindings";
import {
  emptyForm,
  formFromRule,
  hasCondition,
  inputFromForm,
  isBroken,
  mayContinue,
  moveTarget,
  reorder,
  ruleTreeClash,
} from "./rules";

const tag = (id: number, rootId: number, name: string, children: TagNode[] = []): TagNode => ({
  id,
  parentId: id === rootId ? 0 : rootId,
  rootId,
  name,
  path: name,
  colorSlot: 0,
  ownColorSlot: 0,
  hidden: false,
  usage: 0,
  totalUsage: 0,
  children,
});
const tree = [tag(1, 1, "Mercado", [tag(3, 1, "Feira")]), tag(2, 2, "Transporte"), tag(10, 10, "Recorrente")];

describe("rule form", () => {
  it("sends the single tags field as tagIds", () => {
    const f = {
      ...emptyForm(),
      name: "Mercado",
      description: "  super  ",
      tagIds: [10, 1],
      setPayee: { id: 4, name: "X" },
    };
    const input = inputFromForm(f);
    expect(input.conditions.descriptionOp).toBe("contains");
    expect(input.conditions.description).toBe("super");
    expect(input.actions).toEqual({ tagIds: [10, 1], payeeId: 4, counterpartId: 0 });
  });

  it("sends only the actions of the chosen kind, never continuing with a transfer", () => {
    const f = { ...emptyForm(), name: "x", tagIds: [10], setPayee: { id: 4, name: "X" }, counterpartId: 7 };
    expect(inputFromForm(f).actions).toEqual({ tagIds: [10], payeeId: 4, counterpartId: 0 });
    const transfer = { ...f, action: "transfer" as const, continue: true };
    expect(inputFromForm(transfer).actions).toEqual({ tagIds: [], payeeId: 0, counterpartId: 7 });
    expect(inputFromForm(transfer).continue).toBe(false);
    expect(mayContinue({ ...transfer, setPayee: null })).toBe(false);
  });

  it("drops a description condition without text, and continue when it would add no tags", () => {
    const f = { ...emptyForm(), name: "x", description: " ", direction: "out" as const, continue: true, tagIds: [] };
    const input = inputFromForm(f);
    expect(input.conditions.descriptionOp).toBe("");
    expect(input.continue).toBe(false);
    expect(hasCondition(f)).toBe(true);
    expect(hasCondition({ ...emptyForm(), description: "" })).toBe(false);
  });

  it("allows continue for any tags and no payee", () => {
    expect(mayContinue({ action: "classify", tagIds: [10], setPayee: null })).toBe(true);
    expect(mayContinue({ action: "classify", tagIds: [1, 2], setPayee: null })).toBe(true);
    expect(mayContinue({ action: "classify", tagIds: [10], setPayee: { id: 1, name: "a" } })).toBe(false);
    expect(mayContinue({ action: "classify", tagIds: [], setPayee: null })).toBe(false);
  });

  it("spots two tags of one tree", () => {
    expect(ruleTreeClash({ tagIds: [1, 2] }, tree)).toBeUndefined();
    expect(ruleTreeClash({ tagIds: [1, 3] }, tree)?.map((t) => t.id)).toEqual([1, 3]);
  });

  it("round-trips a rule", () => {
    const rule: Rule = {
      id: 3,
      position: 0,
      name: "Pedágio",
      enabled: true,
      continue: false,
      conditions: {
        descriptionOp: "starts_with",
        description: "pedagio",
        payeeId: 5,
        amountMin: 100,
        amountMax: null,
        direction: "out",
        accountId: 7,
      },
      actions: { tagIds: [2, 10], payeeId: 0, counterpartId: 0 },
      payeeName: "Via",
      setPayeeName: "",
      problems: [],
    };
    const f = formFromRule(rule);
    expect(f.tagIds).toEqual([2, 10]);
    expect(f.payee).toEqual({ id: 5, name: "Via" });
    expect(inputFromForm(f).conditions).toEqual(rule.conditions);
    expect(isBroken(rule)).toBe(false);
    expect(isBroken({ problems: ["tag_missing"] })).toBe(true);
    expect(f.action).toBe("classify");
    const transfer = formFromRule({ ...rule, actions: { tagIds: [], payeeId: 0, counterpartId: 8 } });
    expect([transfer.action, transfer.counterpartId]).toEqual(["transfer", 8]);
  });
});

describe("reordering", () => {
  it("moves within bounds only", () => {
    expect(moveTarget(0, -1, 3)).toBeNull();
    expect(moveTarget(2, 1, 3)).toBeNull();
    expect(moveTarget(1, -1, 3)).toBe(0);
    expect(reorder(["a", "b", "c"], 2, 0)).toEqual(["c", "a", "b"]);
    expect(reorder(["a", "b", "c"], 0, 1)).toEqual(["b", "a", "c"]);
  });
});
