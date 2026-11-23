import { describe, expect, it } from "vitest";
import { createReportSetBackend, filterSetsUsingAccount, filterSetsUsingTag } from "./reportSets";

let ledger: string | null = "a";
const svc = createReportSetBackend({
  ledgerId: () => ledger,
  tagIds: async () => [1, 2, 3],
  accountIds: async () => [10, 11],
}).service;

const code = async (run: () => Promise<unknown>) => {
  try {
    await run();
    return "ok";
  } catch (e) {
    return (e as { cause: { code: string } }).cause.code;
  }
};

describe("mock ReportFilterService", () => {
  it("saves, applies and lists per tab, never storing a custom range", async () => {
    const saved = await svc.Save("gastos", " Mercado ", { period: "3-meses", tagIds: [3, 1, 1], accountIds: [10] });
    expect(saved.periodSaved).toBe(true);
    expect(await svc.Apply(saved.id)).toMatchObject({
      name: "Mercado",
      period: "3-meses",
      tagIds: [1, 3],
      accountIds: [10],
      isDefault: false,
    });
    const custom = await svc.Save("gastos", "Sem periodo", { period: "personalizado", tagIds: [2] });
    expect(custom.periodSaved).toBe(false);
    expect((await svc.Apply(custom.id)).period).toBe("");
    expect(await svc.List("caixa")).toEqual([]);
    expect((await svc.List("gastos")).map((s) => s.name)).toEqual(["Mercado", "Sem periodo"]);
  });

  it("refuses like Go does", async () => {
    expect(await code(() => svc.Save("gastos", "  ", { period: "este-mes" }))).toBe("filter_set_name_invalid");
    expect(await code(() => svc.Save("gastos", "x".repeat(61), { period: "este-mes" }))).toBe(
      "filter_set_name_invalid",
    );
    expect(await code(() => svc.Save("gastos", "Vazio", {}))).toBe("filter_set_empty");
    expect(await code(() => svc.Save("patrimonio", "Vazio", { tagIds: [1] }))).toBe("filter_set_empty");
    expect(await code(() => svc.Save("gastos", "X", { tagIds: [99] }))).toBe("report_filter_unknown_tag");
    expect(await code(() => svc.Save("gastos", "X", { accountIds: [99] }))).toBe("report_filter_unknown_account");
    expect(await code(() => svc.Save("nada", "X", { period: "este-mes" }))).toBe("filter_set_tab_unknown");
    expect(await code(() => svc.Save("gastos", "MERCADO", { period: "este-mes" }))).toBe("filter_set_name_duplicate");
    expect(await code(() => svc.Save("gastos", "mercadó", { period: "este-mes" }))).toBe("filter_set_name_duplicate");
    expect(await code(async () => svc.Apply(999))).toBe("filter_set_not_found");
  });

  it("renames, updates, switches the default and deletes", async () => {
    const a = await svc.Save("comparar", "A", { period: "este-mes" });
    const b = await svc.Save("comparar", "B", { period: "6-meses" });
    expect(await code(async () => svc.Rename(b.id, "a"))).toBe("filter_set_name_duplicate");
    await svc.Rename(a.id, "Alfa");
    await svc.SetDefault(a.id);
    await svc.SetDefault(b.id);
    expect((await svc.List("comparar")).map((s) => [s.name, s.isDefault])).toEqual([
      ["B", true],
      ["Alfa", false],
    ]);
    await svc.ClearDefault(b.id);
    expect((await svc.List("comparar")).some((s) => s.isDefault)).toBe(false);
    const up = await svc.Update(b.id, { period: "personalizado", accountIds: [11] });
    expect(up.periodSaved).toBe(false);
    expect(await svc.Apply(b.id)).toMatchObject({ period: "", accountIds: [11], tagIds: [] });
    expect(await code(() => svc.Update(b.id, {}))).toBe("filter_set_empty");
    await svc.Delete(b.id);
    expect(await code(async () => svc.Delete(b.id))).toBe("filter_set_not_found");
  });

  it("counts the sets that use a tag or an account, per ledger", async () => {
    ledger = "b";
    const s = await svc.Save("gastos", "Usa", { tagIds: [2], accountIds: [11] });
    expect(filterSetsUsingTag("b", 2)).toBe(1);
    expect(filterSetsUsingAccount("b", 11)).toBe(1);
    expect(filterSetsUsingAccount("a", 11)).toBe(0);
    await svc.Delete(s.id);
    expect(filterSetsUsingTag("b", 2)).toBe(0);
    ledger = "a";
  });
});
