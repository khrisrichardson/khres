// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package discoveries judges whether each discovery and collection this module
// registers holds, on a repository's own files, to the rules a plan rests on, for the
// module's Discoveries check.
package discoveries

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery/discoverytest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// Files are what Judge reads: a discovery may read any file.
var Files = declaration.Files{Inputs: declaration.AllFiles}

// Rule is the rule of each finding: a discovery that breaks one of discoverytest's.
const Rule = "discovery-breaks-rule"

// ErrNone is why nothing was judged: nothing is registered, or nothing that is finds a
// file.
var ErrNone = errors.New("no discovery that is registered finds a file here")

// Judgment is what Judge finds.
type Judgment struct {
	// Judged are the stand-ins of those that find a file, sorted.
	Judged []string
	// Found are the rules they break.
	Found []checks.Finding
	// Absent are the stand-ins of those that find none, and so aren't judged, sorted.
	Absent []string
	// Notes say, for each rule that some of Judged show nothing of, which those are.
	Notes []string
}

// Judge returns the judgment of each of registered on source. One that finds no file is
// Absent: a repository may hold nothing of its kind. It fails when one of them can't
// be judged, or none finds a file.
func Judge(
	ctx context.Context, source tree.Tree, registered []discovery.Discovery,
) (*Judgment, error) {
	verdicts := make([]discoverytest.Verdict, len(registered))

	var g errgroup.Group
	for i := range registered {
		g.Go(func() error {
			var err error

			verdicts[i], err = discoverytest.Judge(ctx, &registered[i], source)
			if err != nil {
				return fmt.Errorf("judge a discovery: %w", err)
			}

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	out := &Judgment{}
	unshown := map[discoverytest.Rule][]string{}

	for i := range registered {
		name, v := registered[i].StandsIn, &verdicts[i]

		if slices.Contains(v.Unexercised, discoverytest.Repeats) && len(v.Broken) == 0 {
			out.Absent = append(out.Absent, name)

			continue
		}

		out.Judged = append(out.Judged, name)

		for _, rule := range slices.Sorted(maps.Keys(v.Broken)) {
			out.Found = append(out.Found, checks.Finding{
				URI: name, Rule: Rule,
				Message: fmt.Sprintf("it breaks the rule that it %s: %s", rule, v.Broken[rule]),
			})
		}

		for _, rule := range v.Unexercised {
			unshown[rule] = append(unshown[rule], name)
		}
	}

	if len(out.Judged) == 0 {
		return nil, ErrNone
	}

	for _, rule := range slices.Sorted(maps.Keys(unshown)) {
		names := strings.Join(unshown[rule], ", ")
		if len(unshown[rule]) == len(out.Judged) {
			names = "any of them"
		}

		out.Notes = append(out.Notes, fmt.Sprintf("no file here shows that it %s, of %s", rule, names))
	}

	return out, nil
}
