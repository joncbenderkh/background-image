// SPDX-License-Identifier: GPL-3.0-or-later

package quote

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func at(day, hour int) time.Time {
	return time.Date(2026, 12, day, hour, 0, 0, 0, time.Local)
}

func TestDailyFetchesOncePerDay(t *testing.T) {
	srv, hits := server(t, nil)
	state := filepath.Join(t.TempDir(), "sub", "quote.json")
	ctx := context.Background()

	for _, now := range []time.Time{at(23, 9), at(23, 12), at(23, 23)} {
		q, err := Daily(ctx, srv.Client(), srv.URL, state, now)
		if err != nil || q != (Quote{Text: "quote 1", Author: "author 1"}) {
			t.Fatalf("%v: got %+v, %v", now, q, err)
		}
	}
	q, err := Daily(ctx, srv.Client(), srv.URL, state, at(24, 0))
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
	if _, err := Daily(ctx, srv.Client(), srv.URL, state, at(23, 9)); err != nil {
		t.Fatal(err)
	}

	down.Store(true)
	midnight := at(24, 0)
	q, err := Daily(ctx, srv.Client(), srv.URL, state, midnight)
	if err == nil || q.Text != "quote 1" {
		t.Fatalf("offline got %+v, %v; want yesterday's quote and an error", q, err)
	}
	if q, err := Daily(ctx, srv.Client(), srv.URL, state, midnight.Add(time.Minute)); err != nil || q.Text != "quote 1" {
		t.Fatalf("within backoff got %+v, %v", q, err)
	}
	if n := hits.Load(); n != 2 {
		t.Errorf("%d requests during backoff, want 2", n)
	}

	down.Store(false)
	if q, err := Daily(ctx, srv.Client(), srv.URL, state, midnight.Add(RetryAfter)); err != nil || q.Text != "quote 3" {
		t.Fatalf("after backoff got %+v, %v", q, err)
	}
}

func TestFetchRejectsBadResponses(t *testing.T) {
	for name, body := range map[string]string{"empty quote": `{"quote":""}`, "not json": `<html>`} {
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
