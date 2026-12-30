// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"time"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/runs"

	"dagger/release/internal/dagger"
)

// Checked fails unless a commit's checks passed on GitHub, and waits for them while they run.
//
// They are the run of a GitHub Actions workflow that the push of the commit started. It
// returns the run that passed. It fails at once when the run ended any other way, as one
// that a later push replaced in the queue does, and when there is none. It fails after
// limit when the run has not ended by then.
//
// It is no check, since a run ends with no change here: a release asks it before it is
// planned. It runs once a session, for the same reason.
// +cache="session"
func (*Release) Checked(
	ctx context.Context,
	// The GitHub repository, as owner/name.
	repository string,
	// The commit to release, by its full hash.
	commit string,
	// The file name of the workflow that checks a commit, such as check.yaml.
	workflow string,
	// How long to wait for a run that has not ended, such as 90m. 0s asks once.
	limit string,
	// The branch that the commit was pushed to.
	// +optional
	// +default="main"
	branch string,
	// A GitHub token to read the runs with. Without one GitHub limits how often an address
	// may ask.
	// +optional
	token *dagger.Secret,
) (string, error) {
	wait, err := time.ParseDuration(limit)
	if err != nil {
		return "", fmt.Errorf("read the limit: %w", err)
	}

	var plain string

	if token != nil {
		if plain, err = token.Plaintext(ctx); err != nil {
			return "", fmt.Errorf("read the GitHub token: %w", err)
		}
	}

	run, err := runs.Passed(ctx, nil, &runs.Query{
		Repository: repository, Workflow: workflow, Branch: branch, Commit: commit,
	}, plain, wait)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("The checks of %s passed: %s", commit, run), nil
}
