// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package runs reads, through GitHub's REST API, whether the GitHub Actions workflow that a
// push started on a commit passed, and waits for a run that has not ended.
package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
)

const (
	// api is the root of GitHub's REST API.
	api = "https://api.github.com"
	// pause is the time between two reads. GitHub answers 60 an hour without a token.
	pause = time.Minute
	// patience is how long one read may take, its retries included.
	patience = 5 * time.Minute
	// maxResponse bounds a response read: a page of 100 runs is a few hundred kilobytes.
	maxResponse = 16 << 20

	completed, success = "completed", "success"
)

var (
	// ErrNone is why a commit that the workflow never ran on has not passed.
	ErrNone = errors.New("no run of it")
	// ErrFailed is why a commit whose every run ended without success has not passed.
	ErrFailed = errors.New("its run did not pass")
	// ErrLimit is why a commit whose run was still going at the end of the wait has not.
	ErrLimit = errors.New("its run has not ended")

	// errNoList is why an answer that names no list of runs is not one of no runs.
	errNoList = errors.New("the answer has no workflow_runs")
)

// Query names the runs to read: those of Workflow, a file's name, that a push of Commit to
// Branch started in Repository, owner/name.
type Query struct {
	Repository, Workflow, Branch, Commit string
}

// run is the part of a workflow run that this package reads.
type run struct {
	// Commit is the full hash of what it ran on.
	Commit     string `json:"head_sha"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"html_url"`
}

// Passed returns the address of a run of q that passed. While none did and one has not
// ended, it reads them again each minute, for up to limit.
//
// It fails with ErrNone when there is no run and with ErrFailed when each ended without
// success, both at once, and with ErrLimit when one is still going after limit. It fails
// at once too when the first read does. A later one that fails is made again a minute
// later, and is an error only at the limit. token, when set, authenticates the reads, which
// go through fetch.RetryClient when client is nil.
func Passed(
	ctx context.Context, client *http.Client, q *Query, token string, limit time.Duration,
) (string, error) {
	deadline := time.Now().Add(limit)

	for waiting := false; ; waiting = true {
		found, err := list(ctx, client, q, token)
		if err != nil && !waiting {
			return "", about(q, err)
		}

		if err == nil {
			var address string
			if address, err = judge(found, q.Commit); !errors.Is(err, ErrLimit) {
				return address, about(q, err)
			}
		}

		left := time.Until(deadline)
		if left <= 0 {
			return "", about(q, fmt.Errorf("%w after %s", err, limit))
		}

		select {
		case <-ctx.Done():
			return "", about(q, ctx.Err())
		case <-time.After(min(pause, left)):
		}
	}
}

// about returns err as one about q, or nil.
func about(q *Query, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s on %s: %w", q.Workflow, q.Commit, err)
}

// judge returns the address of one of found that passed on commit. Its error is ErrLimit
// when one that has not ended may still pass.
func judge(found []run, commit string) (string, error) {
	err := ErrNone

	for _, r := range found {
		switch {
		case r.Commit != commit:
			// GitHub passes over a filter that is empty, and then lists every commit's.
		case r.Status == completed && r.Conclusion == success:
			return r.URL, nil
		case r.Status != completed:
			err = fmt.Errorf("%w: %s is %s", ErrLimit, r.URL, r.Status)
		case !errors.Is(err, ErrLimit):
			err = fmt.Errorf("%w: %s ended as %s", ErrFailed, r.URL, r.Conclusion)
		}
	}

	return "", err
}

// list returns the runs of q, newest first.
func list(ctx context.Context, client *http.Client, q *Query, token string) ([]run, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()

	address := api + "/repos/" + q.Repository + "/actions/workflows/" +
		url.PathEscape(q.Workflow) + "/runs?" + url.Values{
		"branch": {q.Branch}, "event": {"push"}, "head_sha": {q.Commit}, "per_page": {"100"},
	}.Encode()

	header := http.Header{"Accept": {"application/vnd.github+json"}}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}

	body, _, err := fetch.Get(ctx, client, address, header, maxResponse)
	if err != nil {
		return nil, fmt.Errorf("read the runs: %w", err)
	}

	var page struct {
		// Runs is nil when the answer lists none, unlike an empty list.
		Runs *[]run `json:"workflow_runs"`
	}
	if err = json.Unmarshal(body, &page); err != nil {
		return nil, fmt.Errorf("parse %s: %w", address, err)
	}

	if page.Runs == nil {
		return nil, fmt.Errorf("%s: %w", address, errNoList)
	}

	return *page.Runs, nil
}
