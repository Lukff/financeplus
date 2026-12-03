import { describe, expect, it } from "vitest";
import type { AccountView, ImportPlanLine, TagNode } from "$bindings";
import {
  applyReevaluation,
  forecastsFor,
  initialForecastChoices,
  initialDiscountChoices,
  discountsFor,
  newPlansFor,
  linesToReevaluate,
  type LineAnswer,
  type ReviewState,
  batchIdFromPath,
  bytesToBase64,
  decisionsFor,
  defaultActions,
  displayOrder,
  historyPath,
  initialPayeeChoices,
  initialMainAmounts,
  mainAmountsFor,
  missingAmountCount,
  correctsTags,
  initialTagChoices,
  kindMatches,
  lineRegisterPath,
  lineResult,
  matchesFilter,
  offerKey,
  offeredSuggestion,
  offersRemember,
  payeeKind,
  payeesFor,
  prefilledSuggestion,
  proposedTags,
  resultBadgeTone,
  ruleFormFromLine,
  ruleNames,
  ruleText,
  transferOfferKey,
  transferRuleForm,
  selectedTotal,
  summarize,
  tagsFor,
  tagsKind,
  targetAccounts,
  undoState,
  withSuggested,
  withIncluded,
  withPayee,
  withRemember,
} from "./importing";
import {
  filledByRule,
  initialCounterparts,
  offeredAccount,
  prefilledCounterpartAmounts,
  linksFor,
  shownSide,
  counterpartAmountsFor,
  counterpartAccounts,
  counterpartDirection,
  counterpartsFor,
  withCounterpart,
} from "./importTransfers";
import { registerPath } from "./register";

describe("import history helpers", () => {
  it("round-trips the batch in the history path", () => {
    expect(historyPath()).toBe("/importar?aba=historico");
    expect(historyPath(7)).toBe("/importar?aba=historico&lote=7");
    expect(batchIdFromPath(historyPath(7))).toBe(7);
    expect(batchIdFromPath("/importar?aba=historico")).toBe(0);
    expect(batchIdFromPath("/importar?aba=historico&lote=x")).toBe(0);
  });

  it("names what each past line turned into", () => {
    expect(lineResult({ outcome: "created", linked: false })).toBe("created");
    expect(lineResult({ outcome: "created", linked: true })).toBe("linked");
    expect(lineResult({ outcome: "duplicate", linked: false })).toBe("duplicate");
    expect(lineResult({ outcome: "skipped", linked: false })).toBe("skipped");
    expect(lineResult({ outcome: "matched", linked: false })).toBe("matched");
    expect(resultBadgeTone("matched")).toBe("info");
    expect(resultBadgeTone("created")).toBe("accent");
    expect(resultBadgeTone("linked")).toBe("info");
    expect(resultBadgeTone("skipped")).toBeUndefined();
  });

  it("links created lines to the register, nothing after an undo", () => {
    const batch = { id: 3, accountId: 12, undone: false };
    expect(lineRegisterPath(batch, { outcome: "created", linked: false, transactionId: 9 }, registerPath)).toBe(
      "/contas/12?importacao=3",
    );
    expect(lineRegisterPath(batch, { outcome: "created", linked: true, transactionId: 9 }, registerPath)).toBe(
      "/contas/12",
    );
    expect(lineRegisterPath(batch, { outcome: "skipped", linked: false, transactionId: 9 }, registerPath)).toBe("");
    expect(lineRegisterPath(batch, { outcome: "created", linked: false, transactionId: 0 }, registerPath)).toBe("");
    expect(
      lineRegisterPath(
        { ...batch, undone: true },
        { outcome: "created", linked: false, transactionId: 9 },
        registerPath,
      ),
    ).toBe("");
  });

  it("asks for the extra confirmation only when something changed", () => {
    expect(undoState({ blocked: true, needsConfirmation: false }, true)).toEqual({ allowed: false, confirm: false });
    expect(undoState({ blocked: false, needsConfirmation: false }, false)).toEqual({ allowed: true, confirm: false });
    expect(undoState({ blocked: false, needsConfirmation: true }, false)).toEqual({ allowed: false, confirm: false });
    expect(undoState({ blocked: false, needsConfirmation: true }, true)).toEqual({ allowed: true, confirm: true });
  });
});

const account = (over: Partial<AccountView>): AccountView => ({
  id: 1,
  parentId: 10,
  name: "Conta",
  type: "asset",
  subtype: "bank",
  currency: "BRL",
  placeholder: false,
  hidden: false,
  closed: false,
  root: false,
  depth: 2,
  closingDay: 0,
  dueDay: 0,
  balance: 0,
  total: 0,
  mainBalance: null,
  ...over,
});

const none: ImportPlanLine["payee"] = {
  source: "",
  payeeId: 0,
  name: "",
  aliasId: 0,
  ruleId: 0,
  ruleName: "",
  aliasPattern: "",
  maskedDocument: "",
  bank: "",
};
const noRules: ImportPlanLine["rules"] = { tagIds: [], tagRuleIds: [], rules: [] };
const noSuggestion: ImportPlanLine["suggestion"] = {
  tagId: 0,
  source: "",
  confidence: "",
  ruleId: 0,
  ruleName: "",
  support: 0,
  total: 0,
};
const suggested = (over: Partial<ImportPlanLine["suggestion"]>): ImportPlanLine["suggestion"] => ({
  ...noSuggestion,
  ...over,
});
const proposal = (over: Partial<ImportPlanLine["payee"]>): ImportPlanLine["payee"] => ({ ...none, ...over });

