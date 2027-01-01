// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package discoveries_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"go.uber.org/goleak"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"

	"dagger/validate/discoveries"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

const (
	texts, tables = "**/*.txt", "**/*.csv"
	sound, broken = "test:sound", "test:broken"
	nothing       = "test:nothing"
	other         = "other.md"
)

// finding returns a Discovery of the files patterns match, each as give returns it.
func finding(standsIn, pattern string, give func(string) string) discovery.Discovery {
	return discovery.Discovery{
		StandsIn: standsIn, From: []string{pattern},
		Find: func(ctx context.Context, source tree.Tree) ([]string, error) {
			files, err := source.Matching(ctx, []string{pattern})

			out := make([]string, 0, len(files))
			for _, file := range files {
				out = append(out, give(file))
			}

			return out, err
		},
	}
}

// A discovery that breaks a rule is found by its name, one that finds no file is not
// judged but named, and a rule the files say nothing of is noted.
func TestJudge(t *testing.T) {
	raw := func(file string) string { return file }
	registered := []discovery.Discovery{
		finding(broken, texts, raw),
		finding(sound, texts, tree.Exactly),
		finding(nothing, tables, raw),
	}

	got, err := discoveries.Judge(t.Context(),
		tree.Files{"[slug].txt": "", other: ""}, registered)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{broken, sound}; !slices.Equal(got.Judged, want) {
		t.Errorf("judged %q, want %q", got.Judged, want)
	}

	if want := []string{nothing}; !slices.Equal(got.Absent, want) {
		t.Errorf("absent %q, want %q", got.Absent, want)
	}

	if len(got.Found) != 1 || got.Found[0].URI != broken ||
		!strings.Contains(got.Found[0].Message, "[slug].txt") {
		t.Errorf("found %+v, want one of %s naming [slug].txt", got.Found, broken)
	}

	got, err = discoveries.Judge(t.Context(), tree.Files{"a.txt": "", other: ""}, registered)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Found) > 0 {
		t.Errorf("found %+v, want nothing", got.Found)
	}

	if !slices.ContainsFunc(got.Notes, func(n string) bool { return strings.Contains(n, "pattern") }) {
		t.Errorf("notes %q, want one that no name here is a pattern", got.Notes)
	}
}

// Nothing judged is not a pass, and neither is a discovery that fails.
func TestJudgeFails(t *testing.T) {
	registered := []discovery.Discovery{finding(sound, texts, tree.Exactly)}

	for name, r := range map[string][]discovery.Discovery{
		"none registered": nil, "no file found": registered,
	} {
		_, err := discoveries.Judge(t.Context(), tree.Files{other: ""}, r)
		if !errors.Is(err, discoveries.ErrNone) {
			t.Errorf("%s: %v, want ErrNone", name, err)
		}
	}

	registered[0].Find = func(context.Context, tree.Tree) ([]string, error) {
		return nil, errors.ErrUnsupported
	}

	_, err := discoveries.Judge(t.Context(), tree.Files{"a.txt": ""}, registered)
	if !errors.Is(err, errors.ErrUnsupported) || !strings.Contains(err.Error(), sound) {
		t.Errorf("err = %v, want that of %s", err, sound)
	}
}
