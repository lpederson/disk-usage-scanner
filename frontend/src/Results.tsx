import { useCallback, useEffect, useMemo, useState } from "react";
import { System } from "@wailsio/runtime";
import { DiskService, type DirView, type DoneEvent, type Entry } from "./api";
import { bytes, count, duration, lastSegment, percent } from "./format";
import { color, KIND_LABELS } from "./kinds";
import Treemap, { type Measure } from "./Treemap";

type Props = { done: DoneEvent; onRescan: () => void; onHome: () => void };

const fileManager = System.IsMac() ? "Finder" : System.IsWindows() ? "Explorer" : "file manager";

export default function Results({ done, onRescan, onHome }: Props) {
  const [path, setPath] = useState<string[]>([]);
  const [view, setView] = useState<DirView>();
  const [error, setError] = useState("");
  const [measure, setMeasure] = useState<Measure>("usage");
  const [hovered, setHovered] = useState<string>();

  useEffect(() => {
    let live = true;
    DiskService.Dir(path)
      .then((v) => live && (setView(v), setError("")))
      .catch((e) => live && setError(String(e?.message ?? e)));
    return () => {
      live = false;
    };
  }, [path]);

  const open = useCallback((name: string) => setPath((p) => [...p, name]), []);
  const up = useCallback(() => setPath((p) => p.slice(0, -1)), []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.target as HTMLElement).tagName === "INPUT") return;
      if (e.key === "Backspace" || (e.key === "ArrowUp" && (e.metaKey || e.altKey)) || (e.key === "ArrowLeft" && e.altKey)) {
        e.preventDefault();
        up();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [up]);

  const entries = useMemo(() => {
    const list = [...(view?.entries ?? [])];
    if (measure === "size") list.sort((a, b) => b.size - a.size);
    return list;
  }, [view, measure]);

  // What this folder holds, at any depth, by type of file.
  const kinds = useMemo(
    () =>
      (view?.breakdown ?? [])
        .map((k) => [k.kind, k[measure]] as [string, number])
        .filter(([, v]) => v > 0)
        .sort((a, b) => b[1] - a[1]),
    [view, measure],
  );

  const total = view ? view[measure] : 0;
  const rootName = lastSegment(done.path) || done.path;

  return (
    <div className="screen results">
      <header className="titlebar toolbar">
        <button className="ghost" onClick={onHome} title="Back to drives and folders">
          ← Drives
        </button>
        <nav className="crumbs" aria-label="Folder path">
          <button onClick={() => setPath([])} className={path.length === 0 ? "current" : ""} title={done.path}>
            {rootName}
          </button>
          {path.map((name, i) => (
            <span key={i}>
              <span className="sep">›</span>
              <button onClick={() => setPath(path.slice(0, i + 1))} className={i === path.length - 1 ? "current" : ""}>
                {name}
              </button>
            </span>
          ))}
        </nav>
        <div className="segmented" role="group" aria-label="Measure">
          <button className={measure === "usage" ? "on" : ""} onClick={() => setMeasure("usage")} title="Space actually used on the disk">
            On disk
          </button>
          <button className={measure === "size" ? "on" : ""} onClick={() => setMeasure("size")} title="The files' own sizes">
            File size
          </button>
        </div>
        <button className="ghost" onClick={onRescan} title="Scan this drive or folder again">
          ↻ Rescan
        </button>
      </header>

      {error && <div className="error">{error}</div>}

      {view && (
        <>
          <section className="summary">
            <div className="summary-main">
              <button className="up" onClick={up} disabled={path.length === 0} title="Up one folder (Backspace)">
                ↑
              </button>
              <div>
                <h1>
                  {path.length ? path[path.length - 1] : rootName} <span className="big">{bytes(total)}</span>
                </h1>
                <p className="muted">
                  {count(view.files, "file")} · {count(view.dirs, "folder")}
                  {path.length === 0 && <> · scanned in {duration(Number(done.elapsed))}</>}
                  {path.length === 0 && done.errors > 0 && (
                    <>
                      {" "}
                      · <span className="warn" title={System.IsMac() ? "Give Diskscope Full Disk Access in System Settings › Privacy & Security to include them." : undefined}>
                        {count(done.errors, "folder")} couldn't be read
                      </span>
                    </>
                  )}
                </p>
              </div>
              <button className="ghost" onClick={() => DiskService.Reveal(path)} title={`Show in ${fileManager}`}>
                Show in {fileManager}
              </button>
            </div>
            <div className="kinds" aria-label="Breakdown by type">
              <div className="kind-bar">
                {kinds.map(([k, v]) => (
                  <span key={k} style={{ flexGrow: v, background: color(k) }} title={`${KIND_LABELS[k] ?? k}: ${bytes(v)}`} />
                ))}
              </div>
              <ul className="legend">
                {kinds.slice(0, 7).map(([k, v]) => (
                  <li key={k}>
                    <i style={{ background: color(k) }} />
                    {KIND_LABELS[k] ?? k} <span className="muted">{bytes(v)}</span>
                  </li>
                ))}
              </ul>
            </div>
          </section>

          <div className="panes">
            <Treemap entries={entries} measure={measure} hidden={view.hiddenCount ? { count: view.hiddenCount, value: measure === "usage" ? view.hiddenUsage : view.hiddenSize } : undefined} onOpen={open} hovered={hovered} onHover={setHovered} />
            <List
              entries={entries}
              total={total}
              measure={measure}
              hiddenCount={view.hiddenCount}
              hiddenValue={measure === "usage" ? view.hiddenUsage : view.hiddenSize}
              onOpen={open}
              onReveal={(name) => DiskService.Reveal([...path, name])}
              hovered={hovered}
              onHover={setHovered}
            />
          </div>
        </>
      )}
    </div>
  );
}

