// d3's `curveStepAfter` (hold the value until the next point), written out so the project does not
// import `d3-shape` directly: LayerChart brings it in as a dependency of its own and a transitive
// package is not ours to rely on. Same behavior, as a d3 curve factory LayerChart can take as `curve`.

interface PathContext {
  moveTo(x: number, y: number): void;
  lineTo(x: number, y: number): void;
  closePath(): void;
}

/** Hold each value until the next point: right angles, for balances that change on a date. */
export function stepAfter(context: PathContext) {
  let t = 1; // 1 = step after; an area's return pass flips it to 0 so both edges trace the same shape
  let line = NaN;
  let point = 0;
  let px = NaN;
  let py = NaN;
  return {
    areaStart() {
      line = 0;
    },
    areaEnd() {
      line = NaN;
    },
    lineStart() {
      px = py = NaN;
      point = 0;
    },
    lineEnd() {
      if (line || (line !== 0 && point === 1)) context.closePath();
      if (line >= 0) {
        t = 1 - t;
        line = 1 - line;
      }
    },
    point(x: number, y: number) {
      if (point === 0) {
        point = 1;
        if (line) context.lineTo(x, y);
        else context.moveTo(x, y);
      } else {
        point = 2;
        if (t <= 0) {
          context.lineTo(px, y);
          context.lineTo(x, y);
        } else {
          context.lineTo(x, py);
          context.lineTo(x, y);
        }
      }
      px = x;
      py = y;
    },
  };
}
