// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/joncbenderkh/background-image/internal/config"
	"github.com/joncbenderkh/background-image/internal/layout"
)

// quoteServer serves one fixed quote and counts requests.
func quoteServer(t *testing.T) (config.Quote, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, `{"quote":"hello","author":"someone"}`)
	}))
	t.Cleanup(srv.Close)
	return config.Quote{Enabled: true, URL: srv.URL, Wrap: 80}, &hits
}

func TestComposeSkipsUnavailableQuote(t *testing.T) {
	cfg := config.Default()
	cfg.Quote.URL = "http://127.0.0.1:1/unreachable"
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	blocks := compose(cfg, time.Now, false)
	if len(blocks) != 5 {
		t.Fatalf("got %d blocks, want date, calendar and zones with separators", len(blocks))
	}
}

func TestComposeShowsQuoteWithAuthor(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Quote, _ = quoteServer(t)
	blocks := compose(cfg, time.Now, false)
	if len(blocks) != 7 {
		t.Fatalf("got %d blocks, want the quote included", len(blocks))
	}
	last := blocks[len(blocks)-1]
	if len(last) != 2 || last[0].String() != "hello" || last[1].String() != "                -- someone" {
		t.Errorf("quote block %q", last)
	}
}

func TestPreviewLeavesQuoteStateAlone(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	cfg := config.Default()
	cfg.Quote, _ = quoteServer(t)
	if blocks := compose(cfg, time.Now, true); len(blocks) != 7 {
		t.Fatalf("got %d blocks, want the quote included", len(blocks))
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Errorf("preview wrote state: %v", entries)
	}
}

func TestLockIsExclusive(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	first, err := acquireLock()
	if err != nil || first == nil {
		t.Fatalf("first lock: %v, %v", first, err)
	}
	defer first.Close()
	second, err := acquireLock()
	if err != nil || second != nil {
		t.Fatalf("second lock while held: %v, %v", second, err)
	}
}

func TestMissingFontFallsBackToEmbedded(t *testing.T) {
	cfg := config.Default()
	cfg.Font = filepath.Join(t.TempDir(), "missing.ttf")
	if _, err := newPainter(cfg); err != nil {
		t.Fatalf("missing font: %v", err)
	}
}

func TestLockAvoidsSharedTmpWithoutRuntimeDir(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	lock, err := acquireLock()
	if err != nil || lock == nil {
		t.Fatalf("lock: %v, %v", lock, err)
	}
	defer lock.Close()
	if want := filepath.Join(state, "background-image", "background-image.lock"); lock.Name() != want {
		t.Errorf("lock at %s, want %s", lock.Name(), want)
	}
}

func TestStderrIsJournalChecksDevice(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "0:0")
	if stderrIsJournal() {
		t.Error("inherited JOURNAL_STREAM taken for the journal")
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(int(os.Stderr.Fd()), &st); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JOURNAL_STREAM", fmt.Sprintf("%d:%d", st.Dev, st.Ino))
	if !stderrIsJournal() {
		t.Error("matching JOURNAL_STREAM not recognised")
	}
}

func TestRootRunWithoutXIsSilent(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	loaded := false
	load := func() (config.Config, error) {
		loaded = true
		return config.Config{}, errors.New("invalid config")
	}
	for _, display := range []string{"", ":99"} {
		t.Setenv("DISPLAY", display)
		if err := renderRoot(load); err != nil {
			t.Errorf("DISPLAY=%q: %v", display, err)
		}
	}
	if loaded {
		t.Error("config loaded without an X server")
	}
	if entries, _ := os.ReadDir(state); len(entries) != 0 {
		t.Errorf("run without X touched state: %v", entries)
	}
}

func TestComposeSkipsQuoteWhenStateUnwritable(t *testing.T) {
	state := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(state, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", state) // a file, so the state dir cannot be created
	cfg := config.Default()
	cfg.Quote, _ = quoteServer(t)
	if blocks := compose(cfg, time.Now, false); len(blocks) != 5 {
		t.Fatalf("got %d blocks, want no quote: nothing is fetched without writable state", len(blocks))
	}
}

func TestIsTemporaryBuild(t *testing.T) {
	tmp := filepath.Join(os.TempDir(), "go-build123", "b001", "exe", "background-image")
	if !isTemporaryBuild(tmp) {
		t.Errorf("%s not detected", tmp)
	}
	if isTemporaryBuild("/home/user/go/bin/background-image") {
		t.Error("installed binary rejected")
	}
}

func TestLogfPrefixesEveryLine(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = saved }()
	var st syscall.Stat_t
	if err := syscall.Fstat(int(w.Fd()), &st); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JOURNAL_STREAM", fmt.Sprintf("%d:%d", st.Dev, st.Ino))
	logf(levelWarning, "a\nb")
	w.Close()
	out, _ := io.ReadAll(r)
	if got := string(out); got != "<4>background-image: a\n<4>b\n" {
		t.Errorf("got %q", got)
	}
}

func TestComposeSeparatesEverySection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	full := config.Default()
	full.Quote, _ = quoteServer(t)
	bare := config.Default()
	bare.TimeZones = nil
	bare.Quote.Enabled = false

	for name, tc := range map[string]struct {
		cfg    config.Config
		blocks int
	}{"all sections": {full, 7}, "date and calendar only": {bare, 3}} {
		blocks := compose(tc.cfg, time.Now, true)
		if len(blocks) != tc.blocks {
			t.Fatalf("%s: got %d blocks, want %d", name, len(blocks), tc.blocks)
		}
		for i, b := range blocks {
			if isSeparator := b[0].String() == "---------"; isSeparator != (i%2 == 1) {
				t.Errorf("%s: block %d separator=%v", name, i, isSeparator)
			}
		}
	}
}

func TestPreviewWithCachedQuoteMakesNoRequest(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg := config.Default()
	var hits *atomic.Int32
	cfg.Quote, hits = quoteServer(t)
	compose(cfg, time.Now, false) // caches today's quote
	compose(cfg, time.Now, true)
	if n := hits.Load(); n != 1 {
		t.Errorf("%d requests, want 1: the preview should reuse the cache", n)
	}
}

func TestComposeReadsClockAfterQuote(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Quote, _ = quoteServer(t)
	base := time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local)
	calls := 0
	clock := func() time.Time {
		calls++
		return base.Add(time.Duration(calls) * time.Second)
	}
	blocks := compose(cfg, clock, false)
	want := layout.DateLine(base.Add(time.Duration(calls) * time.Second)).String()
	if got := blocks[0][0].String(); calls < 2 || got != want {
		t.Errorf("date line %q after %d clock reads, want %q: the last read, after the quote", got, calls, want)
	}
}
