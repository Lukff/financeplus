import { describe, expect, it } from "vitest";
import { columnOptions, previewHead, withDescriptions } from "./importMapping";
import type { ImportCSVSettings } from "$bindings";

describe("import mapping helpers", () => {
  it("keeps one or two description columns and drops the unchosen one", () => {
    const base = { descriptionColumns: [] } as unknown as ImportCSVSettings;
    expect(withDescriptions(base, 3, -1).descriptionColumns).toEqual([3]);
    expect(withDescriptions(base, 3, 1).descriptionColumns).toEqual([3, 1]);
    expect(withDescriptions(base, -1, -1).descriptionColumns).toEqual([]);
  });

  it("names columns by header, or by number when there is none", () => {
    const preview = { columns: 3, header: ["Data", "", "Valor"] };
    expect(columnOptions(preview, true).map((o) => o.label)).toEqual(["1 · Data", "Coluna 2", "3 · Valor"]);
    expect(columnOptions(preview, false).map((o) => o.label)).toEqual(["Coluna 1", "Coluna 2", "Coluna 3"]);
    expect(previewHead(preview, true)).toEqual(["Data", "Coluna 2", "Valor"]);
    expect(columnOptions(null, true)).toEqual([]);
  });
});
