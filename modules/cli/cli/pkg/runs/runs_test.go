// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package runs_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.uber.org/goleak"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/runs"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

const (
	commit = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	token  = "planted"
	limit  = 90 * time.Minute

	// passes is the address of the run that passed.
	passes = "run/1"
)

var (
	passed  = listing(commit, "completed", "success", passes)
	failed  = listing(commit, "completed", "failure", "run/2")
	running = listing(commit, "in_progress", "", "run/3")
	queued  = listing(commit, "queued", "", "run/4")
	another = listing("b", "completed", "success", "run/5")
)

// listing returns a run as GitHub lists it: with no conclusion, null there, until it ends.
func listing(on, status, conclusion, address string) string {
	ended := "null"
	if conclusion != "" {
		ended = strconv.Quote(conclusion)
	}

	return fmt.Sprintf(`{"head_sha": %q, "status": %q, "conclusion": %s, "html_url": %q}`,
		on, status, ended, address)
}

// github answers each read with what it lists at that time since it started, and with 502 when
// that is empty.
type github struct {
	t     *testing.T
	start time.Time
	lists func(since time.Duration) string
	reads int
}

func (g *github) RoundTrip(r *http.Request) (*http.Response, error) {
	g.reads++

	const want = "https://api.github.com/repos/example/tool/actions/workflows/check.yaml/runs" +
		"?branch=main&event=push&head_sha=" + commit + "&per_page=100"
	if got := r.URL.String(); got != want {
		g.t.Errorf("read %s; want %s", got, want)
	}

	if got := r.Header.Get("Authorization"); got != "Bearer "+token {
		g.t.Errorf("Authorization = %q; want the token", got)
	}

	answer := g.lists(time.Since(g.start))
	if answer == "" {
		return &http.Response{
			StatusCode: http.StatusBadGateway, Status: "502 Bad Gateway", Body: http.NoBody, Request: r,
		}, nil
	}

	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{}, Request: r,
		Body: io.NopCloser(strings.NewReader(answer)),
	}, nil
}

func query() *runs.Query {
	return &runs.Query{
		Repository: "example/tool", Workflow: "check.yaml", Branch: "main", Commit: commit,
	}
}

// listed returns an answer that lists found.
func listed(found ...string) string {
	return `{"workflow_runs": [` + strings.Join(found, ", ") + `]}`
}

// after returns answers of first until at, and then of then.
func after(at time.Duration, first, then string) func(time.Duration) string {
	return func(since time.Duration) string {
		if since < at {
			return first
		}

		return then
	}
}

func always(answer string) func(time.Duration) string { return after(0, "", answer) }

func TestPassed(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		lists func(time.Duration) string
		// want is the run that passed, or wantErr why none did.
		want    string
		wantErr error
		// says is what the error names besides.
		says string
		// waits is how long it took.
		waits time.Duration
	}{
		"passed already": {lists: always(listed(passed)), want: passes},
		"passes during the wait": {
			lists: after(150*time.Second, listed(queued), listed(passed)),
			want:  passes, waits: 3 * time.Minute,
		},
		"fails during the wait": {
			lists:   after(10*time.Minute, listed(running), listed(failed)),
			wantErr: runs.ErrFailed, says: "run/2 ended as failure", waits: 10 * time.Minute,
		},
		"failed already": {
			lists: always(listed(failed)), wantErr: runs.ErrFailed, says: "run/2 ended as failure",
		},
		"no run": {lists: always(listed()), wantErr: runs.ErrNone, says: commit},
		"a run of another commit": {
			lists: always(listed(another)), wantErr: runs.ErrNone, says: commit,
		},
		"still going at the limit": {
			lists: always(listed(running)), wantErr: runs.ErrLimit,
			says: "run/3 is in_progress after 1h30m0s", waits: limit,
		},
		"passes at the limit": {
			lists: after(limit, listed(running), listed(passed)), want: passes, waits: limit,
		},
		"passed beside one that failed": {lists: always(listed(failed, passed)), want: passes},
		"going beside one that failed": {
			lists: after(time.Minute, listed(running, failed), listed(passed, failed)),
			want:  passes, waits: time.Minute,
		},
		"failed beside one that is going": {
			lists: after(time.Minute, listed(failed, running), listed(failed, passed)),
			want:  passes, waits: time.Minute,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				client := &http.Client{Transport: &github{t: t, start: start, lists: tc.lists}}

				got, err := runs.Passed(t.Context(), client, query(), token, limit)
				if got != tc.want || !errors.Is(err, tc.wantErr) {
					t.Fatalf("Passed = %q, %v; want %q, %v", got, err, tc.want, tc.wantErr)
				}

				if err != nil && !strings.Contains(err.Error(), tc.says) {
					t.Errorf("Passed fails with %q; want it to say %q", err, tc.says)
				}

				if waited := time.Since(start); waited != tc.waits {
					t.Errorf("Passed took %s; want %s", waited, tc.waits)
				}
			})
		})
	}
}

