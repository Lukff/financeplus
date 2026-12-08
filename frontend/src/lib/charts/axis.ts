/**
 * The x axis of every chart: labels that would touch are dropped, keeping the first and the last.
 * The library estimates label widths from `fontSize`, which must be the size charts.css draws
 * (0.75rem, so it follows the computer's text size), or crowded labels pass as fitting.
 */
export function xAxisProps() {
  const root = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
  return {
    tickOcclusion: { padding: 16, priority: "start-end" as const },
    tickLabelProps: { fontSize: root * 0.75 },
  };
}
