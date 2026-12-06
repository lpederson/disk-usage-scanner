import type { ProgressEvent, Volume } from "./api";
import { bytes, duration, middle, percent } from "./format";

type Props = { path: string; progress?: ProgressEvent; volume?: Volume; onCancel: () => void };

export default function Scanning({ path, progress, volume, onCancel }: Props) {
  const found = progress?.bytes ?? 0;
  // When scanning a whole drive we know roughly how much there is to find.
  const expected = volume ? volume.total - volume.free : 0;
  const fraction = expected > 0 ? Math.min(found / expected, 0.99) : 0;

  return (
    <div className="screen scanning">
      <header className="titlebar" />
      <main className="scan-main">
        <div className={`pulse ${expected ? "" : "indeterminate"}`} aria-hidden>
          <svg viewBox="0 0 120 120">
            <circle cx="60" cy="60" r="52" className="track" />
            <circle
              cx="60"
              cy="60"
              r="52"
              className="arc"
              style={expected ? { strokeDasharray: `${fraction * 326.7} 326.7` } : undefined}
            />
          </svg>
          {expected > 0 && <span className="pct">{percent(found, expected)}</span>}
        </div>
        <h1>Scanning {middle(path, 48)}</h1>
        <div className="stats" aria-live="polite">
          <div>
            <strong>{bytes(found)}</strong>
            <span>found</span>
          </div>
          <div>
            <strong>{(progress?.files ?? 0).toLocaleString()}</strong>
            <span>files</span>
          </div>
          <div>
            <strong>{(progress?.dirs ?? 0).toLocaleString()}</strong>
            <span>folders</span>
          </div>
          <div>
            <strong>{duration(Number(progress?.elapsed ?? 0))}</strong>
            <span>elapsed</span>
          </div>
        </div>
        <p className="scan-path" title={progress?.current}>
          {progress?.current ? middle(progress.current, 80) : "Starting…"}
        </p>
        <button onClick={onCancel}>Cancel</button>
      </main>
    </div>
  );
}
