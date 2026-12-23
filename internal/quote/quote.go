// SPDX-License-Identifier: GPL-3.0-or-later

// Package quote fetches one random quote a day from a dummyjson-style API
// (https://dummyjson.com/docs/quotes) and caches it between runs.
package quote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	DefaultURL = "https://dummyjson.com/quotes/random"
	// RetryAfter spaces out fetch attempts while the API is unreachable.
	RetryAfter = 5 * time.Minute

	maxResponseBytes = 64 << 10
	dayFormat        = "2006-01-02"
)

type Quote struct {
	Text   string `json:"quote"`
	Author string `json:"author"`
}

type state struct {
	Day         string    `json:"day"`
	Quote       Quote     `json:"quote"`
	AttemptedAt time.Time `json:"attempted_at"`
}

// Daily returns today's quote. The first call after local midnight fetches
// a new one; until that succeeds, the previous quote stays up and failed
// fetches are retried at most every RetryAfter. An error is returned only
// for a fetch that was attempted and failed, alongside the quote to show.
func Daily(ctx context.Context, client *http.Client, url, statePath string, now time.Time) (Quote, error) {
	st := load(statePath)
	today := now.Format(dayFormat)
	if st.Day == today || retryPending(st.AttemptedAt, now) {
		return st.Quote, nil
	}
	q, err := Fetch(ctx, client, url)
	if err != nil {
		st.AttemptedAt = now
		return st.Quote, errors.Join(err, save(statePath, st))
	}
	return q, save(statePath, state{Day: today, Quote: q})
}

// Cached returns the stored quote without fetching or writing anything.
func Cached(statePath string) Quote {
	return load(statePath).Quote
}

func Fetch(ctx context.Context, client *http.Client, url string) (Quote, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Quote{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Quote{}, fmt.Errorf("fetch quote: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Quote{}, fmt.Errorf("fetch quote: %s", resp.Status)
	}
	var q Quote
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&q); err != nil {
		return Quote{}, fmt.Errorf("fetch quote: %w", err)
	}
	if q.Text == "" {
		return Quote{}, errors.New("fetch quote: response has no quote")
	}
	return q, nil
}

func load(path string) state {
	var st state
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &st)
	}
	return st
}

func save(path string, st state) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func retryPending(attempted, now time.Time) bool {
	since := now.Sub(attempted)
	return since >= 0 && since < RetryAfter
}

func DefaultStatePath(stateDir string) string {
	return filepath.Join(stateDir, "quote.json")
}
