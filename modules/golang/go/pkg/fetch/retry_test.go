// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// failing answers status to its first n requests, then 200, and counts them.
func failing(t *testing.T, status, n int) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var count atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if int(count.Add(1)) <= n {
			w.WriteHeader(status)

			return
		}

		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)

	return srv, &count
}

// client retries quickly, for a test.
func client(tries int) *http.Client {
	return &http.Client{Transport: &RetryTransport{Tries: tries, Wait: time.Millisecond}}
}

// A 503 or a 429 is sent again until it succeeds; a 404 is answered at once.
func TestRetryTransportRetries(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		status, failures, tries int
		wantErr                 bool
		wantCount               int32
	}{
		{status: http.StatusServiceUnavailable, failures: 2, tries: 4, wantCount: 3},
		{status: http.StatusTooManyRequests, failures: 1, tries: 4, wantCount: 2},
		{status: http.StatusBadGateway, failures: 9, tries: 3, wantErr: true, wantCount: 3},
		{status: http.StatusNotFound, failures: 1, tries: 4, wantErr: true, wantCount: 1},
	} {
		srv, count := failing(t, tc.status, tc.failures)

		body, _, err := Get(ctx, client(tc.tries), srv.URL, nil, 8)
		if (err != nil) != tc.wantErr || (!tc.wantErr && string(body) != "ok") {
			t.Errorf("status %d: Get = %q, %v", tc.status, body, err)
		}

		if got := count.Load(); got != tc.wantCount {
			t.Errorf("status %d: %d requests, want %d", tc.status, got, tc.wantCount)
		}
	}
}

// A request other than a GET or HEAD is never sent twice.
func TestRetryTransportOnlyRetriesReads(t *testing.T) {
	srv, count := failing(t, http.StatusServiceUnavailable, 1)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client(4).Do(req)
	if err != nil {
		t.Fatal(err)
	}

	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || count.Load() != 1 {
		t.Errorf("POST: status %d after %d requests, want 503 after 1", resp.StatusCode, count.Load())
	}
}

// A connection that fails is tried again, Tries times in all.
func TestRetryTransportRetriesTransportErrors(t *testing.T) {
	var count atomic.Int32

	base := roundTripper(func(*http.Request) (*http.Response, error) {
		count.Add(1)

		return nil, errors.New("connection reset")
	})

	c := &http.Client{Transport: &RetryTransport{Base: base, Tries: 3, Wait: time.Millisecond}}
	if _, _, err := Get(context.Background(), c, "http://example.invalid", nil, 8); err == nil {
		t.Error("Get succeeded, want the transport's error")
	}

	if count.Load() != 3 {
		t.Errorf("%d attempts, want 3", count.Load())
	}
}

// A canceled context ends the wait between attempts.
func TestRetryTransportStopsOnCancel(t *testing.T) {
	srv, _ := failing(t, http.StatusServiceUnavailable, 9)
	ctx, cancel := context.WithCancel(context.Background())
	c := &http.Client{Transport: &RetryTransport{Tries: 4, Wait: time.Hour}}

	time.AfterFunc(10*time.Millisecond, cancel)

	if _, _, err := Get(ctx, c, srv.URL, nil, 8); !errors.Is(err, context.Canceled) {
		t.Errorf("Get = %v, want context.Canceled", err)
	}
}

// A wait is between half its backoff and all of it, and not always the same.
func TestJitter(t *testing.T) {
	const d = time.Second

	seen := map[time.Duration]bool{}

	for range 100 {
		got := jitter(d)
		if got < d/2 || got > d {
			t.Fatalf("jitter(%v) = %v, want within [%v, %v]", d, got, d/2, d)
		}

		seen[got] = true
	}

	if len(seen) < 2 {
		t.Error("jitter returned the same wait every time")
	}

	if got := jitter(0); got != 0 {
		t.Errorf("jitter(0) = %v", got)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, tc := range []struct {
		value  string
		want   time.Duration
		wantOK bool
	}{
		{"", 0, false},
		{"7", 7 * time.Second, true},
		{"-3", 0, true},
		{now.Add(90 * time.Second).Format(http.TimeFormat), 90 * time.Second, true},
		{now.Add(-time.Minute).Format(http.TimeFormat), 0, true},
		{"soon", 0, false},
	} {
		got, ok := retryAfter(tc.value, now)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("retryAfter(%q) = %v, %v; want %v, %v", tc.value, got, ok, tc.want, tc.wantOK)
		}
	}
}

// roundTripper is a function as an http.RoundTripper.
type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
