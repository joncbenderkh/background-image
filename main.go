// SPDX-License-Identifier: GPL-3.0-or-later

// Command background-image renders the date, a two-month calendar, the time
// in several zones and a daily quote onto the X root window.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/joncbenderkh/background-image/internal/config"
	"github.com/joncbenderkh/background-image/internal/layout"
	"github.com/joncbenderkh/background-image/internal/quote"
	"github.com/joncbenderkh/background-image/internal/render"
	"github.com/joncbenderkh/background-image/internal/units"
	"github.com/joncbenderkh/background-image/internal/xroot"
)

const version = "0.1.0"

func main() {
	if err := run(); err != nil {
		logf(levelErr, "%v", err)
		os.Exit(1)
	}
}

const (
	levelErr     = 3
	levelWarning = 4
)

// logf writes to stderr, with a syslog level prefix when stderr is the
// journal so the unit's LogLevelMax=notice keeps the message.
func logf(level int, format string, args ...any) {
	prefix := ""
	if stderrIsJournal() {
		prefix = fmt.Sprintf("<%d>", level)
	}
	msg := "background-image: " + fmt.Sprintf(format, args...)
	fmt.Fprintln(os.Stderr, prefix+strings.ReplaceAll(msg, "\n", "\n"+prefix))
}

func run() error {
	configPath := flag.String("config", config.DefaultPath(), "path to the TOML config file")
	output := flag.String("o", "", "write a PNG to this path instead of setting the root window")
	size := flag.String("size", "1920x1080", "image size for -o, as WIDTHxHEIGHT")
	install := flag.Bool("install", false, "install and start the user systemd timer, then exit")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return nil
	}
	explicitConfig := false
	flag.Visit(func(f *flag.Flag) { explicitConfig = explicitConfig || f.Name == "config" })
	load := func() (config.Config, error) {
		cfg, unknown, err := config.Load(*configPath, explicitConfig)
		for _, key := range unknown {
			logf(levelWarning, "config %s: unknown key %q ignored", *configPath, key)
		}
		return cfg, err
	}

	switch {
	case *install:
		cfg, err := load()
		if err != nil {
			return err
		}
		return installUnits(cfg, *configPath, explicitConfig)
	case *output != "":
		cfg, err := load()
		if err != nil {
			return err
		}
		return renderPreview(cfg, *output, *size)
	}
	return renderRoot(load)
}