const line = (index: number, over: Partial<ImportPlanLine>): ImportPlanLine => ({
  index,
  date: "2026-03-10",
  time: "",
  amount: -1000,
  mainAmount: null,
  rateDate: "",
  description: `Linha ${index}`,
  externalId: "",
  status: "new",
  defaultAction: "create",
  allowedActions: ["create", "skip"],
  matchTransactionId: 0,
  matchDate: "",
  matchDescription: "",
  matchAccountId: 0,
  transferSides: [],
  payee: none,
  rules: noRules,
  suggestion: noSuggestion,
  transfer: null,
  cleanedName: "",
  forecast: null,
  installmentOffer: null,
  discount: null,
  ...over,
});

const dup = (index: number) => line(index, { status: "duplicate", defaultAction: "", allowedActions: ["skip"] });
const possible = (index: number) =>
  line(index, { status: "possible_duplicate", defaultAction: "skip", allowedActions: ["skip", "create"] });
const pair = (index: number) =>
  line(index, { status: "transfer_pair", amount: 74230, allowedActions: ["create", "link", "skip"] });

describe("bytesToBase64", () => {
  it("round-trips bytes beyond one chunk", () => {
    const bytes = Uint8Array.from({ length: 70_000 }, (_, i) => i % 256);
    const back = Uint8Array.from(atob(bytesToBase64(bytes)), (c) => c.charCodeAt(0));
    expect(back).toEqual(bytes);
  });
});

describe("target accounts", () => {
  const accounts = [
    account({ id: 1, name: "Raiz", root: true, placeholder: true, parentId: 0 }),
    account({ id: 2, name: "Corrente" }),
    account({ id: 3, name: "Poupança", subtype: "savings" }),
    account({ id: 4, name: "Cartão", type: "liability", subtype: "credit_card" }),
    account({ id: 5, name: "Carteira", subtype: "cash" }),
    account({ id: 6, name: "Antiga", closed: true }),
    account({ id: 7, name: "Grupo", placeholder: true }),
    account({ id: 8, name: "Despesas", type: "expense", subtype: "" }),
  ];

  it("lists open real accounts of the right kind first", () => {
    const bank = targetAccounts(accounts, "bank");
    expect(bank.matching.map((a) => a.id)).toEqual([2, 3]);
    expect(bank.other.map((a) => a.id)).toEqual([4, 5]);
    const card = targetAccounts(accounts, "credit_card");
    expect(card.matching.map((a) => a.id)).toEqual([4]);
  });

  it("matches kinds the way the core does", () => {
    expect(kindMatches("bank", account({ subtype: "credit_card", type: "liability" }))).toBe(false);
    expect(kindMatches("credit_card", account({ type: "liability", subtype: "credit_card" }))).toBe(true);
  });
});

describe("review actions", () => {
  const lines = [
    line(0, { date: "2026-03-02" }),
    dup(1),
    possible(2),
    pair(3),
    line(4, { date: "2026-03-20", amount: 500 }),
  ];

  it("sorts newest first and keeps file order within a day", () => {
    expect(displayOrder(lines)).toEqual([4, 1, 2, 3, 0]);
  });

  it("starts with the plan's defaults, duplicates locked out", () => {
    expect(defaultActions(lines)).toEqual({ 0: "create", 1: "skip", 2: "skip", 3: "create", 4: "create" });
  });

  it("includes and excludes only what each status allows", () => {
    const start = defaultActions(lines);
    expect(withIncluded(start, lines, [1, 2], true)).toMatchObject({ 1: "skip", 2: "create" });
    expect(withIncluded(start, lines, [0, 3], false)).toMatchObject({ 0: "skip", 3: "skip" });
  });

  it("sends decisions only for lines that differ from the default", () => {
    const actions = { ...defaultActions(lines), 2: "create" as const, 3: "link" as const, 0: "create" as const };
    expect(decisionsFor(lines, actions)).toEqual([
      { index: 2, action: "create" },
      { index: 3, action: "link" },
    ]);
  });

  it("summarizes what will be created", () => {
    const actions = { ...defaultActions(lines), 3: "link" as const };
    expect(summarize(lines, actions)).toEqual({
      create: 2,
      transfer: 0,
      link: 1,
      match: 0,
      skip: 2,
      inflow: 500,
      outflow: -1000,
    });
  });

  it("counts a matched possible duplicate apart from the lines left out", () => {
    const withMatch = [
      ...lines,
      line(5, { status: "possible_duplicate", defaultAction: "skip", allowedActions: ["skip", "create", "match"] }),
    ];
    const actions = { ...defaultActions(withMatch), 5: "match" as const };
    expect(summarize(withMatch, actions)).toMatchObject({ create: 3, match: 1, skip: 2 });
    expect(decisionsFor(withMatch, actions)).toContainEqual({ index: 5, action: "match" });
    // Including a matched line turns it into a new entry; leaving it out skips it.
    expect(withIncluded(actions, withMatch, [5], true)[5]).toBe("create");
    expect(withIncluded(actions, withMatch, [5], false)[5]).toBe("skip");
  });

  it("filters by status and totals a selection", () => {
    expect(lines.filter((l) => matchesFilter(l, "duplicate")).map((l) => l.index)).toEqual([1]);
    expect(lines.filter((l) => matchesFilter(l, "all"))).toHaveLength(5);
    expect(selectedTotal(lines, new Set([0, 4]))).toBe(-500);
  });
});

