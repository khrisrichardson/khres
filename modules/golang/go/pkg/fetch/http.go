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

// Get reads the body of address with client, RetryClient when nil, sending
// header, and returns it with the response's header. A 404 fails with ErrNotFound,
// as does any status other than 200 with its own error. A body longer than limit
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
		return nil, nil, fmt.Errorf("%s: %s", address, resp.Status)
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
