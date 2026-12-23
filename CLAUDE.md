# CLAUDE.md

Replaces the old `~/.local/bin/clock.sh` + `create_image.sh` (ImageMagick +
hsetroot loop) with a Go binary run by a user systemd timer.

## Issue tracker

Issues live in **cairn**, not GitHub: workspace `background-image`
(`e606507a70a5b328`), project `BGI`, through the `cairn` MCP server (every
tool but `whoami`/`list_workspaces` takes `workspace: "e606507a70a5b328"`).
Pick columns by `state` (`backlog`, `unstarted`, `started`, `completed`,
`canceled`), never by name. Name the id in branches (`bgi-3-short-name`) and
link it in PR bodies (`Implements
[BGI-3](https://cairn.joncbender.workers.dev/w/e606507a70a5b328/issue/BGI-3)`);
no GitHub closing keywords. The workflow (start, reference, finish) is in
`~/projects/CLAUDE.md`.

## Decisions

- License: GPL-3.0-or-later (`LICENSE`, SPDX headers in Go files).
- Stack: Go, no shelling out. Rendering with
  `golang.org/x/image` (opentype), X11 via `github.com/jezek/xgb` (root
  pixmap set like hsetroot: `_XROOTPMAP_ID` / `ESETROOT_PMAP_ID`,
  `RetainPermanent`, previous owner killed so pixmaps do not leak), systemd
  via `github.com/coreos/go-systemd/v22/dbus`, config via
  `go.yaml.in/yaml/v3` (`config.yaml`; unknown keys warn), the daily quote via `net/http` from
  `https://dummyjson.com/quotes/random` (cached per local day in the state
  dir, retried every 5 minutes while offline).
- Defaults: white on black, 10s interval, quote on.
- Version source of truth: `version` const in `main.go` (tag `vX.Y.Z` mirrors it).

## Layout

`main.go` wires `internal/config`, `internal/layout` (date, cal-style
calendar, zone line, wrapping), `internal/quote`, `internal/render`,
`internal/xroot`, `internal/units`.

## Commands

- Build: `go build ./...`
- Test: `go test ./...`
- Lint: `go vet ./...` and `gofmt -l .` (must print nothing)
- Preview without X: `go run . -o /path/out.png`
- Install timer: `go install . && background-image -install`
