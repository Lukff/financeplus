import { parseContentWidth, toggleContentWidth, type ContentWidth } from "./contentWidth";
import { PREF_CONTENT_WIDTH } from "./preferences";
import { preferences } from "./preferences.svelte";

/** How wide the page column is: centered (the Pomar column) or the whole window. Stored in the ledger. */
class ContentWidthState {
  get width(): ContentWidth {
    return parseContentWidth(preferences.get(PREF_CONTENT_WIDTH));
  }

  set(width: ContentWidth) {
    void preferences.set(PREF_CONTENT_WIDTH, width);
  }

  toggle() {
    this.set(toggleContentWidth(this.width));
  }
}

export const contentWidth = new ContentWidthState();

/** Mirrors the chosen width into `data-width` on <html>; run it inside `$effect`. */
export function initContentWidth() {
  document.documentElement.dataset.width = contentWidth.width;
}
