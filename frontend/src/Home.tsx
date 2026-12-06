import { useEffect, useState } from "react";
import { DiskService, type Volume } from "./api";
import { bytes, percent } from "./format";

type Props = {
  volumes: Volume[];
  error?: string;
  onScan: (path: string) => void;
  onChoose: () => void;
  lastResult?: { path: string; open: () => void };
};

export default function Home({ volumes, error, onScan, onChoose, lastResult }: Props) {
  const [home, setHome] = useState("");
  const [typed, setTyped] = useState("");
  useEffect(() => {
    DiskService.Home().then(setHome).catch(() => {});
  }, []);

  return (
    <div className="screen home">
      <header className="titlebar" />
      <main className="home-main">
        <h1>Where did all my disk space go?</h1>
        <p className="lede">Pick a drive or folder. Diskscope adds up everything inside so you can click down to whatever is hogging the space.</p>

        {error && <div className="error" role="alert">{error}</div>}

        <section>
          <h2>Drives</h2>
          <div className="cards">
            {volumes.map((v) => {
              const used = v.total - v.free;
              return (
                <button key={v.path} className="card drive" onClick={() => onScan(v.path)}>
                  <span className="card-icon" aria-hidden>💽</span>
                  <span className="card-title">{v.name}</span>
                  <span className="card-sub">{v.path}</span>
                  <span className="meter" aria-hidden>
                    <span style={{ width: percent(used, v.total) }} className={used / v.total > 0.9 ? "full" : ""} />
                  </span>
                  <span className="card-sub">
                    {bytes(v.free)} free of {bytes(v.total)}
                  </span>
                </button>
              );
            })}
            {volumes.length === 0 && <p className="muted">No drives found. You can still choose a folder.</p>}
          </div>
        </section>

        <section>
          <h2>Folders</h2>
          <div className="cards">
            {home && (
              <button className="card" onClick={() => onScan(home)}>
                <span className="card-icon" aria-hidden>🏠</span>
                <span className="card-title">Home folder</span>
                <span className="card-sub">{home}</span>
              </button>
            )}
            <button className="card" onClick={onChoose}>
              <span className="card-icon" aria-hidden>📂</span>
              <span className="card-title">Choose a folder…</span>
              <span className="card-sub">Anywhere on this computer</span>
            </button>
            {lastResult && (
              <button className="card" onClick={lastResult.open}>
                <span className="card-icon" aria-hidden>↩︎</span>
                <span className="card-title">Back to last scan</span>
                <span className="card-sub">{lastResult.path}</span>
              </button>
            )}
          </div>
        </section>

        <form
          className="path-form"
          onSubmit={(e) => {
            e.preventDefault();
            if (typed.trim()) onScan(typed.trim());
          }}
        >
          <input
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            placeholder="Or type a path, like ~/Downloads"
            spellCheck={false}
            aria-label="Folder path"
          />
          <button type="submit" className="primary" disabled={!typed.trim()}>
            Scan
          </button>
        </form>
      </main>
    </div>
  );
}
