# Diskscope

A desktop app that shows where your disk space went. Pick a drive or folder
and Diskscope scans it. Then click down through a treemap and a sorted list to
whatever is taking up the room.

It is built with **Go** and **React + TypeScript**, using
[Wails v3](https://v3.wails.io). It is a native window, not a browser tab, and
ships as one small binary for macOS, Windows or Linux.

![Diskscope showing a home folder broken down by size and file type](docs/screenshot.png)

## Features

- **Fast, concurrent scanning.** Folders are read in parallel by a bounded pool
  of goroutines, so a deep tree never spawns unbounded goroutines and can't
  deadlock. A progress screen shows live file, folder and byte counts. When
  you scan a whole drive, it also shows how far through you are.
- **Real disk usage, like `du`.** "On disk" counts the blocks actually
  allocated, so sparse and compressed files show their true footprint. "File
  size" shows the sizes the files report. Hard links are counted once, and
  symlinks are never followed, so nothing is counted twice and loops are
  impossible.
- **Click to drill down.** A squarified treemap shows each folder's biggest
  contents inside it. Next to it is a sorted list with share-of-parent bars,
  plus breadcrumbs and keyboard navigation (Backspace goes up). Everything
  is in memory after one scan, so moving between folders is instant.
- **What's it made of?** Every folder is totalled by file type (video, images,
  archives, code…), so you can see at a glance that a folder is mostly
  forgotten disk images.
- **Native touches:** a system folder picker, "Show in Finder / Explorer",
  and a drive list with free space. On macOS it scans the data volume rather
  than the read-only system volume, and hides Recovery and Preboot volumes.
- **Stays on one drive** by default (like `du -x`), so scanning `/` doesn't
  wander into network shares or external disks. Unreadable folders are
  flagged rather than stopping the scan.

## How it's built

```
main.go                 Wails app: window, native dialog, typed events
internal/scan           the concurrent scanner (no GUI code; fully tested)
internal/app            the service the frontend calls: scan, browse, reveal
internal/volumes        drive listing per OS (build-tagged: darwin, linux, windows)
internal/reveal         "Show in Finder / Explorer / file manager"
frontend/src            React + TypeScript UI
frontend/bindings       TypeScript bindings generated from the Go service
```

- **The Go service is the API.** Every exported method on `DiskService`
  (`StartScan`, `Dir`, `Volumes`, `Reveal`…) can be called from TypeScript
  with full types. Wails generates the bindings from the Go source, Go doc
  comments included.
- **Progress is pushed, not polled.** The scanner keeps atomic counters. The
  service emits a typed `scan:progress` event several times a second, and one
  `scan:done` event at the end. Events carry a scan ID so a superseded scan
  can't overwrite a newer one. The frontend also handles a done event that
  arrives before its `StartScan` call has returned.
- **Big folders stay snappy.** A folder view returns at most 400 entries; the
  rest are summed into a single "smaller items" row.
- **The scanner knows nothing about the GUI.** The window wiring is injected
  into the service as two functions (emit an event, show a folder picker), so
  everything below `main.go` is tested with plain `go test`.

## Running it

You need Go 1.26+, Node 20+ and the Wails CLI:

```sh
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
wails3 doctor            # checks platform dependencies (WebKitGTK on Linux)

wails3 dev               # live-reloading development build
wails3 build             # production app in bin/
wails3 package           # .app / installer / AppImage
```

### Releases

Pushing a version tag builds the app for macOS (universal), Windows and Linux
and attaches the builds, plus a `SHA256SUMS.txt`, to a GitHub Release:

```sh
git tag v1.0.0 && git push origin v1.0.0
```

The macOS build is ad-hoc signed only, so the first launch needs
right-click → Open (or `xattr -dr com.apple.quarantine diskscope.app`).

Tests:

```sh
go test -race ./internal/...
cd frontend && npx tsc --noEmit
```

On macOS, some folders (Mail, Messages, other apps' containers) need **Full
Disk Access** before any app can read them. Diskscope counts them as
unreadable and says so; grant access in System Settings › Privacy & Security
to include them.