describe("transfer sides in the review", () => {
  it("sends the picked transaction of the linked lines only", () => {
    const lines = [line(0, {}), line(1, {}), line(2, {})];
    const actions = { 0: "link", 1: "create", 2: "link" } as const;
    expect(linksFor(lines, actions, { 0: 7, 1: 8 })).toEqual([{ index: 0, transactionId: 7 }]);
  });

  const side = (transactionId: number, accountId: number) => ({
    transactionId,
    accountId,
    date: "2026-03-09",
    description: "Pix enviado",
  });
  const pair = line(0, { status: "transfer_pair", matchTransactionId: 7, transferSides: [side(7, 1), side(8, 2)] });
  const plain = line(1, { transferSides: [side(9, 2)] });

  it("shows a pair's match while no account is chosen, also when the line is left out", () => {
    for (const action of ["create", "skip"] as const)
      expect(shownSide(pair, action, {}, {}, false)).toEqual({ state: "suggested", side: side(7, 1) });
    expect(shownSide(plain, "create", {}, {}, false)).toBeNull();
  });

  it("offers the side of the chosen account, and nothing for an account without one", () => {
    expect(shownSide(plain, "create", { 1: 2 }, {}, false)).toEqual({ state: "offered", side: side(9, 2) });
    expect(shownSide(pair, "create", { 0: 2 }, {}, false)).toEqual({ state: "offered", side: side(8, 2) });
    expect(shownSide(pair, "create", { 0: 3 }, {}, false)).toBeNull();
    expect(shownSide(plain, "create", { 1: 2 }, {}, true)).toBeNull();
    expect(shownSide(plain, "skip", { 1: 2 }, {}, false)).toBeNull();
  });

  it("shows the linked side", () => {
    expect(shownSide(plain, "link", { 1: 2 }, { 1: 9 }, false)).toEqual({ state: "linked", side: side(9, 2) });
    expect(shownSide(pair, "link", {}, {}, false)).toEqual({ state: "linked", side: side(7, 1) });
  });

  it("keeps a linked line linked when it is included again", () => {
    const actions = { 0: "link", 1: "skip" } as const;
    expect(withIncluded(actions, [pair, plain], [0, 1], true)).toEqual({ 0: "link", 1: "create" });
  });
});

describe("payees in the review", () => {
  const lines = [
    line(0, { payee: proposal({ source: "alias", payeeId: 7, name: "Amazon", aliasId: 3, aliasPattern: "amazon" }) }),
    line(1, { payee: proposal({ source: "existing", payeeId: 8, name: "Padaria", aliasPattern: "padaria" }) }),
    line(2, { payee: proposal({ source: "new", name: "Cafe Exemplo", aliasPattern: "cafe exemplo" }) }),
    line(3, {}), // nothing to propose (own money)
  ];

  it("starts from the proposals: new payees are remembered by default, the rest are not", () => {
    const c = initialPayeeChoices(lines);
    expect(c[0]).toEqual({ selection: { id: 7, name: "Amazon" }, remember: false });
    expect(c[1]).toEqual({ selection: { id: 8, name: "Padaria" }, remember: false });
    expect(c[2]).toEqual({ selection: { id: 0, name: "Cafe Exemplo" }, remember: true });
    expect(c[3]).toEqual({ selection: null, remember: false });
    expect(payeeKind(lines[0].payee, c[0])).toBe("alias");
    expect(payeeKind(lines[1].payee, c[1])).toBe("existing");
    expect(payeeKind(lines[2].payee, c[2])).toBe("new");
    expect(payeeKind(lines[3].payee, c[3])).toBeNull();
  });

  it("follows the kind of choice when the payee changes, keeping the user's own toggle while typing a name", () => {
    let c = initialPayeeChoices(lines);
    c = withPayee(c, 0, { id: 9, name: "Outro" });
    expect(c[0].remember).toBe(false);
    expect(payeeKind(lines[0].payee, c[0])).toBe("changed");
    c = withPayee(c, 0, { id: 0, name: "Loja Nova" });
    expect(c[0].remember).toBe(true);
    c = withRemember(c, 0, false);
    c = withPayee(c, 0, { id: 0, name: "Loja Nova 2" });
    expect(c[0].remember).toBe(false);
    c = withPayee(c, 0, null);
    expect(c[0]).toEqual({ selection: null, remember: false });
    expect(withRemember(c, 99, true)).toBe(c);
  });

  it("offers to remember only when there is a payee, a name and it is not what the alias already gives", () => {
    const c = initialPayeeChoices(lines);
    expect(offersRemember(lines[0].payee, c[0])).toBe(false); // already from the alias
    expect(offersRemember(lines[0].payee, withPayee(c, 0, { id: 9, name: "Outro" })[0])).toBe(true);
    expect(offersRemember(lines[1].payee, c[1])).toBe(true);
    expect(offersRemember(lines[2].payee, c[2])).toBe(true);
    expect(offersRemember(lines[3].payee, c[3])).toBe(false);
    expect(offersRemember(lines[2].payee, withPayee(c, 2, null)[2])).toBe(false);
  });

  it("sends the payee only for lines that will be created", () => {
    const c = initialPayeeChoices(lines);
    const actions = { 0: "create", 1: "skip", 2: "create", 3: "create" } as const;
    expect(payeesFor(lines, actions, c)).toEqual([
      { index: 0, payeeId: 7, payeeName: "", remember: false },
      { index: 2, payeeId: 0, payeeName: "Cafe Exemplo", remember: true },
    ]);
    const typed = withPayee(c, 2, { id: 0, name: "  Cafe   Novo " });
    expect(payeesFor(lines, { ...actions }, typed).find((x) => x.index === 2)).toEqual({
      index: 2,
      payeeId: 0,
      payeeName: "Cafe Novo",
      remember: true,
    });
    // A linked line keeps the payee of the transaction it points to: nothing is sent.
    expect(payeesFor(lines, { 0: "link", 1: "skip", 2: "skip", 3: "skip" }, c)).toEqual([]);
  });
});

