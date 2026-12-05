// Packs dashboard widgets on a column grid with no holes.
//
// Widgets are placed in order at the first free spot scanning rows top to
// bottom (like CSS grid-auto-flow: dense). Any cell left empty inside the
// packed area is then filled by growing a neighbouring widget into it (down,
// right, left or up), so every column ends at the same row and the grid
// never shows dead space.

export interface PackItem {
  id: string;
  w: number;
  h: number;
}

export interface Placement {
  id: string;
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Scales a 12-column width to a grid of cols columns. */
export function scaleWidth(w: number, cols: number): number {
  if (cols >= 12) return Math.min(Math.max(1, Math.round(w)), cols);
  return Math.min(cols, Math.max(1, Math.round((w * cols) / 12)));
}

export interface PackResult {
  placements: Placement[];
  rows: number;
  holes: number;
  strategy: "dense" | "skyline" | "rows";
}

/**
 * Packs items with no holes. The dense and skyline placements keep each
 * widget's size and fill gaps by growing neighbours; when neither closes
 * every gap, widgets are laid out in rows that share a height, which never
 * leaves a gap.
 */
export function packGrid(items: PackItem[], cols: number): PackResult {
  const dense = place(items, cols, "dense");
  if (dense.holes === 0) return dense;
  const sky = place(items, cols, "skyline");
  if (sky.holes === 0) return sky;
  return packRows(items, cols);
}

/** Row layout: each row's widgets share its tallest height; the last widget of a row takes the spare columns. */
export function packRows(items: PackItem[], cols: number): PackResult {
  const out: Placement[] = [];
  let row: Placement[] = [];
  let y = 0;
  let used = 0;
  const close = () => {
    if (row.length === 0) return;
    const h = Math.max(...row.map((p) => p.h));
    row[row.length - 1].w += cols - used;
    for (const p of row) p.h = h;
    out.push(...row);
    y += h;
    row = [];
    used = 0;
  };
  for (const it of items) {
    const w = scaleWidth(it.w, cols);
    if (used + w > cols) close();
    row.push({ id: it.id, x: used, y, w, h: Math.max(1, Math.round(it.h)) });
    used += w;
  }
  close();
  return { placements: out, rows: y, holes: 0, strategy: "rows" };
}

function place(items: PackItem[], cols: number, strategy: "dense" | "skyline"): PackResult {
  const grid: (number | -1)[][] = [];
  const ensure = (r: number) => {
    while (grid.length <= r) grid.push(new Array(cols).fill(-1));
  };
  const free = (x: number, y: number, w: number, h: number) => {
    ensure(y + h - 1);
    for (let r = y; r < y + h; r++) for (let c = x; c < x + w; c++) if (grid[r][c] !== -1) return false;
    return true;
  };
  const fill = (i: number, x: number, y: number, w: number, h: number) => {
    ensure(y + h - 1);
    for (let r = y; r < y + h; r++) for (let c = x; c < x + w; c++) grid[r][c] = i;
  };

  const out: Placement[] = [];
  const sky = new Array(cols).fill(0);
  items.forEach((it, i) => {
    const w = scaleWidth(it.w, cols);
    const h = Math.max(1, Math.round(it.h));
    if (strategy === "skyline") {
      let bestX = 0;
      let bestY = Infinity;
      for (let x = 0; x + w <= cols; x++) {
        const y = Math.max(...sky.slice(x, x + w));
        if (y < bestY) {
          bestY = y;
          bestX = x;
        }
      }
      fill(i, bestX, bestY, w, h);
      for (let c = bestX; c < bestX + w; c++) sky[c] = bestY + h;
      out.push({ id: it.id, x: bestX, y: bestY, w, h });
      return;
    }
    for (let y = 0; ; y++) {
      let placed = false;
      for (let x = 0; x + w <= cols; x++) {
        if (free(x, y, w, h)) {
          fill(i, x, y, w, h);
          out.push({ id: it.id, x, y, w, h });
          placed = true;
          break;
        }
      }
      if (placed) break;
    }
  });

  const rows = out.reduce((m, p) => Math.max(m, p.y + p.h), 0);
  ensure(rows - 1);
  grid.length = rows;

  const rowFree = (r: number, x: number, w: number) => {
    if (r < 0 || r >= rows) return false;
    for (let c = x; c < x + w; c++) if (grid[r][c] !== -1) return false;
    return true;
  };
  const colFree = (c: number, y: number, h: number) => {
    if (c < 0 || c >= cols) return false;
    for (let r = y; r < y + h; r++) if (grid[r][c] !== -1) return false;
    return true;
  };

  let changed = true;
  while (changed) {
    changed = false;
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        if (grid[r][c] !== -1) continue;
        const above = r > 0 ? grid[r - 1][c] : -1;
        const left = c > 0 ? grid[r][c - 1] : -1;
        const right = c < cols - 1 ? grid[r][c + 1] : -1;
        const below = r < rows - 1 ? grid[r + 1][c] : -1;
        if (above !== -1) {
          const p = out[above];
          if (p.y + p.h === r && rowFree(r, p.x, p.w)) {
            p.h++;
            fill(above, p.x, r, p.w, 1);
            changed = true;
            continue;
          }
        }
        if (left !== -1) {
          const p = out[left];
          if (p.x + p.w === c && colFree(c, p.y, p.h)) {
            p.w++;
            fill(left, c, p.y, 1, p.h);
            changed = true;
            continue;
          }
        }
        if (right !== -1) {
          const p = out[right];
          if (p.x === c + 1 && colFree(c, p.y, p.h)) {
            p.x--;
            p.w++;
            fill(right, c, p.y, 1, p.h);
            changed = true;
            continue;
          }
        }
        if (below !== -1) {
          const p = out[below];
          if (p.y === r + 1 && rowFree(r, p.x, p.w)) {
            p.y--;
            p.h++;
            fill(below, p.x, r, p.w, 1);
            changed = true;
            continue;
          }
        }
      }
    }
  }
  let holes = 0;
  for (let r = 0; r < rows; r++) for (let c = 0; c < cols; c++) if (grid[r][c] === -1) holes++;
  return { placements: out, rows, holes, strategy };
}
