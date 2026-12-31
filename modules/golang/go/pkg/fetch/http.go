// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package fetch reads over Go's net/http, sending a request that is safe to repeat
// again, with backoff, when it fails on the way, so a read survives a dropped connection
// or a busy server.
package fetch

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
)

// mostRedirects is how many redirects a client with no rule of its own follows, as Go's does.
const mostRedirects = 10

// ErrNotFound is what Get returns, wrapped, for a 404.
var ErrNotFound = errors.New("not found")

// StatusError is what Get returns for a status other than 200 and 404: the
// address read and the status the server answered with, so a caller can tell
// a server that failed to answer from one that refused the request.
type StatusError struct {
	Address string
	// Code is the status code, such as 503.
	Code int
	// Status is the status line's text, such as "503 Service Unavailable".
	Status string
}

func (e *StatusError) Error() string { return e.Address + ": " + e.Status }

// ServerError reports whether the server failed to answer the request, a 5xx
// status, which says nothing of what was asked for.
func (e *StatusError) ServerError() bool {
	return e.Code >= http.StatusInternalServerError && e.Code < 600
}

// Get reads the body of address with client, RetryClient when nil, sending
// header, and returns it with the response's header. A 404 fails with ErrNotFound,
// and any other status than 200 with a *StatusError. A body longer than limit
// bytes fails rather than being cut short, which would read as a smaller answer. An
// Authorization in header goes to the scheme, host and port of address and to no other, not
// even when a redirect leads there.
func Get(
	ctx context.Context, client *http.Client, address string, header http.Header, limit int64,
) ([]byte, http.Header, error) {
	resp, err := open(ctx, client, address, header)
	if err != nil {
		return nil, nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", address, err)
	}

	if int64(len(body)) > limit {
		return nil, nil, tooLarge(address, limit)
	}

	return body, resp.Header, nil
}

// SHA256 returns the digest, sha256:<hex>, of the body of address, read with
// client as Get reads it but kept nowhere, so a large file takes no memory. The
// bytes are those the server sends, with no encoding undone. A body cut short
// fails, as one longer than limit bytes does.
func SHA256(
	ctx context.Context, client *http.Client, address string, limit int64,
) (string, error) {
	resp, err := open(ctx, client, address, http.Header{"Accept-Encoding": {"identity"}})
	if err != nil {
		return "", err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.ContentLength > limit {
		return "", tooLarge(address, limit)
	}

	h := sha256.New()

	n, err := io.Copy(h, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", address, err)
	}

	if n > limit {
		return "", tooLarge(address, limit)
	}

	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// open sends a GET of address and returns the response when its status is 200,
// and the error Get says otherwise.
func open(
	ctx context.Context, client *http.Client, address string, header http.Header,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("prepare the request: %w", err)
	}

	maps.Copy(req.Header, header)

	resp, err := keeping(cmp.Or(client, RetryClient)).Do(req)
	if err != nil {
		return nil, err
	}

	switch resp.StatusCode {
	case http.StatusOK:
		return resp, nil
	case http.StatusNotFound:
		err = fmt.Errorf("%s: %w", address, ErrNotFound)
	default:
		err = &StatusError{Address: address, Code: resp.StatusCode, Status: resp.Status}
	}

	_ = resp.Body.Close()

	return nil, err
}

// keeping returns client with an Authorization that goes to the scheme, host and port asked
// first alone. Go's own rule for redirects gives it to every host below that one, to each of
// their ports, and to the same host in the clear.
func keeping(client *http.Client) *http.Client {
	out, follow := *client, client.CheckRedirect

	out.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if first := via[0].URL; req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
			req.Header.Del("Authorization")
		}

		switch {
		case follow != nil:
			return follow(req, via)
		case len(via) >= mostRedirects:
			return fmt.Errorf("stopped after %d redirects", mostRedirects)
		}

		return nil
	}

	return &out
}

// tooLarge says that the body of address is longer than limit bytes.
func tooLarge(address string, limit int64) error {
	return fmt.Errorf("%s: the response is larger than %d bytes", address, limit)
}
