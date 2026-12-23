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
	"strings"
	"time"
)

const (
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
// fetches are retried at most every RetryAfter within the day. The attempt
// is recorded before fetching, so when the state cannot be written nothing
// is fetched at all. If only the final save fails (a disk fault), the old
// quote stays up and the day's quote is fetched again after RetryAfter. An error
// comes back only for a failed attempt, alongside the quote to show. The
// clock is read again after the fetch, so a fetch that ends past midnight
// counts for the new day.
func Daily(ctx context.Context, client *http.Client, url, statePath string, clock func() time.Time) (Quote, error) {
	st := load(statePath)
	now := clock()
	today := now.Format(dayFormat)
	if st.Day == today || retryPending(st.AttemptedAt, now) {
		return st.Quote, nil
	}
	attempt := st
	attempt.AttemptedAt = now
	if err := save(statePath, attempt); err != nil {
		return st.Quote, fmt.Errorf("quote state not writable, not fetching: %w", err)
	}
	q, err := Fetch(ctx, client, url)
	if err != nil {
		return st.Quote, err
	}
	if err := save(statePath, state{Day: clock().Format(dayFormat), Quote: q}); err != nil {
		return st.Quote, err // showing q now would flip back to st.Quote next run
	}
	return q, nil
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
	if strings.TrimSpace(q.Text) == "" {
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

// retryPending holds off a new attempt for RetryAfter, but never past
// midnight: the first run of a new day always tries.
func retryPending(attempted, now time.Time) bool {
	since := now.Sub(attempted)
	sameDay := attempted.In(now.Location()).Format(dayFormat) == now.Format(dayFormat)
	return sameDay && since >= 0 && since < RetryAfter
}

func DefaultStatePath(stateDir string) string {
	return filepath.Join(stateDir, "quote.json")
}
