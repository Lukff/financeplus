import { ComputerService } from "$bindings";
import { errorMessage } from "./errors";
import { logFailure } from "./logFailure";
import { parseTextSize, TEXT_SCALE, type TextSize } from "./textSize";
import { toasts } from "./toasts.svelte";

// A copy for the first paint, before the shell answers.
const STORAGE_KEY = "financeplus.textSize";

function loadCopy(): TextSize {
  try {
    return parseTextSize(localStorage.getItem(STORAGE_KEY));
  } catch {
    return parseTextSize(null);
  }
}

/** The text size of this computer. */
class TextSizeState {
  #current = $state<TextSize>(loadCopy());

  get current(): TextSize {
    return this.#current;
  }

  async load() {
    try {
      this.#apply(parseTextSize(await ComputerService.TextSize()));
    } catch (error) {
      logFailure(error);
    }
  }

  async set(next: TextSize) {
    const previous = this.#current;
    this.#apply(next);
    try {
      await ComputerService.SetTextSize(next);
    } catch (error) {
      this.#apply(previous);
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  #apply(next: TextSize) {
    this.#current = next;
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // Storage can be blocked; the app works without it.
    }
  }
}

export const textSize = new TextSizeState();

/** Applies the size to the root, which every rem follows; run inside `$effect`. */
export function initTextSize() {
  document.documentElement.style.fontSize = TEXT_SCALE[textSize.current];
}
