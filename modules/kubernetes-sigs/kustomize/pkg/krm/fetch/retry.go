// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"cmp"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

// RetryClient sends requests through a RetryTransport, so a source a pin
// transformer reads over HTTP survives a dropped connection or a busy server.
var RetryClient = &http.Client{Transport: &RetryTransport{}}

const (
	// defaultTries bounds the attempts of a request when Tries is unset.
	defaultTries = 4
	// defaultWait is the wait before the second attempt when Wait is unset.
	defaultWait = time.Second
	// maxWait caps one wait, a Retry-After header's included.
	maxWait = 30 * time.Second
	// drainLimit is the most of a response read before a retry, so the
	// connection can be reused.
	drainLimit = 1 << 16
)

// RetryTransport is an http.RoundTripper that sends a GET or HEAD request again
// when it fails on the way: a transport error, 429 Too Many Requests or a 5xx
// status. It backs off exponentially, from Wait doubled each time and capped at
// 30 seconds, with jitter: each wait is a random time between half of that and
// all of it, so clients that failed together do not retry together. A
// Retry-After header sets the wait instead, up to 30 seconds. It stops after
// Tries attempts in all, with the last answer. Any other request, and any other
// status, is answered at once.
type RetryTransport struct {
	// Base sends each attempt; http.DefaultTransport when nil.
	Base http.RoundTripper
	// Tries bounds the attempts; zero means four.
	Tries int
	// Wait is the wait before the second attempt; zero means one second.
	Wait time.Duration
}

// RoundTrip sends req, again while it fails on the way, as RetryTransport says.
func (t *RetryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}

	tries := cmp.Or(t.Tries, defaultTries)
	wait := cmp.Or(t.Wait, defaultWait)

	for attempt := 1; ; attempt++ {
		resp, err := base.RoundTrip(req)
		if attempt >= tries || !retryable(req, resp, err) {
			return resp, err
		}

		delay := jitter(min(wait<<(attempt-1), maxWait))

		if resp != nil {
			if after, ok := retryAfter(resp.Header.Get("Retry-After"), time.Now()); ok {
				delay = min(after, maxWait)
			}

			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, drainLimit))
			_ = resp.Body.Close()
		}

		timer := time.NewTimer(delay)
		select {
		case <-req.Context().Done():
			timer.Stop()

			return nil, req.Context().Err()
		case <-timer.C:
		}
	}
}

// jitter returns a random duration between half of d and d.
func jitter(d time.Duration) time.Duration {
	half := d / 2

	return half + rand.N(d-half+1) //nolint:gosec // G404: spreads retries out; nothing to predict
}

// retryable reports whether req, answered with resp or err, is worth sending
// again: a GET or HEAD that failed on the way, while its context lives.
func retryable(req *http.Request, resp *http.Response, err error) bool {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}

	if err != nil {
		return req.Context().Err() == nil
	}

	return resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
}

// retryAfter returns how long a Retry-After header value asks to wait, given in
// seconds or as an HTTP date, read at now.
func retryAfter(value string, now time.Time) (time.Duration, bool) {
	if value == "" {
		return 0, false
	}

	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(max(seconds, 0)) * time.Second, true
	}

	if at, err := http.ParseTime(value); err == nil {
		return max(at.Sub(now), 0), true
	}

	return 0, false
}
