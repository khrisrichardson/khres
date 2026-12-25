// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package checks_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
)

// What a check or a generator needs Dagger for, and why one with no name is refused.
const (
	service = "a service"
	unnamed = "no name"
)

// TestJudgeIn checks that a check gives its judgment, or an error that says why it
// has none, and never neither.
func TestJudgeIn(t *testing.T) {
	judging := func(j *checks.Judgment, err error) func(
		context.Context, checks.Place,
	) (*checks.Judgment, error) {
		return func(context.Context, checks.Place) (*checks.Judgment, error) { return j, err }
	}
	judgment := &checks.Judgment{}

	for want, c := range map[string]checks.Check{
		"":                     {Name: "a", Judge: judging(judgment, nil)},
		unnamed:                {Judge: judging(judgment, nil)},
		"no judge":             {Name: "a"},
		"yet needs " + service: {Name: "a", Judge: judging(judgment, nil), Needs: service},
		"it needs " + service:  {Name: "a", Needs: service},
		"unreadable":           {Name: "a", Judge: judging(judgment, errors.New("unreadable"))},
		"gave no judgment":     {Name: "a", Judge: judging(nil, nil)},
	} {
		got, err := c.JudgeIn(t.Context(), checks.Place{})
		if want == "" {
			if got != judgment || err != nil {
				t.Errorf("got %v, %v; want its judgment", got, err)
			}

			continue
		}

		if got != nil || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, %v; want an error with %q", got, err, want)
		}
	}
}
