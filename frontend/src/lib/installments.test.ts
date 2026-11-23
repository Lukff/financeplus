import { describe, expect, it } from "vitest";
import {
  discountMerchant,
  installmentDates,
  installmentLabel,
  parseInstallmentMarker,
  refreshedDescription,
  sameMerchant,
  splitTotal,
  totalFor,
} from "./installments";

const cal = (closingDay: number, dueDay: number) => ({ closingDay, dueDay });

describe("installments", () => {
  it("splits a total with the remainder on the first", () => {
    expect(splitTotal(10000, 3)).toEqual([3334, 3333, 3333]);
    expect(splitTotal(99999, 7).reduce((a, b) => a + b, 0)).toBe(99999);
  });

  it("reads the typed amount as total or per installment", () => {
    expect(totalFor("total", 10000, 4)).toBe(10000);
    expect(totalFor("each", 2500, 4)).toBe(10000);
    expect(totalFor("each", null, 4)).toBe(0);
  });

  it("puts one installment in each fatura", () => {
    expect(installmentDates(cal(10, 17), "2026-03-05", 4)).toEqual([
      "2026-03-05",
      "2026-04-05",
      "2026-05-05",
      "2026-06-05",
    ]);
    expect(installmentDates(cal(31, 10), "2026-01-31", 4)).toEqual([
      "2026-01-31",
      "2026-02-28",
      "2026-03-31",
      "2026-04-30",
    ]);
    expect(installmentDates(cal(30, 10), "2026-03-31", 3)).toEqual(["2026-03-31", "2026-05-01", "2026-05-31"]);
  });

  it("labels the badge", () => {
    expect(installmentLabel(3, 10)).toBe("3 de 10");
    expect(installmentLabel(0, 10)).toBe("");
  });
});

describe("statement text helpers", () => {
  it("reads the marker at the end of a description", () => {
    expect(parseInstallmentMarker("Casa Exemplo - Parcela 3/12")).toEqual({ no: 3, count: 12, base: "Casa Exemplo" });
    expect(parseInstallmentMarker("Loja PARC 03 de 10")).toEqual({ no: 3, count: 10, base: "Loja" });
    expect(parseInstallmentMarker("Padaria Exemplo")).toBeNull();
    expect(parseInstallmentMarker("Loja - Parcela 5/4")).toBeNull();
    expect(parseInstallmentMarker("Loja - Parcela 1/1")).toBeNull();
  });

  it("recognizes discount lines and merchant names cut short", () => {
    expect(discountMerchant("Desconto Antecipação Casa Exemplo")).toBe("casa exemplo");
    expect(discountMerchant("desconto antecipacao - Pag *Servico")).toBe("pag *servico");
    expect(discountMerchant("Desconto de pontualidade")).toBeNull();
    expect(sameMerchant("Pag *Servico Exemplo", "Pag *Servico Exemplo Digital")).toBe(true);
    expect(sameMerchant("Cas", "Casa Exemplo")).toBe(false);
    expect(sameMerchant("Loja A", "Loja B")).toBe(false);
  });
});

describe("refreshedDescription", () => {
  it.each([
    ["Fogão - Parcela 3/3", "Fogão - Parcela 2/2"],
    ["Fogão - Parcela 2/2", "Fogão - Parcela 2/2"],
    ["Fogão da cozinha", "Fogão da cozinha"],
    ["FOGAO PARC 03/03", "FOGAO PARC 03/03"],
    ["Fogão - Parcela 3/3 (presente)", "Fogão - Parcela 3/3 (presente)"],
    ["Outro - Parcela 3/3", "Outro - Parcela 3/3"],
  ])("%s → %s", (before, after) => {
    expect(refreshedDescription(before, "Fogão", 2, 2)).toBe(after);
  });
});
