// Squarified treemap layout (Bruls, Huizing and van Wijk, 2000). Pure: lays
// out positive values in a rectangle so each tile's area is proportional to
// its value and tiles stay close to square.

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

export type Placed<T> = { item: T; rect: Rect };

interface Node<T> {
  item: T;
  area: number;
}

function worst<T>(row: Node<T>[], side: number): number {
  let sum = 0;
  let max = 0;
  let min = Infinity;
  for (const n of row) {
    sum += n.area;
    if (n.area > max) max = n.area;
    if (n.area < min) min = n.area;
  }
  if (sum <= 0 || side <= 0) return Infinity;
  const s2 = sum * sum;
  const side2 = side * side;
  return Math.max((side2 * max) / s2, s2 / (side2 * min));
}

function layoutRow<T>(row: Node<T>[], r: Rect, out: Placed<T>[]): Rect {
  const sum = row.reduce((a, n) => a + n.area, 0);
  if (r.w >= r.h) {
    // Column along the left edge.
    const cw = r.h > 0 ? sum / r.h : 0;
    let y = r.y;
    for (const n of row) {
      const h = cw > 0 ? n.area / cw : 0;
      out.push({ item: n.item, rect: { x: r.x, y, w: cw, h } });
      y += h;
    }
    return { x: r.x + cw, y: r.y, w: Math.max(0, r.w - cw), h: r.h };
  }
  // Row along the top edge.
  const rh = r.w > 0 ? sum / r.w : 0;
  let x = r.x;
  for (const n of row) {
    const w = rh > 0 ? n.area / rh : 0;
    out.push({ item: n.item, rect: { x, y: r.y, w, h: rh } });
    x += w;
  }
  return { x: r.x, y: r.y + rh, w: r.w, h: Math.max(0, r.h - rh) };
}

/**
 * Lays out items (values > 0, any order) inside rect. Returns the placed
 * items largest first; items with a value <= 0 are left out.
 */
export function squarify<T>(items: T[], value: (it: T) => number, rect: Rect): Placed<T>[] {
  const pos = items.filter((it) => value(it) > 0).sort((a, b) => value(b) - value(a));
  const total = pos.reduce((a, it) => a + value(it), 0);
  const out: Placed<T>[] = [];
  if (total <= 0 || rect.w <= 0 || rect.h <= 0) return out;
  const scale = (rect.w * rect.h) / total;
  const nodes: Node<T>[] = pos.map((item) => ({ item, area: value(item) * scale }));
  let r = { ...rect };
  let row: Node<T>[] = [];
  let i = 0;
  while (i < nodes.length) {
    const side = Math.min(r.w, r.h);
    const next = nodes[i];
    if (row.length === 0 || worst([...row, next], side) <= worst(row, side)) {
      row.push(next);
      i++;
    } else {
      r = layoutRow(row, r, out);
      row = [];
    }
  }
  if (row.length > 0) layoutRow(row, r, out);
  return out;
}
