import { describe, expect, it } from "vitest";
import { inputFor, parseInput, rankCommands, type Command } from "./commands";

const cmd = (id: string, group: Command["group"], label: string, keywords?: string): Command => ({
  id,
  group,
  label,
  keywords,
});

const all: Command[] = [
  cmd("new:expense", "actions", "Gastei", "novo lançamento despesa"),
  cmd("import", "actions", "Importar extrato"),
  cmd("go:/inicio", "screens", "Ir para Início"),
  cmd("go:/contas", "screens", "Ir para Contas"),
  cmd("go:/configuracoes", "screens", "Ir para Configurações"),
  cmd("theme:dark", "settings", "Tema escuro"),
];

describe("parseInput", () => {
  it.each([
    ["", "command", ""],
    ["contas", "command", "contas"],
    ["/", "search", ""],
    ["/mercado", "search", "mercado"],
    ["/ 45,90", "search", "45,90"],
    ["  /x", "command", "/x"],
  ])("%j is %s mode with term %j", (text, mode, term) => {
    expect(parseInput(text)).toEqual({ mode, term });
  });

  it("round-trips through inputFor", () => {
    expect(inputFor("search", "")).toBe("/");
    expect(parseInput(inputFor("search", "abc"))).toEqual({ mode: "search", term: "abc" });
    expect(inputFor("command", "abc")).toBe("abc");
  });
});

describe("rankCommands", () => {
  const ids = (groups: ReturnType<typeof rankCommands>) => groups.flatMap((g) => g.items.map((c) => c.id));

  it("lists the recent picks before typing, skipping ids that no longer exist", () => {
    const groups = rankCommands(all, "", ["import", "gone", "go:/contas"], []);
    expect(groups.map((g) => g.group)).toEqual(["recent"]);
    expect(ids(groups)).toEqual(["import", "go:/contas"]);
  });

  it("falls back to the suggested ids when nothing was picked yet", () => {
    const groups = rankCommands(all, "", [], ["new:expense", "import"]);
    expect(groups.map((g) => g.group)).toEqual(["suggested"]);
    expect(ids(groups)).toEqual(["new:expense", "import"]);
  });

  it("groups matches as Ações, Telas, Configurações", () => {
    const groups = rankCommands(all, "con", [], []);
    expect(groups.map((g) => g.group)).toEqual(["screens"]);
    expect(ids(groups)).toEqual(["go:/contas", "go:/configuracoes"]);
  });

  it("ignores case and accents and matches keywords", () => {
    expect(ids(rankCommands(all, "INICIO", [], []))).toEqual(["go:/inicio"]);
    expect(ids(rankCommands(all, "despesa", [], []))).toEqual(["new:expense"]);
  });

  it("needs every word and ranks a label start first", () => {
    expect(ids(rankCommands(all, "ir conf", [], []))).toEqual(["go:/configuracoes"]);
    const list = [cmd("a", "actions", "Abrir tema"), cmd("b", "actions", "Tema claro")];
    expect(ids(rankCommands(list, "tema", [], []))).toEqual(["b", "a"]);
  });

  it("returns nothing for no match", () => {
    expect(rankCommands(all, "xyz", [], [])).toEqual([]);
  });
});
