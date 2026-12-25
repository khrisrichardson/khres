// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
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

// Either header net/http reads marks a request, and no other does.
func TestRepeatable(t *testing.T) {
	for header, want := range map[string]bool{
		"Idempotency-Key": true, "X-Idempotency-Key": true, "Content-Type": false,
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "/", http.NoBody)
		if err != nil {
			t.Fatal(err)
		}

		if req.Header[header] = nil; repeatable(req) != want {
			t.Errorf("a POST with %s: repeatable = %v, want %v", header, !want, want)
		}
	}
}

// posted is the body the tests post.
const posted = "what is asked"

// post returns a POST of posted to address, marked as safe to repeat.
func post(t *testing.T, address string) *http.Request {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address,
		strings.NewReader(posted))
	if err != nil {
		t.Fatal(err)
	}

	req.Header["Idempotency-Key"] = nil

	return req
}

// A POST marked as safe to repeat is sent again, with its whole body each time and
// without the mark, until it succeeds or its tries end.
func TestRetryTransportRetriesMarkedPost(t *testing.T) {
	for name, tc := range map[string]struct{ failures, sent, status int }{
		"fails once":   {1, 2, http.StatusOK},
		"always fails": {9, 3, http.StatusServiceUnavailable},
	} {
		var bodies []string

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if _, marked := r.Header["Idempotency-Key"]; marked || err != nil {
				t.Errorf("%s: the mark was sent, or the body not read: %v", name, err)
			}

			if bodies = append(bodies, string(body)); len(bodies) <= tc.failures {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		}))
		t.Cleanup(srv.Close)

		resp, err := client(3).Do(post(t, srv.URL))
		if err != nil {
			t.Fatal(err)
		}

		_ = resp.Body.Close()

		if resp.StatusCode != tc.status {
			t.Errorf("%s: status %d, want %d", name, resp.StatusCode, tc.status)
		}

		if want := slices.Repeat([]string{posted}, tc.sent); !slices.Equal(bodies, want) {
			t.Errorf("%s: it sent %q, want %q", name, bodies, want)
		}
	}
}

// Each attempt has a body of its own, whatever transport sends it: http.Transport reads
// a body it was given twice again by itself, and hides that it was.
func TestRetryTransportSendsBodyAgain(t *testing.T) {
	var bodies []string

	base := roundTripper(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		bodies = append(bodies, string(body))

		return nil, errors.Join(errors.New("connection reset"), err)
	})

	c := &http.Client{Transport: &RetryTransport{Base: base, Tries: 3, Wait: time.Millisecond}}

	resp, err := c.Do(post(t, "http://example.invalid"))
	if err == nil {
		_ = resp.Body.Close()

		t.Error("Do succeeded, want the transport's error")
	}

	if want := slices.Repeat([]string{posted}, 3); !slices.Equal(bodies, want) {
		t.Errorf("it sent %q, want %q", bodies, want)
	}
}

// A marked POST whose body can't be read again is sent once.
func TestRetryTransportNeedsBody(t *testing.T) {
	for name, getBody := range map[string]func() (io.ReadCloser, error){
		"no GetBody":    nil,
		"GetBody fails": func() (io.ReadCloser, error) { return nil, errors.New("gone") },
	} {
		srv, count := failing(t, http.StatusServiceUnavailable, 1)

		req := post(t, srv.URL)
		req.GetBody = getBody

		resp, err := client(4).Do(req)
		if err != nil {
			t.Fatal(err)
		}

		_ = resp.Body.Close()

		if resp.StatusCode != http.StatusServiceUnavailable || count.Load() != 1 {
			t.Errorf("%s: status %d after %d requests, want 503 after 1", name, resp.StatusCode,
				count.Load())
		}
	}
}

// A request other than a GET or HEAD that is not marked is never sent twice.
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
