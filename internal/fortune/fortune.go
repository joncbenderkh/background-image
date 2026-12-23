// SPDX-License-Identifier: GPL-3.0-or-later

// Package fortune picks short fortunes from fortune(6) data files and keeps
// the current one between runs so it rotates on its own schedule.
package fortune

import (
	"bufio"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Current returns the fortune cached at statePath, replacing it with a new
// pick from dir once it is older than rotate. A failure to save the new
// pick is returned alongside it, so the caller can still show it.
func Current(dir, statePath string, maxLength int, rotate time.Duration, now time.Time) (string, error) {
	if info, err := os.Stat(statePath); err == nil && fresh(now.Sub(info.ModTime()), rotate) {
		if text, err := os.ReadFile(statePath); err == nil {
			return string(text), nil
		}
	}
	text, err := Pick(dir, maxLength)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(statePath), 0o755); err != nil {
		return text, err
	}
	return text, os.WriteFile(statePath, []byte(text), 0o644)
}

// Pick chooses uniformly among the fortunes in dir no longer than maxLength
// bytes, like fortune -s -n maxLength.
func Pick(dir string, maxLength int) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var short []string
	var readErr error
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != "" {
			continue
		}
		all, err := read(filepath.Join(dir, e.Name()))
		if err != nil {
			readErr = err
			continue
		}
		for _, f := range all {
			if len(f) <= maxLength {
				short = append(short, f)
			}
		}
	}
	if len(short) == 0 {
		return "", errors.Join(errors.New("fortune: no fortunes found in "+dir), readErr)
	}
	return short[rand.IntN(len(short))], nil
}

func read(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var fortunes []string
	var cur strings.Builder
	flush := func() {
		if s := trimBlankLines(cur.String()); s != "" {
			fortunes = append(fortunes, s)
		}
		cur.Reset()
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		if sc.Text() == "%" {
			flush()
			continue
		}
		cur.WriteString(sc.Text())
		cur.WriteByte('\n')
	}
	flush()
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return fortunes, nil
}

func DefaultStatePath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		dir = filepath.Join(os.Getenv("HOME"), ".local", "state")
	}
	return filepath.Join(dir, "background-image", "fortune.txt")
}

// fresh treats a negative age (state written while the clock ran ahead) as
// stale, so a corrected clock cannot pin one fortune for hours.
func fresh(age, rotate time.Duration) bool {
	return age >= 0 && age < rotate
}

// trimBlankLines drops empty or whitespace-only lines at either end but
// keeps the indentation of the first real line, which ASCII art needs.
func trimBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