describe("tags proposed by the rules", () => {
  const ruled = (index: number, tagIds: number[], names: string[]) =>
    line(index, {
      rules: { tagIds, tagRuleIds: tagIds.map(() => 1), rules: names.map((name, i) => ({ id: i + 1, name })) },
    });

  it("starts from the proposal and marks where the tags come from", () => {
    const lines = [ruled(0, [5, 9], ["Mercado", "Saídas"]), ruled(1, [], [])];
    const c = initialTagChoices(lines);
    expect(c).toEqual({ 0: [5, 9], 1: [] });
    expect(tagsKind(lines[0], c[0])).toBe("rule");
    expect(tagsKind(lines[0], [9, 5])).toBe("rule");
    expect(tagsKind(lines[0], [5])).toBe("changed");
    expect(tagsKind(lines[0], [])).toBe("changed");
    expect(tagsKind(lines[1], c[1])).toBeNull();
    expect(tagsKind(lines[1], [3])).toBe("changed");
    expect(ruleNames(lines[0].rules)).toEqual(["Mercado", "Saídas"]);
  });

  it("sends tags only for created lines that have some", () => {
    const lines = [ruled(0, [5], ["A"]), ruled(1, [6], ["B"]), ruled(2, [], [])];
    const actions = { 0: "create", 1: "skip", 2: "create" } as const;
    expect(tagsFor(lines, actions, { 0: [5, 7], 1: [6], 2: [] })).toEqual([{ index: 0, tagIds: [5, 7] }]);
  });

  it("pre-fills a high suggestion, never a low one, and never over a rule's tags", () => {
    const high = line(0, {
      suggestion: suggested({ tagId: 6, source: "payee", confidence: "high", support: 3, total: 3 }),
    });
    const low = line(1, {
      suggestion: suggested({ tagId: 7, source: "history", confidence: "low", support: 1, total: 1 }),
    });
    const withRule = ruled(2, [9], ["Saídas"]);
    withRule.suggestion = suggested({ tagId: 9, source: "rule", confidence: "high", ruleId: 1 });
    const ruleTag = ruled(3, [5], ["Mercado"]);
    ruleTag.suggestion = suggested({ tagId: 5, source: "rule", confidence: "high", ruleId: 1 });
    expect(initialTagChoices([high, low, withRule, ruleTag])).toEqual({ 0: [6], 1: [], 2: [9], 3: [5] });
    expect(prefilledSuggestion(high)).toBe(6);
    expect(prefilledSuggestion(low)).toBe(0);
    expect(prefilledSuggestion(ruleTag)).toBe(0);
    expect(tagsKind(high, [6])).toBe("suggested");
    expect(tagsKind(withRule, [9])).toBe("rule");
    expect(tagsKind(high, [7])).toBe("changed");
    expect(proposedTags(undefined)).toEqual([]);
  });

  // Trees: 5 and 6 are in one tree (5 is the root), 7 and 9 are roots of their own.
  const tn = (id: number, rootId: number): TagNode => ({
    id,
    parentId: id === rootId ? 0 : rootId,
    rootId,
    name: `t${id}`,
    path: `t${id}`,
    colorSlot: 0,
    ownColorSlot: 0,
    hidden: false,
    usage: 0,
    totalUsage: 0,
    children: [],
  });
  const tree = [{ ...tn(5, 5), children: [tn(6, 5)] }, tn(7, 7), tn(9, 9)];

  it("offers a low suggestion while it fits, and accepting never doubles a tree", () => {
    const low = line(1, {
      suggestion: suggested({ tagId: 7, source: "history", confidence: "low", support: 1, total: 1 }),
    });
    const high = line(0, { suggestion: suggested({ tagId: 6, source: "payee", confidence: "high" }) });
    expect(offeredSuggestion(low, [], tree)).toBe(7);
    expect(offeredSuggestion(low, [9], tree)).toBe(7); // other trees combine
    expect(offeredSuggestion(low, [7], tree)).toBe(0); // already chosen
    expect(offeredSuggestion(high, [], tree)).toBe(0);
    const sameTree = line(2, { suggestion: suggested({ tagId: 6, source: "history", confidence: "low" }) });
    expect(offeredSuggestion(sameTree, [5], tree)).toBe(0); // the tree is taken
    expect(offeredSuggestion(low, [], [tn(5, 5)])).toBe(0); // the tag is gone
    expect(withSuggested([9], 7, tree)).toEqual([9, 7]);
    expect(withSuggested([5], 6, tree)).toEqual([5]);
  });

  it("offers a rule only when the tags are corrected", () => {
    const high = line(0, { suggestion: suggested({ tagId: 6, source: "payee", confidence: "high" }) });
    // Changing the proposed tag, or adding a tag where there was none, is a correction.
    expect(correctsTags(high, [6], [7])).toBe(true);
    expect(correctsTags(line(1, {}), [], [5])).toBe(true);
    expect(correctsTags(high, [6], [6, 9])).toBe(true);
    // Removing it, or putting the proposal back, is not.
    expect(correctsTags(high, [6], [])).toBe(false);
    expect(correctsTags(high, [7], [6])).toBe(false);
    // The same tag again (re-picked) is no new correction.
    expect(correctsTags(high, [7], [7])).toBe(false);
  });

  it("prefills the rule from the cleaned name, the chosen tags and the payee", () => {
    const pix = line(0, {
      description: "Transferência enviada pelo Pix - JOAO EXEMPLO - •••.123.456-•• - BANCO",
      cleanedName: "Joao Exemplo",
    });
    const form = ruleFormFromLine(pix, [6, 9], { id: 4, name: "João Exemplo" });
    expect(form).toMatchObject({
      name: "Joao Exemplo",
      descriptionOp: "contains",
      description: "Joao Exemplo",
      tagIds: [6, 9],
      setPayee: { id: 4, name: "João Exemplo" },
      enabled: true,
    });
    // A payee that does not exist yet cannot be named by a rule.
    expect(ruleFormFromLine(pix, [6], { id: 0, name: "Novo" }).setPayee).toBeNull();
    // Without a cleaned name the raw description is used, and the key ignores case and accents.
    const raw = line(1, { description: "  Pagamento   de Boleto ", cleanedName: "" });
    expect(ruleText(raw)).toBe("Pagamento de Boleto");
    expect(offerKey(line(2, { cleanedName: "Café Exemplo" }))).toBe(offerKey(line(3, { cleanedName: "CAFE EXEMPLO" })));
    expect(ruleFormFromLine(line(4, { cleanedName: "x".repeat(300) }), [6], null).name).toHaveLength(80);
  });

  it("labels a payee set by a rule", () => {
    const p = proposal({ source: "rule", payeeId: 4, name: "Escola", ruleId: 2, ruleName: "Escola" });
    const c = initialPayeeChoices([line(0, { payee: p })]);
    expect(c[0].selection).toEqual({ id: 4, name: "Escola" });
    expect(payeeKind(p, c[0])).toBe("rule");
  });
});

