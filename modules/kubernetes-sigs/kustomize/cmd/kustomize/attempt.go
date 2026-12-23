// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"dagger.io/dagger/core"

	"dagger/kustomize/internal/dagger"

	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
)

// Attempt is what a run of a function that may have failed reported.
type Attempt struct {
	// Failure says why the run failed; empty when it did not.
	Failure string
	// Results are what the run reported, which for a run that failed says what it
	// found of each source it could read. They are empty when the run ended
	// before it could report, which Failure then says too.
	Results []Result

	// +private
	Changed *dagger.Changeset
}

// Changes returns what the function changed of its source, and fails when the run
// did, so a failed run never reads as one with nothing to change.
func (a *Attempt) Changes() (*dagger.Changeset, error) {
	if a.Failure != "" {
		return nil, errors.New(a.Failure)
	}

	return a.Changed, nil
}

// tried runs the function in runtime over source and returns what it reported,
// whether or not it failed. A failed run's results come from its standard output,
// which Dagger's error holds, so the sources are asked once, and Dagger, which
// caches no failure, asks them again in the next run.
func (f *KrmFunction) tried(
	ctx context.Context, runtime *dagger.Container, source *dagger.Directory,
) (*Attempt, error) {
	ctr, err := f.ran(runtime, source)
	if err != nil {
		return nil, err
	}

	var failed *core.ExecError
	if ctr, err = ctr.Sync(ctx); errors.As(err, &failed) {
		return failedAttempt(f.Name, failed), nil
	} else if err != nil {
		return nil, err
	}

	summary, err := readResults(ctx, ctr, path.Join(resultsDir, "results.yaml"))
	if err != nil {
		return nil, err
	}

	summary.Log()

	return &Attempt{
		Failure: summary.failure(f.Name), Results: summary.Results,
		Changed: ctr.Directory(mount).Changes(source),
	}, nil
}

// lastWords is how much of the end of a failed run's standard error an attempt
// with no results quotes.
const lastWords = 2048

// failedAttempt returns the attempt of the function named name that failed with
// err. When its standard output holds no whole results, Failure says so, with the
// end of its standard error, and there are none: nothing is known of its pins.
func failedAttempt(name string, err *core.ExecError) *Attempt {
	results, unread := krm.FailedResults(err.Stdout)
	if unread != nil {
		said := strings.TrimSpace(err.Stderr)
		if len(said) > lastWords {
			said = said[len(said)-lastWords:]
		}

		return &Attempt{Failure: krm.Redact(
			fmt.Sprintf("%s: exit code %d: %v: %s", name, err.ExitCode, unread, said))}
	}

	summary := summarize(results)
	summary.Log()

	return &Attempt{Failure: summary.failure(name), Results: summary.Results}
}

// failure returns why the run of the function named name that s summarizes failed:
// each error it reported that is about no pin, or, when every one is about a pin,
// how many there are. It is empty when s has no error.
func (s *ResultSummary) failure(name string) string {
	if s.Errors == 0 {
		return ""
	}

	var why []string

	for i := range s.Results {
		if r := &s.Results[i]; r.Severity == severityError && r.Reason == "" {
			why = append(why, r.Message)
		}
	}

	if len(why) == 0 {
		return fmt.Sprintf("%s: %d errors", name, s.Errors)
	}

	return name + ": " + strings.Join(why, "\n")
}
