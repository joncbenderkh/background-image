# CLAUDE.md

Replaces the old `~/.local/bin/clock.sh` + `create_image.sh` (ImageMagick +
hsetroot loop) with a Go binary run by a user systemd timer.

## Decisions

- License: GPL-3.0-or-later (`LICENSE`, SPDX headers in Go files).
- Stack: Go, no shelling out. Rendering with
  `golang.org/x/image` (opentype), X11 via `github.com/jezek/xgb` (root
  pixmap set like hsetroot: `_XROOTPMAP_ID` / `ESETROOT_PMAP_ID`,
  `RetainPermanent`, previous owner killed so pixmaps do not leak), systemd
  via `github.com/coreos/go-systemd/v22/dbus`, config via
  `github.com/BurntSushi/toml`, fortunes read straight from the
  `/usr/share/games/fortune` text files.
- Defaults: white on black, 10s interval, fortune on.
- Version source of truth: `version` const in `main.go` (tag `vX.Y.Z` mirrors it).

## Layout

`main.go` wires `internal/config`, `internal/layout` (date, cal-style
calendar, zone line, wrapping), `internal/fortune`, `internal/render`,
`internal/xroot`, `internal/units`.

## Commands

- Build: `go build ./...`
- Test: `go test ./...`
- Lint: `go vet ./...` and `gofmt -l .` (must print nothing)
- Preview without X: `go run . -o /path/out.png`
- Install timer: `go install . && background-image -install`
