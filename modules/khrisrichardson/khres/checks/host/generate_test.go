// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package host_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks/host"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/checkout"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// The files the tests' generators write, and the one written says.
const (
	made    = "made/list.txt"
	written = "docs/bad.txt docs/good.txt"
)

// listing returns a generator of made, which lists the files under docs, that does
// more too.
func listing(more ...tree.Edit) *checks.Generator {
	return &checks.Generator{
		Name: "make/list",
		Files: model.Files{
			Inputs:  []string{"docs/*"},
			Outputs: []model.Output{{Kind: model.Exclusive, Paths: []string{made}}},
		},
		Edits: func(ctx context.Context, place checks.Place) (tree.Edits, error) {
			// Every file it is given but its own output, to show it is given no other.
			files, err := place.Tree.Matching(ctx, []string{"**", "!" + made})
			if err != nil {
				return nil, err
			}

			return append(tree.Edits{tree.Write(made, strings.Join(files, " "))}, more...), nil
		},
	}
}

// changeIn returns what g would do to the checkout at dir, whose tools r runs.
func changeIn(t *testing.T, dir string, r command.Runner, g *checks.Generator) *host.Change {
	t.Helper()

	changes, err := host.Generate(t.Context(), dir, r, g)
	if err != nil || len(changes) != 1 {
		t.Fatalf("got %v, %v; want one change", changes, err)
	}

	return &changes[0]
}

// TestGenerate checks that a generator edits from the files it declares alone, that
// what it would change is said and not done until the change is applied, and that it
// then has none to make.
func TestGenerate(t *testing.T) {
	dir := sample(t)

	got := changeIn(t, dir, nil, listing())
	if want := "make/list: changes\n  " + made; got.String() != want {
		t.Errorf("got %q, want %q", got.String(), want)
	}

	at := filepath.Join(dir, filepath.FromSlash(made))
	if _, err := os.Stat(at); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("before it is applied, %s: %v; want none", made, err)
	}

	to, err := checkout.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	if err := to.Apply(t.Context(), got.Diff); err != nil {
		t.Fatal(err)
	}

	if contents, err := fs.ReadFile(os.DirFS(dir), made); err != nil || string(contents) != written {
		t.Errorf("%s holds %q, %v; want %q", made, contents, err, written)
	}

	got = changeIn(t, dir, nil, listing())
	if want := "make/list: no change"; got.String() != want || got.Files != nil {
		t.Errorf("once applied, got %q, %q; want %q", got.String(), got.Files, want)
	}
}

// TestGenerateCouldNotRun checks that a generator the host can't run, or that changes
// what it does not declare, says why, and gives no change.
func TestGenerateCouldNotRun(t *testing.T) {
	needing := &checks.Generator{Name: "make/image", Needs: service}
	history, inModule, failing := listing(), listing(), listing()
	history.Files.History = true
	inModule.Files.Outputs[0].InModule = true

	failing.Edits = func(ctx context.Context, place checks.Place) (tree.Edits, error) {
		_, err := place.Tree.Contents(ctx, other)

		return nil, err
	}

	tooled := listing()
	tooled.Edits = func(ctx context.Context, place checks.Place) (tree.Edits, error) {
		_, err := place.Runner.Run(ctx, &command.Request{})

		return nil, err
	}

	finding := listing()
	finding.Files.Inputs = []string{nothing}

	for name, tc := range map[string]struct {
		generator *checks.Generator
		want      string
	}{
		"needs what Dagger gives": {needing, "it needs " + service + ": run it with Dagger"},
		"not valid":               {&checks.Generator{Name: "make/none"}, "makes no edits"},
		"the history":             {history, "Git history"},
		"its own module":          {inModule, "its own module"},
		"an undeclared file":      {failing, other},
		"no runner":               {tooled, "nothing here runs tools"},
		"a stand-in finds none":   {finding, nothing},
		"an undeclared output":    {listing(tree.Write(other, "")), "does not declare: " + other},
		"an undeclared removal":   {listing(tree.Remove(good)), "does not declare: " + good},
		"a removal unread":        {listing(tree.Remove(other)), "does not declare: " + other},
		"two edits of one file":   {listing(tree.Remove(made)), "more than one edit"},
		"an edit of a directory":  {listing(tree.Write("docs", "")), "docs"},
	} {
		got := changeIn(t, sample(t), nil, tc.generator)
		if !strings.Contains(got.Reason, tc.want) || got.Files != nil || got.Diff != (tree.Diff{}) ||
			!strings.Contains(got.String(), "could not run: ") {
			t.Errorf("%s: got %+v; want could not run, with %q", name, got, tc.want)
		}
	}
}

// TestGenerateEach checks that each generator reads the checkout as it is, in order,
// and that one hears of a tool that had a network it forbade.
func TestGenerateEach(t *testing.T) {
	tooled := listing()
	edits := tooled.Edits

	tooled.Edits = func(ctx context.Context, place checks.Place) (tree.Edits, error) {
		if _, err := place.Runner.Run(ctx, &command.Request{}); err != nil {
			return nil, err
		}

		return edits(ctx, place)
	}

	got, err := host.Generate(t.Context(), sample(t),
		&runner{result: command.Result{NetworkOpen: true}}, tooled, listing())
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v; want two changes", got, err)
	}

	for i, open := range []bool{true, false} {
		if !slices.Equal(got[i].Files, []string{made}) || got[i].NetworkOpen != open ||
			strings.Contains(got[i].String(), "network") != open {
			t.Errorf("got %s; want a change of %s, network open %v", &got[i], made, open)
		}
	}

	if got, err := host.Generate(t.Context(), t.TempDir(), nil, listing()); err == nil {
		t.Errorf("in no checkout, got %v, want an error", got)
	}
}
