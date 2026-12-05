// Deterministic layout for the ownership graph: nodes start on rings by
// their distance from the focus (seeds at the centre), then a short
// force-directed pass separates overlapping nodes and pulls linked nodes
// together. Pure function; a few hundred nodes lay out in milliseconds.

export interface LayoutNode {
  id: string;
  depth: number;
  size: number;
}

export interface LayoutEdge {
  source: string;
  target: string;
}

export interface Point {
  x: number;
  y: number;
}

export function layoutGraph(
  nodes: LayoutNode[],
  edges: LayoutEdge[],
  opts: { width: number; height: number; iterations?: number } = { width: 1000, height: 700 }
): Map<string, Point> {
  const { width, height } = opts;
  const iterations = opts.iterations ?? 220;
  const cx = width / 2;
  const cy = height / 2;
  const pos = new Map<string, Point>();
  const byDepth = new Map<number, LayoutNode[]>();
  for (const n of nodes) {
    const list = byDepth.get(n.depth) ?? [];
    list.push(n);
    byDepth.set(n.depth, list);
  }
  const maxDepth = Math.max(1, ...Array.from(byDepth.keys()));
  const ringGap = (Math.min(width, height) / 2 - 40) / maxDepth;
  for (const [d, list] of byDepth) {
    const r = d === 0 ? (list.length > 1 ? ringGap * 0.45 : 0) : ringGap * d;
    list.forEach((n, i) => {
      const a = (2 * Math.PI * i) / Math.max(1, list.length) + d * 0.35;
      pos.set(n.id, { x: cx + r * Math.cos(a), y: cy + r * Math.sin(a) });
    });
  }
  const ids = nodes.map((n) => n.id);
  const size = new Map(nodes.map((n) => [n.id, n.size]));
  const links = edges.filter((e) => pos.has(e.source) && pos.has(e.target));
  const k = Math.sqrt((width * height) / Math.max(1, nodes.length)) * 0.55;
  let temp = Math.min(width, height) / 12;
  for (let it = 0; it < iterations; it++) {
    const disp = new Map<string, Point>(ids.map((id) => [id, { x: 0, y: 0 }]));
    for (let i = 0; i < ids.length; i++) {
      const a = pos.get(ids[i])!;
      for (let j = i + 1; j < ids.length; j++) {
        const b = pos.get(ids[j])!;
        let dx = a.x - b.x;
        let dy = a.y - b.y;
        let dist = Math.hypot(dx, dy);
        if (dist < 0.01) {
          dx = ((i * 7919) % 13) - 6;
          dy = ((j * 104729) % 11) - 5;
          dist = Math.hypot(dx, dy) || 1;
        }
        const minGap = (size.get(ids[i]) ?? 6) + (size.get(ids[j]) ?? 6) + 6;
        const f = (k * k) / dist + (dist < minGap ? (minGap - dist) * 4 : 0);
        const ux = (dx / dist) * f;
        const uy = (dy / dist) * f;
        const da = disp.get(ids[i])!;
        const db = disp.get(ids[j])!;
        da.x += ux;
        da.y += uy;
        db.x -= ux;
        db.y -= uy;
      }
    }
    for (const e of links) {
      const a = pos.get(e.source)!;
      const b = pos.get(e.target)!;
      const dx = a.x - b.x;
      const dy = a.y - b.y;
      const dist = Math.hypot(dx, dy) || 0.01;
      const f = (dist * dist) / k;
      const ux = (dx / dist) * f;
      const uy = (dy / dist) * f;
      disp.get(e.source)!.x -= ux;
      disp.get(e.source)!.y -= uy;
      disp.get(e.target)!.x += ux;
      disp.get(e.target)!.y += uy;
    }
    for (const id of ids) {
      const d = disp.get(id)!;
      const p = pos.get(id)!;
      // Gentle gravity keeps disconnected parts on screen.
      d.x += (cx - p.x) * 0.02 * k * 0.05;
      d.y += (cy - p.y) * 0.02 * k * 0.05;
      const len = Math.hypot(d.x, d.y) || 1;
      const step = Math.min(len, temp);
      p.x = Math.min(width - 20, Math.max(20, p.x + (d.x / len) * step));
      p.y = Math.min(height - 20, Math.max(20, p.y + (d.y / len) * step));
    }
    temp *= 0.985;
  }
  return pos;
}
