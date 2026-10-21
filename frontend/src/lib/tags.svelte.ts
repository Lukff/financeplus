import { TagService } from "$bindings";
import type { TagGroupNode } from "$bindings";

/** The tag groups and trees of the open ledger, mirrored from Go after each change. */
class TagState {
  groups = $state.raw<TagGroupNode[]>([]);
  loaded = $state(false);

  /** The seeded group of categories. */
  category = $derived(this.groups.find((g) => g.kind === "category"));
  /** Every other group (the "other tags" of an entry). */
  others = $derived(this.groups.filter((g) => g.kind !== "category"));

  /** Forgets everything: called when the open ledger changes so nothing of the old one shows. */
  reset() {
    this.groups = [];
    this.loaded = false;
  }

  async refresh() {
    this.groups = (await TagService.List()) ?? [];
    this.loaded = true;
  }
}

export const tagState = new TagState();
