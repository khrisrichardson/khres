// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package host_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks/host"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/command"
)

// The files of the tests' checkout, and the stand-ins the tests register.
const (
	good     = "docs/good.txt"
	bad      = "docs/bad.txt"
	other    = "other.txt"
	ignored  = "docs/ignored.txt"
	nothing  = "test:nothing"
	held     = "test:held"
	rule     = "holds-bad"
	badWords = "bad"
	// service is what a check or a generator needs Dagger for.
	service = "a service"
	// items is a collection, each .txt file under docs an item that reads itself.
	items = "test:items"
	// none is a collection with no item, and broken one whose items can't be found.
	none   = "test:none"
	broken = "test:broken"
	// unknown is a stand-in, and a collection, none registers.
	unknown = "test:unknown"
)

// TestMain registers the stand-ins the tests' checks read.
func TestMain(m *testing.M) {
	discovery.Register(&discovery.Discovery{
		StandsIn: nothing, From: []string{other},
		Find: func(context.Context, tree.Tree) ([]string, error) { return nil, nil },
	})
	discovery.Register(&discovery.Discovery{
		StandsIn: held, From: []string{other},
		Find: func(context.Context, tree.Tree) ([]string, error) { return []string{bad}, nil },
		Holds: func(context.Context, tree.Tree, []string) (map[string]string, error) {
			return map[string]string{bad: "a part"}, nil
		},
	})

	collect(items, func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
		files, err := source.Matching(ctx, []string{"docs/*"})
		out := map[string][]string{}

		for _, file := range files {
			out[strings.TrimSuffix(path.Base(file), ".txt")] = []string{file}
		}

		return out, err
	})
	collect(none, func(context.Context, tree.Tree) (map[string][]string, error) {
		return map[string][]string{}, nil
	})
	collect(broken, func(context.Context, tree.Tree) (map[string][]string, error) {
		return nil, errors.New("no such marker")
	})

	m.Run()
}

// collect registers the collection standsIn, of the files under docs, whose items find
// returns.
func collect(standsIn string, find func(context.Context, tree.Tree) (map[string][]string, error)) {
	discovery.Register(&discovery.Discovery{
		StandsIn: standsIn, From: []string{"docs/**"}, Within: []string{"docs/**"}, Items: find,
	})
}

// workspace returns the root of a checkout of files.
func workspace(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatal(err)
	}

	for name, contents := range files {
		at := filepath.Join(dir, filepath.FromSlash(name))

		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(at, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// sample returns the root of the tests' checkout.
func sample(t *testing.T) string {
	t.Helper()

	return workspace(t, map[string]string{
		".gitignore": ignored + "\n", good: "good", bad: badWords, other: badWords, ignored: badWords,
	})
}

// words returns a check of the files inputs name, which finds each that says bad.
func words(inputs ...string) *checks.Check {
	return &checks.Check{
		Name: "words", Files: model.Files{Inputs: inputs},
		Judge: func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
			files, err := place.Tree.Matching(ctx, []string{"**"})
			if err != nil {
				return nil, err
			}

			j := &checks.Judgment{Kind: outcome.KindFile, Examined: files}

			for _, file := range files {
				contents, err := place.Tree.Contents(ctx, file)
				if err != nil {
					return nil, err
				}

				if contents == badWords {
					j.Found = append(j.Found, checks.Finding{URI: file, Rule: rule, Message: "says bad"})
				}
			}

			return j, nil
		},
	}
}

// each returns a check, as words does, of each item of collection, which reads inputs
// too.
func each(collection string, inputs ...string) *checks.Check {
	c := words(inputs...)
	c.Files.Collection = collection

	return c
}

// asking returns a check whose judge runs a tool that may not use the network.
func asking() *checks.Check {
	c := words(good)
	judge := c.Judge

	c.Judge = func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
		if _, err := place.Runner.Run(ctx, &command.Request{}); err != nil {
			return nil, err
		}

		return judge(ctx, place)
	}

	return c
}

// runner answers each request with its result and err.
type runner struct {
	result command.Result
	err    error
}

// Run implements command.Runner.
func (r *runner) Run(context.Context, *command.Request) (*command.Result, error) {
	return &r.result, r.err
}

// advise returns how c ends on the tests' checkout, whose tools r runs.
func advise(t *testing.T, r command.Runner, c *checks.Check) host.Advice {
	t.Helper()

	advice, err := host.Run(t.Context(), sample(t), r, c)
	if err != nil || len(advice) != 1 {
		t.Fatalf("got %v, %v; want one advice", advice, err)
	}

	return advice[0]
}

// TestRun checks that a check that ran ends clean or with what it found, and judges
// the files it declares alone: none it does not, and none Git ignores.
func TestRun(t *testing.T) {
	for name, tc := range map[string]struct {
		check           *checks.Check
		want            outcome.Outcome
		examined, found []string
	}{
		"clean":            {words(good), outcome.Clean, []string{good}, nil},
		"findings":         {words("docs/**"), outcome.Findings, []string{bad, good}, []string{bad}},
		"a part of a file": {words(held), outcome.Clean, []string{bad}, nil},
		"a part and the whole": {
			words(held, "docs/*"), outcome.Findings, []string{bad, good}, []string{bad},
		},
	} {
		got := advise(t, nil, tc.check)

		found := make([]string, 0, len(got.Found))
		for _, f := range got.Found {
			found = append(found, f.URI)
		}

		if got.Outcome != tc.want || got.Reason != "" || !slices.Equal(got.Examined, tc.examined) ||
			!slices.Equal(found, tc.found) {
			t.Errorf("%s: got %+v; want %s, examined %q, found %q",
				name, got, tc.want, tc.examined, tc.found)
		}
	}
}