describe("transfers between the user's own accounts", () => {
  const accounts = [
    account({ id: 1, name: "Raiz", root: true, placeholder: true, parentId: 0 }),
    account({ id: 2, name: "Nubank" }),
    account({ id: 3, name: "Banco Exemplo" }),
    account({ id: 4, name: "Cartão", type: "liability", subtype: "credit_card" }),
    account({ id: 5, name: "Antiga", closed: true }),
    account({ id: 6, name: "Grupo", placeholder: true }),
    account({ id: 7, name: "Escondida", hidden: true }),
    account({ id: 8, name: "Despesas", type: "expense", subtype: "" }),
  ];

  it("offers the other open, visible real accounts, never the target", () => {
    expect(counterpartAccounts(accounts, 2).map((a) => a.id)).toEqual([3, 4]);
  });

  it("follows the sign of the line: money in came from it, money out went to it", () => {
    expect(counterpartDirection(320000)).toBe("from");
    expect(counterpartDirection(-5000)).toBe("to");
    expect(counterpartDirection(0)).toBe("to");
  });

  const lines = [
    line(0, {
      amount: 320000,
      payee: proposal({ source: "new", name: "Maria", aliasPattern: "maria" }),
      rules: { tagIds: [9], tagRuleIds: [1], rules: [] },
    }),
    line(1, { payee: proposal({ source: "new", name: "Padaria", aliasPattern: "padaria" }) }),
    possible(2),
  ];

  it("sends the account and drops the payee and tags of a transfer, and brings them back when undone", () => {
    const actions = defaultActions(lines);
    const payees = initialPayeeChoices(lines);
    const tags = initialTagChoices(lines);
    const chosen = withCounterpart(withCounterpart({}, 0, 3), 2, 3);
    expect(counterpartsFor(lines, actions, chosen)).toEqual([{ index: 0, accountId: 3 }]); // line 2 is left out
    expect(payeesFor(lines, actions, payees, chosen).map((p) => p.index)).toEqual([1]);
    expect(tagsFor(lines, actions, tags, chosen)).toEqual([]);
    expect(summarize(lines, actions, chosen)).toMatchObject({ create: 2, transfer: 1 });

    const undone = withCounterpart(chosen, 0, 0);
    expect(counterpartsFor(lines, actions, undone)).toEqual([]);
    expect(payeesFor(lines, actions, payees, undone).map((p) => p.index)).toEqual([0, 1]);
    expect(tagsFor(lines, actions, tags, undone)).toEqual([{ index: 0, tagIds: [9] }]);
  });
});

