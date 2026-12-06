export type Rect = { x: number; y: number; w: number; h: number };

/**
 * Squarified treemap layout (Bruls, Huizing & van Wijk): fills rect with one
 * box per value, area proportional to value, keeping boxes as close to square
 * as possible so they're easy to read and click. Values must be sorted
 * largest first; zero values get no box.
 */
export function squarify<T>(items: { value: number; item: T }[], rect: Rect): (Rect & { item: T })[] {
  const input = items.filter((i) => i.value > 0);
  const total = input.reduce((s, i) => s + i.value, 0);
  if (total === 0 || rect.w <= 0 || rect.h <= 0) return [];

  const scale = (rect.w * rect.h) / total;
  const out: (Rect & { item: T })[] = [];
  let { x, y, w, h } = rect;
  let row: { area: number; item: T }[] = [];

  const worst = (r: { area: number }[], side: number) => {
    let sum = 0, max = 0, min = Infinity;
    for (const { area } of r) {
      sum += area;
      max = Math.max(max, area);
      min = Math.min(min, area);
    }
    const s2 = sum * sum, side2 = side * side;
    return Math.max((side2 * max) / s2, s2 / (side2 * min));
  };

  const place = () => {
    const sum = row.reduce((s, r) => s + r.area, 0);
    if (w >= h) {
      // A column down the left edge.
      const colW = sum / h;
      let yy = y;
      for (const r of row) {
        const rh = r.area / colW;
        out.push({ x, y: yy, w: colW, h: rh, item: r.item });
        yy += rh;
      }
      x += colW;
      w -= colW;
    } else {
      // A row along the top edge.
      const rowH = sum / w;
      let xx = x;
      for (const r of row) {
        const rw = r.area / rowH;
        out.push({ x: xx, y, w: rw, h: rowH, item: r.item });
        xx += rw;
      }
      y += rowH;
      h -= rowH;
    }
    row = [];
  };

  for (let i = 0; i < input.length; ) {
    const next = { area: input[i].value * scale, item: input[i].item };
    const side = Math.min(w, h);
    if (row.length === 0 || worst([...row, next], side) <= worst(row, side)) {
      row.push(next);
      i++;
    } else {
      place();
    }
  }
  if (row.length) place();
  return out;
}
