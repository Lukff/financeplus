import { afterEach, describe, expect, it } from "vitest";
import { setLocale } from "./paraglide/runtime";
import { amountQuery, searchGroups, SEARCH_LIMIT } from "./search";

afterEach(() => {
  setLocale("pt-BR", { reload: false });
});

describe("amountQuery", () => {
  it.each([
    ["45", 4500],
    ["45,90", 4590],
    ["45,9", 4590],
    ["R$ 45", 4500],
    ["r$45,00", 4500],
    ["1.234,56", 123456],
    ["−45,90", 4590],
    ["0", null],
    ["45,901", null],
    ["mercado", null],
    ["12a", null],
    ["", null],
  ])("%j -> %s", (text, cents) => {
    expect(amountQuery(text)).toBe(cents);
  });

  it.each([
    ["45.90", 4590],
    ["45.9", 4590],
    ["R$ 45.00", 4500],
    ["$ 45.00", 4500],
    ["USD 45.00", 4500],
    ["1,234.56", 123456],
    ["−45.90", 4590],
    ["45.901", null],
  ])("parses English amounts %j -> %s", (text, cents) => {
    setLocale("en", { reload: false });
    expect(amountQuery(text)).toBe(cents);
  });

  it("parses 0-decimal and 3-decimal currencies", () => {
    expect(amountQuery("1500", "pt-BR", "JPY")).toBe(1500);
    expect(amountQuery("1500,50", "pt-BR", "JPY")).toBeNull();
    expect(amountQuery("12,345", "pt-BR", "BHD")).toBe(12345);
  });
});

describe("searchGroups", () => {
  const names = (n: number, prefix: string) =>
    Array.from({ length: n }, (_, i) => ({ id: i + 1, label: `${prefix} ${i + 1}` }));

  it("matches names by word start, accent-insensitive, at most five per group with the count of the rest", () => {
    const groups = searchGroups(
      {
        accounts: [
          { id: 1, label: "Nubank" },
          { id: 2, label: "Cartão Nubank" },
          { id: 3, label: "Carteira" },
        ],
        tags: names(7, "Casa"),
        payees: [{ id: 9, label: "Padaria São João" }],
      },
      "nu",
    );
    expect(groups.accounts.items.map((i) => i.id)).toEqual([1, 2]);
    expect(groups.tags.items).toEqual([]);
    const casa = searchGroups({ accounts: [], tags: names(7, "Casa"), payees: [] }, "casa");
    expect(casa.tags.items).toHaveLength(SEARCH_LIMIT);
    expect(casa.tags.more).toBe(2);
    expect(
      searchGroups(
        { accounts: [], tags: [], payees: [{ id: 9, label: "Padaria São João" }] },
        "sao jo",
      ).payees.items.map((i) => i.id),
    ).toEqual([9]);
  });

  it("puts a name that starts with the text first", () => {
    const groups = searchGroups(
      {
        accounts: [
          { id: 2, label: "Cartão Nubank" },
          { id: 1, label: "Nubank" },
        ],
        tags: [],
        payees: [],
      },
      "nubank",
    );
    expect(groups.accounts.items.map((i) => i.id)).toEqual([1, 2]);
  });
});