describe("re-evaluating the review after a rule is created from it", () => {
  const ruleAnswer = (index: number, tagId: number, payee?: { id: number; name: string }): LineAnswer => ({
    index,
    rules: { tagIds: [tagId], rules: [{ id: 99, name: "Nova" }] },
    suggestion: suggested({ tagId, source: "rule", confidence: "high", ruleId: 99, ruleName: "Nova" }),
    payee: payee
      ? { source: "rule", payeeId: payee.id, name: payee.name, ruleId: 99, ruleName: "Nova" }
      : { source: "", payeeId: 0, name: "", ruleId: 0, ruleName: "" },
    transfer: null,
  });
  const history = (tagId: number) => suggested({ tagId, source: "history", confidence: "high", support: 3, total: 3 });
  const state = (lines: ImportPlanLine[], over: Partial<ReviewState> = {}): ReviewState => ({
    lines,
    actions: defaultActions(lines),
    counterparts: {},
    tagChoices: initialTagChoices(lines),
    payeeChoices: initialPayeeChoices(lines),
    categories: {},
    declinedTransfers: new Set(),
    ...over,
  });

  it("fills a transfer rule's account only on the new lines the user has not decided", () => {
    const transfer = { accountId: 3, source: "rule", ruleId: 99, ruleName: "Nova" };
    const forecast = { best: { transactionId: 1 } } as unknown as ImportPlanLine["forecast"];
    const lines = [line(0, {}), line(1, {}), line(2, {}), line(3, {}), possible(4), line(5, { forecast })];
    const s = state(lines, {
      actions: { ...defaultActions(lines), 4: "create" },
      tagChoices: { ...initialTagChoices(lines), 2: [7] },
      declinedTransfers: new Set([3]),
    });
    const answers = lines.map((l) => ({ ...ruleAnswer(l.index, 7), rules: noRules, transfer }));
    const r = applyReevaluation(s, answers, 0);
    expect(r.counterparts).toEqual({ 1: 3 });
    expect(r.updated).toEqual([1]);
    // 4 is a possible duplicate and 5 matches a forecast: they take no proposal at all.
    expect(Object.keys(r.transfers)).toEqual(["1", "2", "3"]);
  });

  it("follows the history offer: shown when it comes, gone when a rule takes the line", () => {
    const offered = { accountId: 3, source: "history", ruleId: 0, ruleName: "" };
    const lines = [line(0, {}), line(1, { transfer: offered }), line(2, {})];
    const r = applyReevaluation(state(lines), [ruleAnswer(1, 7), { ...ruleAnswer(2, 7), transfer: offered }], 0);
    expect(r.transfers).toEqual({ 1: null, 2: offered });
    expect(r.counterparts).toEqual({});
  });

  it("picks only lines that will be created as ordinary entries and keep something automatic", () => {
    const lines = [line(0, {}), line(1, {}), dup(2), possible(3), line(4, {}), line(5, {}), pair(6)];
    const s = state(lines, { actions: { ...defaultActions(lines), 1: "skip" }, counterparts: { 4: 12 } });
    // 0 is the line the rule came from, 1 is left out, 2 duplicate, 3 skipped by default, 4 a transfer.
    expect(linesToReevaluate(s, 0).map((t) => t.line.index)).toEqual([5, 6]);
  });

  it("leaves out lines the user edited in both tags and payee", () => {
    const lines = [line(0, {}), line(1, {}), line(2, {}), line(3, {})];
    const s = state(lines, {
      tagChoices: { 0: [], 1: [8], 2: [8], 3: [] },
      payeeChoices: { ...initialPayeeChoices(lines), 2: { selection: { id: 4, name: "Outro" }, remember: false } },
    });
    // 1: tags edited, payee automatic -> still sent; 2: both edited -> out; 3: untouched.
    expect(linesToReevaluate(s, 0).map((t) => t.line.index)).toEqual([1, 3]);
  });

  it("sends the payee the line holds now", () => {
    const lines = [line(0, {}), line(1, { payee: proposal({ source: "existing", payeeId: 5, name: "Padaria" }) })];
    expect(linesToReevaluate(state(lines), 0)).toEqual([{ line: lines[1], payeeId: 5 }]);
  });

  it("gives automatic lines the rule's tags and keeps what the user chose", () => {
    const lines = [line(0, {}), line(1, {}), line(2, {}), line(3, {})];
    const s = state(lines, { tagChoices: { 0: [7], 1: [], 2: [11], 3: [] } });
    const r = applyReevaluation(s, [ruleAnswer(0, 7), ruleAnswer(1, 7), ruleAnswer(2, 7), ruleAnswer(3, 7)], 0);
    expect(r.tagChoices).toEqual({ 0: [7], 1: [7], 2: [11], 3: [7] });
    expect(r.updated).toEqual([1, 3]);
    expect(r.categories[1].rules.rules).toEqual([{ id: 99, name: "Nova" }]);
    expect(tagsKind(r.categories[1], r.tagChoices[1])).toBe("rule");
    // The line the rule came from and the one the user tagged differently keep their own tags and marks.
    expect(r.categories[0]).toBeUndefined();
    expect(r.categories[2]).toBeUndefined();
    expect(tagsKind(lines[2], r.tagChoices[2])).toBe("changed");
  });

  it("replaces an automatic suggestion or older rule tag in the same tree, never a chosen one", () => {
    const suggestedLine = line(1, { suggestion: history(5) }); // history tag 5, tree T
    const olderRule = line(2, {
      rules: { tagIds: [5], tagRuleIds: [1], rules: [{ id: 1, name: "Antiga" }] },
      suggestion: suggested({ tagId: 5, source: "rule", confidence: "high", ruleId: 1 }),
    });
    const chosen = line(3, { suggestion: history(5) });
    const lines = [line(0, {}), suggestedLine, olderRule, chosen];
    const s = state(lines, { tagChoices: { 0: [6], 1: [5], 2: [5], 3: [6] } });
    // The new rule's tag 6 is in the same tree as 5: the core answers with 6 alone for every line.
    const r = applyReevaluation(s, [ruleAnswer(1, 6), ruleAnswer(2, 6), ruleAnswer(3, 6)], 0);
    expect(r.tagChoices[1]).toEqual([6]);
    expect(r.tagChoices[2]).toEqual([6]);
    expect(r.tagChoices[3]).toEqual([6]); // already 6, edited by the user: unchanged
    expect(r.updated).toEqual([1, 2]);
  });

  it("applies the rule's payee only to a payee the user left alone", () => {
    const lines = [
      line(0, {}),
      line(1, { payee: proposal({ source: "new", name: "Padaria Sol", aliasPattern: "padaria sol" }) }),
      line(2, {}),
    ];
    const s = state(lines, {
      payeeChoices: {
        ...initialPayeeChoices(lines),
        2: { selection: { id: 9, name: "Minha escolha" }, remember: false },
      },
    });
    const sol = { id: 4, name: "Padaria Sol" };
    const r = applyReevaluation(s, [ruleAnswer(1, 7, sol), ruleAnswer(2, 7, sol)], 0);
    expect(r.payeeChoices[1]).toEqual({ selection: sol, remember: false });
    expect(r.payees[1]).toMatchObject({
      source: "rule",
      payeeId: 4,
      name: "Padaria Sol",
      ruleName: "Nova",
      aliasPattern: "padaria sol",
    });
    expect(r.payeeChoices[2].selection).toEqual({ id: 9, name: "Minha escolha" });
    expect(r.payees[2]).toBeUndefined();
    expect(r.tagChoices[2]).toEqual([7]); // tags were still automatic there
    expect(r.updated).toEqual([1, 2]);
  });

  it("re-checks the state it is given, so edits made while the call ran win", () => {
    const lines = [line(0, {}), line(1, {})];
    const sent = state(lines);
    expect(linesToReevaluate(sent, 0)).toHaveLength(1);
    const now = state(lines, { tagChoices: { 0: [], 1: [3] }, actions: { 0: "create", 1: "skip" } });
    expect(applyReevaluation(now, [ruleAnswer(1, 7)], 0).updated).toEqual([]);
    expect(
      applyReevaluation(state(lines, { tagChoices: { 0: [], 1: [3] } }), [ruleAnswer(1, 7)], 0).tagChoices[1],
    ).toEqual([3]);
  });

  it("changes nothing when the rule matches no other line", () => {
    const lines = [line(0, {}), line(1, {})];
    const none = ruleAnswer(1, 0);
    none.rules = noRules;
    none.suggestion = noSuggestion;
    const r = applyReevaluation(state(lines), [none], 0);
    expect(r.updated).toEqual([]);
    expect(r.categories).toEqual({});
  });
});

