import { useEffect, useMemo, useRef, useState } from "react";
import type { Entry, Preview } from "./api";
import { bytes } from "./format";
import { color } from "./kinds";
import { squarify, type Rect } from "./squarify";

export type Measure = "usage" | "size";

type Props = {
  entries: Entry[];
  measure: Measure;
  hidden?: { count: number; value: number };
  onOpen: (name: string) => void;
  hovered?: string;
  onHover: (name?: string) => void;
};

const MAX_TILES = 150;
const HEADER = 20; // px reserved for a folder's label

type Tile = { entry?: Entry; hiddenCount?: number; value: number };

/** One tile per item in the folder; folders also show their biggest contents. */
export default function Treemap({ entries, measure, hidden, onOpen, hovered, onHover }: Props) {
  const ref = useRef<HTMLDivElement>(null);
  const [size, setSize] = useState({ w: 0, h: 0 });

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setSize({ w: e.contentRect.width, h: e.contentRect.height }));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const tiles = useMemo(() => {
    const items: { value: number; item: Tile }[] = entries
      .slice(0, MAX_TILES)
      .map((e) => ({ value: e[measure], item: { entry: e, value: e[measure] } }));
    let rest = entries.slice(MAX_TILES).reduce((s, e) => s + e[measure], 0);
    let restCount = Math.max(0, entries.length - MAX_TILES);
    if (hidden) {
      rest += hidden.value;
      restCount += hidden.count;
    }
    if (rest > 0) items.push({ value: rest, item: { hiddenCount: restCount, value: rest } });
    items.sort((a, b) => b.value - a.value);
    return squarify(items, { x: 0, y: 0, w: size.w, h: size.h });
  }, [entries, measure, hidden, size]);

  return (
    <div className="treemap" ref={ref} onMouseLeave={() => onHover(undefined)}>
      {tiles.map(({ item, ...r }) =>
        item.entry ? (
          <TileView key={item.entry.name} entry={item.entry} rect={r} measure={measure} onOpen={onOpen} hovered={hovered === item.entry.name} onHover={onHover} />
        ) : (
          <div key="__rest" className="tile rest" style={box(r)} title={`${item.hiddenCount} smaller items · ${bytes(item.value)}`}>
            {r.w > 70 && r.h > 30 && <span className="label">{item.hiddenCount} more</span>}
          </div>
        ),
      )}
      {tiles.length === 0 && size.w > 0 && <div className="treemap-empty">Nothing here takes up any space.</div>}
    </div>
  );
}

function TileView({ entry, rect, measure, onOpen, hovered, onHover }: { entry: Entry; rect: Rect; measure: Measure; onOpen: (n: string) => void; hovered: boolean; onHover: (n?: string) => void }) {
  const openable = entry.dir && !entry.skipped;
  const showLabel = rect.w > 56 && rect.h > 28;
  const inner = useMemo(() => {
    if (!entry.dir || !entry.preview?.length || rect.w < 40 || rect.h < HEADER + 24) return [];
    const area = { x: 2, y: HEADER, w: rect.w - 4, h: rect.h - HEADER - 2 };
    const shown = entry.preview.reduce((s, p) => s + p[measure], 0);
    const items: { value: number; item: Preview | null }[] = entry.preview.map((p) => ({ value: p[measure], item: p }));
    const rest = entry[measure] - shown;
    if (rest > 0) items.push({ value: rest, item: null });
    items.sort((a, b) => b.value - a.value);
    return squarify(items, area);
  }, [entry, rect.w, rect.h, measure]);

  return (
    <div
      className={`tile ${entry.dir ? "dir" : "file"} ${openable ? "openable" : ""} ${hovered ? "hover" : ""}`}
      style={{ ...box(rect), ["--c" as string]: color(entry.kind) }}
      onClick={() => openable && onOpen(entry.name)}
      onMouseEnter={() => onHover(entry.name)}
      title={`${entry.name}\n${bytes(entry[measure])}${entry.dir ? ` · ${entry.files.toLocaleString()} files` : ""}`}
    >
      {inner.map(({ item, ...r }, i) => (
        <div key={i} className={`sub ${item ? "" : "sub-rest"}`} style={{ ...box(r), ["--c" as string]: color(item?.kind ?? "hidden") }} />
      ))}
      {showLabel && (
        <span className="label">
          <span className="label-name">{entry.name}</span>
          {rect.w > 120 && <span className="label-size">{bytes(entry[measure])}</span>}
        </span>
      )}
    </div>
  );
}

const box = (r: Rect) => ({ left: r.x, top: r.y, width: Math.max(0, r.w), height: Math.max(0, r.h) });
