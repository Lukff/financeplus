import { describe, expect, it } from "vitest";
import { sniff } from "./csvImport";

const bytes = (text: string) => new TextEncoder().encode(text);

describe("sniff without a header", () => {
  it("takes the column of times as the time and the text column as the description", () => {
    const s = sniff(
      bytes(
        [
          "2026-03-02\t08:15\tA001\tCafé da manhã\t-12.50",
          "2026-03-02\t19:40:10\tA002\tTransferência recebida\t300.00",
          "2026-03-03\t\tA003\tMensalidade\t-1500.00",
        ].join("\n"),
      ),
    );
    expect(s).not.toBeNull();
    expect(s?.hasHeader).toBe(false);
    expect(s?.timeColumn).toBe(1);
    expect(s?.descriptionColumns).toEqual([3]);
    expect(s?.amountColumn).toBe(4);
  });
});