describe("forecast choices", () => {
  const cand = (id: number) => ({ transactionId: id });
  it("pre-selects a forecast only for a sure match with no equal alternatives", () => {
    const lines = [
      { index: 0, forecast: { best: cand(10), alternatives: [], confidence: "high" } },
      { index: 1, forecast: { best: cand(11), alternatives: [], confidence: "low" } },
      { index: 2, forecast: { best: cand(12), alternatives: [cand(13)], confidence: "high" } },
      { index: 3, forecast: null },
    ];
    expect(initialForecastChoices(lines)).toEqual({ 0: 10 });
  });

  it("sends only the lines that are created and are not transfers", () => {
    const lines = [{ index: 0 }, { index: 1 }, { index: 2 }];
    const actions = { 0: "create", 1: "skip", 2: "create" } as Record<number, "create" | "skip" | "link">;
    expect(forecastsFor(lines, actions, { 0: 10, 1: 11, 2: 12 }, { 2: 99 })).toEqual([{ index: 0, transactionId: 10 }]);
    expect(forecastsFor(lines, actions, { 0: 0 }, {})).toEqual([]);
  });
});

describe("installment plan and discount choices", () => {
  const actions = { 0: "create", 1: "skip", 2: "create", 3: "create" } as Record<number, "create" | "skip" | "link">;
  const lines = [{ index: 0 }, { index: 1 }, { index: 2 }, { index: 3 }];

  it("pre-selects a discount's plan only when a single plan fits", () => {
    const plan = (planId: number) => ({ planId });
    expect(
      initialDiscountChoices([
        { index: 0, discount: { plans: [plan(7)] } },
        { index: 1, discount: { plans: [plan(7), plan(8)] } },
        { index: 2, discount: null },
      ]),
    ).toEqual({ 0: 7 });
  });

  it("sends discounts only for lines that are created and are not transfers", () => {
    expect(discountsFor(lines, actions, { 0: 7, 1: 7, 2: 8, 3: 0 }, { 2: 99 })).toEqual([{ index: 0, planId: 7 }]);
  });

  it("starts plans only for chosen lines that are created, not transfers and not replacing a forecast", () => {
    const chosen = { 0: true, 1: true, 2: true, 3: true };
    expect(newPlansFor(lines, actions, chosen, { 3: 55 }, { 2: 99 })).toEqual([0]);
    expect(newPlansFor(lines, actions, {}, {}, {})).toEqual([]);
  });
});

