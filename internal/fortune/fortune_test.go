// SPDX-License-Identifier: GPL-3.0-or-later

package fortune

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPickSkipsLongFortunesAndIndexFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "cookie"), "short one\n%\nthis fortune is far too long to be picked\n%\n")
	writeFile(t, filepath.Join(dir, "cookie.dat"), "binary index")
	for range 20 {
		got, err := Pick(dir, 12)
		if err != nil {
			t.Fatal(err)
		}
		if got != "short one" {
			t.Fatalf("picked %q", got)
		}
	}
}

func TestPickEmpty(t *testing.T) {
	if _, err := Pick(t.TempDir(), 100); err == nil {
		t.Error("empty dir accepted")
	}
}

func TestCurrentRotates(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "cookie"), "new\n")
	state := filepath.Join(t.TempDir(), "sub", "fortune.txt")

	if got, _ := Current(dir, state, 100, time.Minute, time.Now()); got != "new" {
		t.Fatalf("first pick %q", got)
	}
	writeFile(t, state, "cached")
	now := time.Now()
	if got, _ := Current(dir, state, 100, time.Minute, now); got != "cached" {
		t.Errorf("within rotation got %q", got)
	}
	if got, _ := Current(dir, state, 100, time.Minute, now.Add(2*time.Minute)); got != "new" {
		t.Errorf("after rotation got %q", got)
	}
}

func TestPickSkipsUnreadableFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "good"), "readable\n")
	locked := filepath.Join(dir, "locked")
	writeFile(t, locked, "secret\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(locked); err == nil {
		t.Skip("running with permission to read mode-000 files")
	}
	for range 10 {
		if got, err := Pick(dir, 100); err != nil || got != "readable" {
			t.Fatalf("Pick = %q, %v", got, err)
		}
	}
}

func TestCurrentRotatesFutureDatedState(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "cookie"), "new\n")
	state := filepath.Join(t.TempDir(), "fortune.txt")
	writeFile(t, state, "old")
	now := time.Now()
	if err := os.Chtimes(state, now.Add(24*time.Hour), now.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := Current(dir, state, 100, time.Minute, now.Add(time.Hour)); got != "new" {
		t.Errorf("future-dated state kept %q", got)
	}
}

func TestPickTrimsBlankEdgeLines(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "cookie"), "\n  \n   /\\ art\n\n")
	if got, err := Pick(dir, 100); err != nil || got != "   /\\ art" {
		t.Errorf("Pick = %q, %v", got, err)
	}
}
