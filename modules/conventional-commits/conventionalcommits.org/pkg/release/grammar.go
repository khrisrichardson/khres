// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package release

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Types are the types a commit's header may have: those that move the version,
// and those that move nothing, which the notes leave out.
//
//nolint:layout // "docs" is a commit type here, not the repository's docs/ directory.
var Types = []string{feat, fix, perf, "chore", "docs", "refactor", "release", "style", "test"}

// scope is what a header's scope may be: a name in lower case, such as a
// project's.
var scope = regexp.MustCompile(`^[a-z0-9-]+$`)

// mergeSuffix is what a forge appends to a pull request's header when it
// squashes the request into one commit: a space and the request's number, such
// as " (#31)". Its author never wrote it.
var mergeSuffix = regexp.MustCompile(` \(#\d+\)$`)

// Check returns an error unless message's header, without a squash merge's
// suffix, is one Parse reads, of one of the Types and with a scope, if it has
// one, in lower case. It is the grammar releases read commits by, so a commit
// it admits is one the version and the notes count.
func Check(message string) error {
	head, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
	head = mergeSuffix.ReplaceAllString(strings.TrimSpace(head), "")

	c, ok := Parse(Commit{Message: head})
	if !ok {
		return fmt.Errorf("header %q is not type(scope): description", head)
	}

	if !slices.Contains(Types, c.Type) {
		return fmt.Errorf("header %q has type %q, not one of %s", head, c.Type,
			strings.Join(Types, ", "))
	}

	if c.Scope != "" && !scope.MatchString(c.Scope) {
		return fmt.Errorf("header %q has scope %q, not %s", head, c.Scope, scope)
	}

	if strings.TrimSpace(c.Description) == "" {
		return errors.New("header has no description")
	}

	return nil
}