// An answer that can't be read is no answer of no runs, and is not waited for.
func TestPassed_Unreadable(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]string{
		"no JSON": "<html>", "no list": `{"message": "no"}`, "a bad gateway": "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			from := &github{t: t, start: time.Now(), lists: always(answer)}

			got, err := runs.Passed(
				t.Context(), &http.Client{Transport: from}, query(), token, limit)
			if err == nil || errors.Is(err, runs.ErrNone) || from.reads != 1 {
				t.Errorf("Passed = %q, %v after %d reads; want another error after one",
					got, err, from.reads)
			}
		})
	}
}

// Once a run is known to be going, a read that fails says nothing against it.
func TestPassed_UnreadableLater(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		later   string
		want    string
		wantErr string
		waits   time.Duration
	}{
		"for a while":  {later: listed(passed), want: passes, waits: 5 * time.Minute},
		"to the limit": {wantErr: "502 Bad Gateway after 1h30m0s", waits: limit},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				client := &http.Client{Transport: &github{
					t: t, start: start, lists: func(since time.Duration) string {
						return after(time.Minute, listed(running), after(5*time.Minute, "", tc.later)(since))(since)
					},
				}}

				got, err := runs.Passed(t.Context(), client, query(), token, limit)
				if got != tc.want || (err == nil) != (tc.wantErr == "") ||
					err != nil && !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("Passed = %q, %v; want %q, %q", got, err, tc.want, tc.wantErr)
				}

				if waited := time.Since(start); waited != tc.waits {
					t.Errorf("Passed took %s; want %s", waited, tc.waits)
				}
			})
		})
	}
}

// The last read is at the limit, however long the pause before it.
func TestPassed_ShortLimit(t *testing.T) {
	t.Parallel()

	for _, short := range []time.Duration{0, 90 * time.Second} {
		t.Run(short.String(), func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				client := &http.Client{
					Transport: &github{t: t, start: start, lists: always(listed(running))},
				}

				_, err := runs.Passed(t.Context(), client, query(), token, short)
				if waited := time.Since(start); !errors.Is(err, runs.ErrLimit) || waited != short {
					t.Errorf("Passed = %v after %s; want ErrLimit after %s", err, waited, short)
				}
			})
		})
	}
}

// silent never answers.
type silent struct{}

func (silent) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()

	return nil, r.Context().Err()
}

func TestPassed_Silent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		client := &http.Client{Transport: silent{}}

		_, err := runs.Passed(t.Context(), client, query(), token, limit)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Passed fails with %v; want it to give up on a read with no answer", err)
		}
	})
}

func TestPassed_Canceled(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		defer cancel()

		start := time.Now()
		client := &http.Client{Transport: &github{t: t, start: start, lists: always(listed(running))}}

		_, err := runs.Passed(ctx, client, query(), token, limit)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 90*time.Second {
			t.Errorf("Passed = %v after %s; want it to end with its context", err, time.Since(start))
		}
	})
}