func renderPreview(cfg config.Config, output, size string) error {
	var w, h int
	if _, err := fmt.Sscanf(size, "%dx%d", &w, &h); err != nil {
		return fmt.Errorf("-size %q: %w", size, err)
	}
	painter, err := newPainter(cfg)
	if err != nil {
		return err
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	painter.Paint(img, []image.Rectangle{img.Rect}, compose(cfg, time.Now, true))
	return writePNG(output, img)
}

// renderRoot reaches X before doing anything else, even loading the
// config, so a run without a live X session exits silently: no errors,
// no warnings, no quote fetch.
func renderRoot(load func() (config.Config, error)) error {
	if os.Getenv("DISPLAY") == "" {
		return nil // no X session; the timer can outlive it
	}
	display, err := xroot.Open()
	if err != nil {
		return nil // X server gone (logged out) or unreachable; try next tick
	}
	defer display.Close()
	lock, err := acquireLock()
	if err != nil || lock == nil {
		return err
	}
	defer lock.Close()
	cfg, err := load()
	if err != nil {
		return err
	}

	painter, err := newPainter(cfg)
	if err != nil {
		return err
	}
	img := image.NewRGBA(display.Size())
	painter.Paint(img, display.Monitors(), compose(cfg, time.Now, false))
	return display.SetBackground(img)
}

func newPainter(cfg config.Config) (render.Painter, error) {
	face, err := render.LoadFace(cfg.Font, cfg.FontSize)
	if err != nil && cfg.Font != "" {
		logf(levelWarning, "using embedded Go Mono: %v", err)
		face, err = render.LoadFace("", cfg.FontSize)
	}
	if err != nil {
		return render.Painter{}, err
	}
	fg, _ := config.ParseColor(cfg.Foreground)
	bg, _ := config.ParseColor(cfg.Background)
	return render.Painter{Face: face, Foreground: fg, Background: bg}, nil
}

// compose builds the wallpaper text. A preview shows the cached quote, or
// fetches one, without touching the day's quote state.
// The quote is resolved first, because a fetch can take seconds, and the
// clock is read afterwards so the times drawn are current.
func compose(cfg config.Config, clock func() time.Time, preview bool) []layout.Block {
	var quoteBlock layout.Block
	if q := cfg.Quote; q.Enabled {
		if text := quoteText(q, clock, preview); text != "" {
			quoteBlock = layout.Wrap(text, q.Wrap)
		}
	}
	now := clock()

	firstWeekday, _ := cfg.FirstWeekday()
	zones := make([]layout.Zone, 0, len(cfg.TimeZones))
	for _, tz := range cfg.TimeZones {
		loc, _ := time.LoadLocation(tz.Zone)
		zones = append(zones, layout.Zone{Location: loc, Label: tz.Label})
	}

	sections := []layout.Block{
		{layout.DateLine(now)},
		layout.Calendar(now, firstWeekday),
	}
	if len(zones) > 0 {
		sections = append(sections, layout.Block{layout.ZoneLine(now, zones)})
	}
	if quoteBlock != nil {
		sections = append(sections, quoteBlock)
	}
	return layout.Separated(sections)
}

var httpClient = &http.Client{Timeout: 3 * time.Second}

func quoteText(cfg config.Quote, clock func() time.Time, preview bool) string {
	ctx := context.Background()
	statePath := quote.DefaultStatePath(config.StateDir())
	var q quote.Quote
	var err error
	if preview {
		if q = quote.Cached(statePath); q.Text == "" {
			q, err = quote.Fetch(ctx, httpClient, cfg.URL)
		}
	} else {
		q, err = quote.Daily(ctx, httpClient, cfg.URL, statePath, clock)
	}
	if err != nil {
		logf(levelWarning, "quote: %v", err)
	}
	if q.Text == "" {
		return ""
	}
	if q.Author == "" {
		return q.Text
	}
	return q.Text + "\n\t\t-- " + q.Author
}

// stderrIsJournal reports whether stderr is the journal stream systemd
// connected, not merely inherited JOURNAL_STREAM from an ancestor.
func stderrIsJournal() bool {
	want := os.Getenv("JOURNAL_STREAM")
	if want == "" {
		return false
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(int(os.Stderr.Fd()), &st); err != nil {
		return false
	}
	return want == fmt.Sprintf("%d:%d", st.Dev, st.Ino)
}

// acquireLock serializes root-window updates, as clock.sh's flock did, so
// two concurrent runs cannot leak a retained pixmap. It returns nil without
// error when another run holds the lock.
func acquireLock() (*os.File, error) {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = config.StateDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	f, err := os.OpenFile(filepath.Join(dir, "background-image.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil
		}
		return nil, fmt.Errorf("lock: %w", err)
	}
	return f, nil
}

func installUnits(cfg config.Config, configPath string, explicitConfig bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	if isTemporaryBuild(exe) {
		return fmt.Errorf("refusing to install %s, a temporary go run build; go install first", exe)
	}
	args := []string{exe}
	if explicitConfig {
		abs, err := filepath.Abs(configPath)
		if err != nil {
			return err
		}
		args = append(args, "-config", abs)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := units.Install(ctx, args, cfg.Interval); err != nil {
		return err
	}
	fmt.Printf("installed %s and %s (every %v)\n", units.Service, units.Timer, cfg.Interval)
	return nil
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func isTemporaryBuild(exe string) bool {
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		tmp = os.TempDir()
	}
	return strings.Contains(exe, string(filepath.Separator)+"go-build") ||
		strings.HasPrefix(exe, tmp+string(filepath.Separator))
}
