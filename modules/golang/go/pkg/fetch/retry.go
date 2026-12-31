// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"cmp"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
)

// RetryClient sends requests through a RetryTransport.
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

// RetryTransport is an http.RoundTripper that sends a request again when it fails on
// the way: a transport error, 429 Too Many Requests or a 5xx status. It backs off
// exponentially, from Wait doubled each time and capped at 30 seconds, with jitter:
// each wait is a random time between half of that and all of it, so clients that
// failed together do not retry together. A Retry-After header sets the wait instead, up
// to 30 seconds. It stops after Tries attempts in all, with the last answer. Any other
// status is answered at once.
//
// It sends again only a request that is safe to repeat: a GET, a HEAD, or one whose
// Header map has an Idempotency-Key or an X-Idempotency-Key, as http.Transport reads
// them, which does not send one that is a slice of no values. One with a body must have
// a GetBody too, as http.NewRequest sets it for the common readers, to give the body
// again. Any other request is sent once.
type RetryTransport struct {
	// Base sends each attempt; roots.Transport when nil, which sends it as
	// http.DefaultTransport does, trusting the roots that the request's context has for its
	// host.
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
		base = roots.Transport{}
	}

	tries := cmp.Or(t.Tries, defaultTries)
	wait := cmp.Or(t.Wait, defaultWait)

	for attempt := 1; ; attempt++ {
		resp, err := base.RoundTrip(req)
		if attempt >= tries || !retryable(req, resp, err) {
			return resp, err
		}

		again, bodyErr := repeat(req)
		if bodyErr != nil {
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

			if again.Body != nil {
				_ = again.Body.Close()
			}

			return nil, req.Context().Err()
		case <-timer.C:
		}

		req = again
	}
}

// repeat returns req as it is sent again: itself, or, when it has a body, a copy with
// the body from its start.
func repeat(req *http.Request) (*http.Request, error) {
	if !hasBody(req) {
		return req, nil
	}

	body, err := req.GetBody()
	if err != nil {
		return nil, fmt.Errorf("read the body again: %w", err)
	}

	again := req.Clone(req.Context())
	again.Body = body

	return again, nil
}

// hasBody reports whether req has a body, which sending it reads.
func hasBody(req *http.Request) bool { return req.Body != nil && req.Body != http.NoBody }

// jitter returns a random duration between half of d and d.
func jitter(d time.Duration) time.Duration {
	half := d / 2

	return half + rand.N(d-half+1) //nolint:gosec // G404: spreads retries out; nothing to predict
}

// retryable reports whether req, answered with resp or err, is worth sending
// again: one safe to repeat that failed on the way, while its context lives.
func retryable(req *http.Request, resp *http.Response, err error) bool {
	if !repeatable(req) {
		return false
	}

	if err != nil {
		return req.Context().Err() == nil
	}

	return resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
}

// repeatable reports whether req may be sent again: a GET, a HEAD or a request marked
// as safe to repeat, whose body, if it has one, can be read again.
func repeatable(req *http.Request) bool {
	if hasBody(req) && req.GetBody == nil {
		return false
	}

	_, marked := req.Header["Idempotency-Key"]
	_, markedX := req.Header["X-Idempotency-Key"]

	return marked || markedX || req.Method == http.MethodGet || req.Method == http.MethodHead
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
