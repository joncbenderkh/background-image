// SPDX-License-Identifier: GPL-3.0-or-later

package quote

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// server answers with quote n on its n-th request, or fails while down is set.
func server(t *testing.T, down *atomic.Bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		if down != nil && down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, `{"id":%d,"quote":"quote %d","author":"author %d"}`, n, n, n)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func fixed(t time.Time) func() time.Time { return func() time.Time { return t } }

func at(day, hour int) time.Time {
	return time.Date(2026, 12, day, hour, 0, 0, 0, time.Local)
}

func TestDailyFetchesOncePerDay(t *testing.T) {
	srv, hits := server(t, nil)
	state := filepath.Join(t.TempDir(), "sub", "quote.json")
	ctx := context.Background()

	for _, now := range []time.Time{at(23, 9), at(23, 12), at(23, 23)} {
		q, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(now))
		if err != nil || q != (Quote{Text: "quote 1", Author: "author 1"}) {
			t.Fatalf("%v: got %+v, %v", now, q, err)
		}
	}
	q, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(at(24, 0)))
	if err != nil || q.Text != "quote 2" {
		t.Fatalf("after midnight got %+v, %v", q, err)
	}
	if n := hits.Load(); n != 2 {
		t.Errorf("%d requests, want 2", n)
	}
}

func TestDailyKeepsLastQuoteWhileOfflineAndBacksOff(t *testing.T) {
	var down atomic.Bool
	srv, hits := server(t, &down)
	state := filepath.Join(t.TempDir(), "quote.json")
	ctx := context.Background()
	if _, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(at(23, 9))); err != nil {
		t.Fatal(err)
	}

	down.Store(true)
	midnight := at(24, 0)
	q, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(midnight))
	if err == nil || q.Text != "quote 1" {
		t.Fatalf("offline got %+v, %v; want yesterday's quote and an error", q, err)
	}
	if q, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(midnight.Add(time.Minute))); err != nil || q.Text != "quote 1" {
		t.Fatalf("within backoff got %+v, %v", q, err)
	}
	if n := hits.Load(); n != 2 {
		t.Errorf("%d requests during backoff, want 2", n)
	}

	down.Store(false)
	if q, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(midnight.Add(RetryAfter))); err != nil || q.Text != "quote 3" {
		t.Fatalf("after backoff got %+v, %v", q, err)
	}
}

func TestFetchRejectsBadResponses(t *testing.T) {
	for name, body := range map[string]string{"empty quote": `{"quote":""}`, "blank quote": `{"quote":"  \n "}`, "not json": `<html>`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, body)
		}))
		if _, err := Fetch(context.Background(), srv.Client(), srv.URL); err == nil {
			t.Errorf("%s accepted", name)
		}
		srv.Close()
	}
}

func TestCachedDoesNotFetch(t *testing.T) {
	if q := Cached(filepath.Join(t.TempDir(), "none.json")); q != (Quote{}) {
		t.Errorf("got %+v", q)
	}
}

func TestDailyRetriesRightAfterMidnight(t *testing.T) {
	var down atomic.Bool
	srv, hits := server(t, &down)
	state := filepath.Join(t.TempDir(), "quote.json")
	ctx := context.Background()
	lateEvening := time.Date(2026, 12, 23, 23, 59, 0, 0, time.Local)
	if _, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(lateEvening.Add(-24*time.Hour))); err != nil {
		t.Fatal(err)
	}
	down.Store(true)
	if _, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(lateEvening)); err == nil {
		t.Fatal("offline fetch reported no error")
	}
	down.Store(false)
	q, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(lateEvening.Add(time.Minute)))
	if err != nil || q.Text != "quote 3" || hits.Load() != 3 {
		t.Errorf("at midnight got %+v, %v after %d requests; want a fresh fetch", q, err, hits.Load())
	}
}

func TestDailyDoesNotFetchWhenStateUnwritable(t *testing.T) {
	srv, hits := server(t, nil)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(blocker, "quote.json")
	for i := range 5 {
		if _, err := Daily(context.Background(), srv.Client(), srv.URL, state, fixed(at(23, 9).Add(time.Duration(i)*10*time.Second))); err == nil {
			t.Fatal("unwritable state reported no error")
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("%d requests with unwritable state, want 0", n)
	}
}

func TestDailyFetchEndingAfterMidnightCountsForNewDay(t *testing.T) {
	srv, hits := server(t, nil)
	state := filepath.Join(t.TempDir(), "quote.json")
	ctx := context.Background()
	times := []time.Time{at(24, 0).Add(-time.Second), at(24, 0).Add(time.Second)}
	clock := func() time.Time {
		now := times[0]
		if len(times) > 1 {
			times = times[1:]
		}
		return now
	}
	if _, err := Daily(ctx, srv.Client(), srv.URL, state, clock); err != nil {
		t.Fatal(err)
	}
	if _, err := Daily(ctx, srv.Client(), srv.URL, state, fixed(at(24, 0).Add(10*time.Second))); err != nil {
		t.Fatal(err)
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("%d requests, want 1: the quote fetched across midnight belongs to the new day", n)
	}
}

func TestDailyKeepsCachedQuoteWhenFinalSaveFails(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "quote.json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// The attempt record is already written; make the final save fail.
		if err := os.Mkdir(state+".tmp", 0o755); err != nil {
			t.Error(err)
		}
		fmt.Fprint(w, `{"quote":"new","author":"a"}`)
	}))
	defer srv.Close()
	if err := os.WriteFile(state, []byte(`{"day":"2026-12-22","quote":{"quote":"old","author":"a"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	q, err := Daily(context.Background(), srv.Client(), srv.URL, state, fixed(at(23, 9)))
	if err == nil || q.Text != "old" {
		t.Errorf("got %+v, %v; want the cached quote and the save error", q, err)
	}
}