// TestItems checks that a check of a collection's items judges each on its own, in
// order: over the files the item reads and those every item does, and no other item's.
func TestItems(t *testing.T) {
	c := each(items, held, other)
	judge := c.Judge

	var judged []string

	c.Judge = func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
		judged = append(judged, place.Item)
		if place.Item == "zero" {
			return nil, errors.New("zero is no word")
		}

		return judge(ctx, place)
	}

	dir := workspace(t, map[string]string{
		"docs/zero.txt": "", good: "", bad: badWords, other: "other", "unread.txt": badWords,
	})

	got, err := host.Run(t.Context(), dir, nil, c, words(good))
	if err != nil {
		t.Fatal(err)
	}

	const says = "\n  " + bad + ": " + rule + ": says bad"

	want := []string{
		"words of bad: findings" + says + " [docs/bad.txt other.txt]",
		"words of good: findings" + says + " [docs/bad.txt docs/good.txt other.txt]",
		"words of zero: could not run: zero is no word []",
		"words: clean [docs/good.txt]",
	}

	ended := make([]string, 0, len(got))
	for _, a := range got {
		ended = append(ended, fmt.Sprint(a.String(), " ", a.Examined))
	}

	if !slices.Equal(ended, want) {
		t.Errorf("got %q, want %q", ended, want)
	}

	if want := []string{"bad", "good", "zero"}; !slices.Equal(judged, want) {
		t.Errorf("judged %q, want %q", judged, want)
	}
}

// TestCouldNotRun checks that a check the host can't run, or that judged nothing,
// says why, and never ends clean or with findings.
func TestCouldNotRun(t *testing.T) {
	undeclared := words(good)
	undeclared.Judge = func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
		_, err := place.Tree.Contents(ctx, other)

		return nil, err
	}

	silent := words(good)
	silent.Judge = func(context.Context, checks.Place) (*checks.Judgment, error) {
		return nil, nil //nolint:nilnil // The case is a judge that breaks its contract.
	}

	booting := &checks.Check{Name: "boot", Needs: service}
	both := words(good)
	both.Needs = service

	modules, history := words(good), words(good)
	modules.Files.DaggerModules = true
	history.Files.History = true

	for name, tc := range map[string]struct {
		check  *checks.Check
		runner command.Runner
		want   string
	}{
		"needs what Dagger gives": {booting, nil, "needs " + service},
		"a judge and a need":      {both, nil, "yet needs " + service},
		"neither":                 {&checks.Check{Name: "empty"}, nil, "has no judge"},
		"a collection of none":    {each(none, good), nil, none},
		"an unknown collection":   {each(unknown), nil, unknown},
		"items not found":         {each(broken), nil, "no such marker"},
		"an item's unknown input": {each(items, unknown), nil, unknown},
		"the workspace's modules": {modules, nil, "Dagger modules"},
		"the history":             {history, nil, "Git history"},
		"an undeclared file":      {undeclared, nil, other},
		"no files declared":       {words(), nil, "examined nothing"},
		"no file matches":         {words("none/**"), nil, "examined nothing"},
		"a stand-in finds none":   {words(nothing), nil, nothing},
		"an unknown stand-in":     {words(unknown), nil, unknown},
		"no judgment":             {silent, nil, "gave no judgment"},
		"no runner":               {asking(), nil, "nothing here runs tools"},
		"a tool not installed":    {asking(), &runner{err: errors.New("no such pin")}, "no such pin"},
	} {
		got := advise(t, tc.runner, tc.check)
		if got.Outcome != outcome.CouldNotRun || !strings.Contains(got.Reason, tc.want) ||
			got.Found != nil || got.Examined != nil || got.Item != "" {
			t.Errorf("%s: got %+v; want could not run, with %q", name, got, tc.want)
		}
	}
}

// TestNetworkOpen checks that a check hears of a tool that had a network it forbade.
func TestNetworkOpen(t *testing.T) {
	for _, open := range []bool{true, false} {
		got := advise(t, &runner{result: command.Result{NetworkOpen: open}}, asking())
		if got.Outcome != outcome.Clean || got.NetworkOpen != open ||
			strings.Contains(got.String(), "network") != open {
			t.Errorf("got %s; want clean, network open %v", &got, open)
		}
	}
}

// TestNoCheckout checks that a directory that is no checkout is an error, not advice.
func TestNoCheckout(t *testing.T) {
	if advice, err := host.Run(t.Context(), t.TempDir(), nil, words(good)); err == nil {
		t.Errorf("got %v, want an error", advice)
	}
}

// TestString checks that advice names the check, how it ended, and what it found.
func TestString(t *testing.T) {
	got := advise(t, nil, words(bad))
	if want := "words: findings\n  " + bad + ": " + rule + ": says bad"; got.String() != want {
		t.Errorf("got %q, want %q", got.String(), want)
	}
}
