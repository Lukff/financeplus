import { describe, expect, it } from "vitest";
import { redirectPath, tabParam } from "./routePaths";

describe("redirectPath", () => {
  it.each([
    ["/agendados", "/planejar"],
    ["/agendados?aba=sugestoes", "/planejar?aba=sugestoes"],
    ["/orcamentos", "/planejar?aba=orcamento"],
    ["/orcamentos?mes=2026-03", "/planejar?aba=orcamento&mes=2026-03"],
    ["/tags", "/organizar"],
    ["/tags?no=3", "/organizar?no=3"],
    ["/favorecidos", "/organizar?aba=favorecidos"],
    ["/importar?aba=regras", "/organizar?aba=regras"],
  ])("%s -> %s", (from, to) => {
    expect(redirectPath(from)).toBe(to);
  });

  it.each(["/inicio", "/importar", "/importar?aba=historico", "/planejar?aba=orcamento", "/contas/3"])(
    "leaves %s alone",
    (path) => {
      expect(redirectPath(path)).toBe(path);
    },
  );
});

describe("routes", () => {
  it("reads the tab", () => {
    expect(tabParam("/planejar?aba=orcamento&mes=2026-03")).toBe("orcamento");
    expect(tabParam("/planejar")).toBe("");
  });
});
