import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import { DiskService, type DoneEvent, type ProgressEvent, type Volume } from "./api";
import Home from "./Home";
import Scanning from "./Scanning";
import Results from "./Results";

type Screen =
  | { name: "home"; error?: string }
  | { name: "scanning"; path: string; progress?: ProgressEvent; volume?: Volume }
  | { name: "results"; path: string; done: DoneEvent };

export default function App() {
  const [screen, setScreen] = useState<Screen>({ name: "home" });
  const [volumes, setVolumes] = useState<Volume[]>([]);
  const [lastResult, setLastResult] = useState<Extract<Screen, { name: "results" }>>();
  const scanId = useRef(0);
  // A fast scan can finish before StartScan's reply (with its ID) arrives, so
  // events for not-yet-known scans are held here until the ID is known.
  const early = useRef(new Map<number, DoneEvent>());

  const refreshVolumes = useCallback(() => {
    DiskService.Volumes().then((v) => setVolumes(v ?? [])).catch(() => {});
  }, []);
  useEffect(refreshVolumes, [refreshVolumes]);

  const finish = useCallback((d: DoneEvent) => {
    if (d.cancelled) {
      setScreen({ name: "home" });
    } else if (d.error) {
      setScreen({ name: "home", error: d.error });
    } else {
      const result = { name: "results" as const, path: d.path, done: d };
      setLastResult(result);
      setScreen(result);
    }
  }, []);

  useEffect(() => {
    // Events from older, superseded scans are ignored by ID.
    const offProgress = Events.On("scan:progress", (ev) => {
      const p = ev.data;
      if (p.scanId !== scanId.current) return;
      setScreen((s) => (s.name === "scanning" ? { ...s, progress: p } : s));
    });
    const offDone = Events.On("scan:done", (ev) => {
      const d = ev.data;
      if (d.scanId === scanId.current) finish(d);
      else if (d.scanId > scanId.current) early.current.set(d.scanId, d);
    });
    return () => {
      offProgress();
      offDone();
    };
  }, [finish]);

  const scan = useCallback(
    async (path: string) => {
      try {
        const vol = volumes.find((v) => v.path === path);
        setScreen({ name: "scanning", path, volume: vol });
        const id = await DiskService.StartScan(path);
        scanId.current = id;
        const done = early.current.get(id);
        early.current.clear();
        if (done) finish(done);
      } catch (err) {
        setScreen({ name: "home", error: String(err instanceof Error ? err.message : err) });
      }
    },
    [volumes, finish],
  );

  const choose = useCallback(async () => {
    const path = await DiskService.ChooseFolder().catch(() => "");
    if (path) scan(path);
  }, [scan]);

  const goHome = useCallback(() => {
    refreshVolumes();
    setScreen({ name: "home" });
  }, [refreshVolumes]);

  switch (screen.name) {
    case "home":
      return (
        <Home
          volumes={volumes}
          error={screen.error}
          onScan={scan}
          onChoose={choose}
          lastResult={lastResult ? { path: lastResult.path, open: () => setScreen(lastResult) } : undefined}
        />
      );
    case "scanning":
      return (
        <Scanning
          path={screen.path}
          progress={screen.progress}
          volume={screen.volume}
          onCancel={() => DiskService.Cancel()}
        />
      );
    case "results":
      return <Results key={screen.done.scanId} done={screen.done} onRescan={() => scan(screen.path)} onHome={goHome} />;
  }
}
