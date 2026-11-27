/**
 * Moves the element to the end of `<body>` while it is mounted. A dialog opened from inside a table
 * row would otherwise inherit what the row sets for its cells (no text wrapping, the forecast color,
 * a dimmed opacity) and be clipped by any ancestor that creates a containing block.
 */
export function portal(node: HTMLElement) {
  document.body.appendChild(node);
  return {
    destroy() {
      node.remove();
    },
  };
}