describe("multi-currency review amounts", () => {
  const accounts = [
    { id: 1, currency: "USD" },
    { id: 2, currency: "BRL" },
    { id: 3, currency: "USD" },
  ];
  const lines = [
    { index: 0, amount: -1000, mainAmount: -5500 },
    { index: 1, amount: 2000, mainAmount: null },
    { index: 2, amount: -500, mainAmount: -2750 },
  ];
  const actions = { 0: "create", 1: "create", 2: "skip" } as Record<number, "create" | "skip" | "link">;

  it("prefills absolute main amounts and keeps missing rates null", () => {
    expect(initialMainAmounts(lines)).toEqual({ 0: 5500, 1: null, 2: 2750 });
  });

  it("sends signed main amounts only for created foreign lines", () => {
    expect(mainAmountsFor(lines, actions, { 0: 5500, 1: 11000, 2: 2750 }, true)).toEqual([
      { index: 0, amount: -5500 },
      { index: 1, amount: 11000 },
    ]);
    expect(mainAmountsFor(lines, actions, { 0: 5500 }, false)).toEqual([]);
  });

  it("sends counterpart amounts with opposite sign for cross-currency transfers", () => {
    expect(counterpartAmountsFor(lines, actions, { 0: 2, 1: 3 }, { 0: 5600, 1: 2000 }, accounts, "USD")).toEqual([
      { index: 0, amount: 5600 },
    ]);
  });

  it("counts created lines missing a required main or counterpart amount", () => {
    expect(missingAmountCount(lines, actions, { 0: 5500, 1: null }, {}, {}, accounts, "USD", "BRL")).toBe(1);
    // To a main-currency account the main field is hidden: only the counterpart one is required.
    expect(
      missingAmountCount(lines, actions, { 0: null, 1: 11000 }, { 0: 2 }, { 0: 5600 }, accounts, "USD", "BRL"),
    ).toBe(0);
    // To another foreign-currency account both fields show, so both are required.
    expect(missingAmountCount(lines, actions, { 0: 5500, 1: 11000 }, { 0: 2 }, {}, accounts, "USD", "EUR")).toBe(1);
    expect(missingAmountCount(lines, actions, {}, {}, {}, accounts, "BRL", "BRL")).toBe(0);
  });

  it("counts a main-currency counterpart amount the user cleared, even with the line's conversion known", () => {
    const main = initialMainAmounts(lines);
    const counterparts = { 0: 2 };
    const filled = prefilledCounterpartAmounts(counterparts, main, {}, accounts, "USD", "BRL");
    const missing = (values: Record<number, number | null>) =>
      missingAmountCount(lines.slice(0, 1), actions, main, counterparts, values, accounts, "USD", "BRL");
    expect(missing(filled)).toBe(0);
    expect(missing({ ...filled, 0: null })).toBe(1);
  });
});

describe("proposed transfers", () => {
  const rule = { accountId: 3, source: "rule", ruleId: 9, ruleName: "Reserva" };
  const history = { accountId: 5, source: "history", ruleId: 0, ruleName: "" };
  const lines = [line(0, { transfer: rule }), line(1, { transfer: history }), line(2, {})];

  it("fills in a rule's account and only offers the history's", () => {
    const counterparts = initialCounterparts(lines);
    expect(counterparts).toEqual({ 0: 3 });
    expect(filledByRule(lines[0], counterparts)).toBe("Reserva");
    expect(filledByRule(lines[0], { 0: 5 })).toBe("");
    expect(filledByRule(lines[1], { 1: 5 })).toBe("");
    expect(offeredAccount(lines[1], counterparts)).toBe(5);
    expect(offeredAccount(lines[1], { 1: 5 })).toBe(0);
    expect(offeredAccount(lines[0], {})).toBe(0);
    expect(offeredAccount(lines[2], {})).toBe(0);
  });

  it("starts a main-currency counterpart amount from a foreign line's conversion", () => {
    const accounts = [
      { id: 3, currency: "BRL" },
      { id: 5, currency: "USD" },
    ];
    const main = { 0: 5500, 1: 700, 2: null };
    const filled = { 0: 3, 1: 5, 2: 3 };
    expect(prefilledCounterpartAmounts(filled, main, {}, accounts, "USD", "BRL")).toEqual({ 0: 5500 });
    expect(prefilledCounterpartAmounts(filled, main, { 0: 1 }, accounts, "USD", "BRL")).toEqual({ 0: 1 });
    expect(prefilledCounterpartAmounts(filled, main, {}, accounts, "BRL", "BRL")).toEqual({});
  });

  it("prefills the rule from the line's text, direction and imported account", () => {
    const sent = line(0, { description: "TRANSF  RESERVA", amount: -100 });
    expect(transferRuleForm(sent, 12, 3)).toMatchObject({
      name: "TRANSF RESERVA",
      descriptionOp: "contains",
      description: "TRANSF RESERVA",
      direction: "out",
      accountId: 12,
      action: "transfer",
      counterpartId: 3,
      tagIds: [],
      setPayee: null,
    });
    expect(transferRuleForm({ ...sent, amount: 100 }, 12, 3).direction).toBe("in");
    expect(transferOfferKey(sent)).not.toBe(transferOfferKey({ ...sent, amount: 100 }));
    expect(transferOfferKey(sent)).not.toBe(offerKey(sent));
  });
});
