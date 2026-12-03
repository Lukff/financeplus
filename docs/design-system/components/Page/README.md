# Page

The content column of every screen: title and content start at the same place on any screen, and moving from one to another does not make the page jump.

**Markup:** `div.fp-page` inside the main area (`main`), which gives the `space-8` margin around it (a single one, the same on every screen and width). Header: `div.fp-page-head` with the title `h1.fp-page-title` (`text-title-2`) and the actions on the right. Svelte: `App` wraps each screen in `.fp-page` with `data-layout="wide"` (cards) or `"work"` (tables).

- Maximum width `size-content` (1280px), **centered** in the main area (the sidebar is not part of it). In a narrower window, it uses the full width with the `space-8` margin.
- The two densities (wide and work) share the origin and the width; only row height and text size change.
- The title is always on the left; on an inner screen, the back link sits right above it. `fp-page-title` has the height of a control (`size-control`), so that a title next to a button and a title alone line up.
- Back is a small link above the title, in `ink-muted`, that says where it goes back to ("← Contas"); the accessible name is "Voltar para Contas".
- Actions on the right of the title: the secondary ones and, last, the primary. Rare actions (adjust opening balance, reconcile) go in a "⋯" menu after the primary, so the line fits in 960px. If they still do not fit, they wrap to the line below, right-aligned; the title truncates to one line with "…".
- Screen explanation: a help icon (HelpTip, `circle-help`) next to the title opens the text in a popover; no introduction paragraph on the page. On a screen with tabs, each tab has its own.
- Empty screen: the main action leaves the header and stays only in the EmptyState; with data, it returns to the header.
- Display options (show hidden, advanced mode) go in an "Exibir" button in the header, with Toggles in a popover, not in a row of checkboxes.
- A second line under the title is for a single number (the statement balance).
- A table column with nothing to show is not drawn.
