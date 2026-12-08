import { describe, expect, it } from "vitest";
import { SYNC_STATES, canReceiveFrom, canSendFrom, chipFor, syncDotFor } from "./sync";

describe("chipFor", () => {
  it("shows no chip while sync is off or the state is unknown", () => {
    expect(chipFor("off")).toBeNull();
    expect(chipFor(undefined)).toBeNull();
    expect(chipFor(null)).toBeNull();
    expect(chipFor("something_new")).toBeNull();
    expect(chipFor("toString")).toBeNull();
  });

  it("uses the texts of the state table", () => {
    const texts: Record<string, string> = {
      in_sync: "Sincronizado",
      local_changes: "Alterações não enviadas",
      remote_changed: "Versão diferente na pasta",
      both_changed: "Mudou nos dois lados",
      not_sent: "Ainda não enviado",
      remote_missing: "Cópia não encontrada na pasta",
      folder_other_ledger: "Pasta de outro perfil",
      folder_unavailable: "Pasta indisponível",
      folder_both_forms: "Duas cópias na pasta",
    };
    for (const [state, text] of Object.entries(texts)) {
      expect(chipFor(state)?.label()).toBe(text);
    }
  });

  it("covers every state but off with a hint and an existing badge class", () => {
    for (const state of SYNC_STATES.filter((s) => s !== "off")) {
      const chip = chipFor(state);
      expect(chip, state).not.toBeNull();
      expect(chip!.hint().length, state).toBeGreaterThan(10);
      expect(chip!.badge, state).toMatch(/^fp-badge( fp-badge--(positive|negative|warning|info|accent))?$/);
    }
  });
});

describe("canSendFrom", () => {
  it.each([
    ["local_changes", true],
    ["not_sent", true],
    ["in_sync", false],
    ["remote_changed", false],
    ["both_changed", false],
    ["off", false],
    [undefined, false],
  ])("%s -> %s", (state, expected) => {
    expect(canSendFrom(state)).toBe(expected);
  });
});

describe("syncDotFor", () => {
  it.each([
    ["off", null],
    ["in_sync", null],
    [undefined, null],
    ["something_new", null],
    ["local_changes", "warning"],
    ["not_sent", "warning"],
    ["remote_changed", "info"],
    ["both_changed", "warning"],
    ["remote_missing", "warning"],
    ["folder_other_ledger", "negative"],
    ["folder_unavailable", "negative"],
  ])("%s -> %s", (state, tone) => {
    expect(syncDotFor(state)?.tone ?? null).toBe(tone);
  });

  it("carries the chip text", () => {
    expect(syncDotFor("local_changes")?.label).toBe("Alterações não enviadas");
  });
});

describe("canReceiveFrom", () => {
  it.each([
    ["remote_changed", true],
    ["both_changed", true],
    ["local_changes", false],
    ["in_sync", false],
    ["off", false],
    [undefined, false],
  ])("%s -> %s", (state, expected) => {
    expect(canReceiveFrom(state)).toBe(expected);
  });
});