type ListProps = {
  entries: Entry[];
  total: number;
  measure: Measure;
  hiddenCount: number;
  hiddenValue: number;
  onOpen: (name: string) => void;
  onReveal: (name: string) => void;
  hovered?: string;
  onHover: (name?: string) => void;
};

function List({ entries, total, measure, hiddenCount, hiddenValue, onOpen, onReveal, hovered, onHover }: ListProps) {
  const biggest = Math.max(1, ...entries.map((e) => e[measure]));
  if (entries.length === 0) return <div className="list empty">This folder is empty. Suspiciously tidy.</div>;
  return (
    <ul className="list" onMouseLeave={() => onHover(undefined)}>
      {entries.map((e) => {
        const openable = e.dir && !e.skipped;
        return (
          <li
            key={e.name}
            className={`${openable ? "openable" : ""} ${hovered === e.name ? "hover" : ""}`}
            onMouseEnter={() => onHover(e.name)}
            onClick={() => openable && onOpen(e.name)}
            onKeyDown={(k) => k.key === "Enter" && openable && onOpen(e.name)}
            tabIndex={0}
          >
            <i className="swatch" style={{ background: color(e.kind) }} />
            <span className="name" title={e.name}>
              {e.dir ? "📁 " : ""}
              {e.name}
              {e.err && <span className="badge warn" title={e.err}>🔒</span>}
              {e.skipped && <span className="badge" title={e.skipped}>skipped</span>}
            </span>
            <span className="bar" aria-hidden>
              <span style={{ width: `${(e[measure] / biggest) * 100}%`, background: color(e.kind) }} />
            </span>
            <span className="size">{bytes(e[measure])}</span>
            <span className="pct muted">{percent(e[measure], total)}</span>
            <span className="meta muted">{e.dir ? count(e.files, "file") : ""}</span>
            <button
              className="reveal"
              title="Show in file manager"
              onClick={(ev) => {
                ev.stopPropagation();
                onReveal(e.name);
              }}
            >
              ↗
            </button>
          </li>
        );
      })}
      {hiddenCount > 0 && (
        <li className="hidden-row">
          <i className="swatch" style={{ background: color("hidden") }} />
          <span className="name muted">{count(hiddenCount, "smaller item")}</span>
          <span className="bar" />
          <span className="size">{bytes(hiddenValue)}</span>
          <span className="pct muted">{percent(hiddenValue, total)}</span>
          <span className="meta" />
          <span />
        </li>
      )}
    </ul>
  );
}
