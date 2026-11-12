import { parseContentWidth, toggleContentWidth, type ContentWidth } from "./contentWidth";

const STORAGE_KEY = "financeplus.contentWidth";

// Per-machine UI convenience only (like the theme): storage can be blocked or empty.
function load(): ContentWidth {
  try {
    return parseContentWidth(localStorage.getItem(STORAGE_KEY));
  } catch {
    return "centered";
  }
}

function save(width: ContentWidth) {
  try {
    localStorage.setItem(STORAGE_KEY, width);
  } catch {
    // ignore
  }
}

/** How wide the page column is: centered (the Pomar column) or the whole window. Remembered between runs. */
class ContentWidthState {
  width = $state<ContentWidth>(load());

  set(width: ContentWidth) {
    this.width = width;
    save(width);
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
