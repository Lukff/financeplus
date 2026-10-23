import { TagService } from "$bindings";
import type { TagNode } from "$bindings";

/** The tag trees of the open ledger (top-level tags with children), mirrored from Go after each change. */
class TagState {
  tree = $state.raw<TagNode[]>([]);
  loaded = $state(false);

  /** Forgets everything: called when the open ledger changes so nothing of the old one shows. */
  reset() {
    this.tree = [];
    this.loaded = false;
  }

  async refresh() {
    this.tree = (await TagService.List()) ?? [];
    this.loaded = true;
  }
}

export const tagState = new TagState();
