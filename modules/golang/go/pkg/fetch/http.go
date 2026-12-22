// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package fetch reads over Go's net/http, sending a GET or HEAD again, with
// backoff, when it fails on the way, so a read survives a dropped connection
// or a busy server.
package fetch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
)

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
// bytes fails rather than being cut short, which would read as a smaller answer.
func Get(
	ctx context.Context, client *http.Client, address string, header http.Header, limit int64,
) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, nil, err
	}

	maps.Copy(req.Header, header)

	resp, err := cmp.Or(client, RetryClient).Do(req)
	if err != nil {
		return nil, nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, nil, fmt.Errorf("%s: %w", address, ErrNotFound)
	default:
		return nil, nil, &StatusError{Address: address, Code: resp.StatusCode, Status: resp.Status}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", address, err)
	}

	if int64(len(body)) > limit {
		return nil, nil, fmt.Errorf("%s: the response is larger than %d bytes", address, limit)
	}

	return body, resp.Header, nil
}
