// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/declarations"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/reconcile"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// The generators of the tests' workspace: the SDK's, and one that writes a file
// of the module second from the SDK code of the module first.
const (
	sdkRuns     = "sdk/generate"
	derivesRuns = "derives/second"
	// firstSource is what the first module is built from.
	firstSource = "first/main.src"
	// secondSource is what the second is, which the other generator writes.
	secondSource = "second/derived.src"
	// edited is what a change writes in firstSource.
	edited = "two"
	// settled is the second module's SDK code when firstSource holds two.
	settled = "of from of two"
)

// registerSDK registers the tests' SDK, once however often the tests run: its
// generator writes sdk.txt in each module, which is built from its *.src files.
var registerSDK = sync.OnceFunc(func() {
	declarations.RegisterBuiltin("fake", &declarations.SDK{
		Generator: model.Files{
			Inputs:  model.ModuleConfig,
			Outputs: []model.Output{{Kind: model.Exclusive, Paths: []string{"**/sdk.txt"}}},
		},
		Code: []string{"*.src"},
	})
})

// edits is a change of the tests' workspace: the new contents of files.
type edits map[string]string

// inMemory is a workspace of two modules of the tests' SDK, neither a client of
// the other, as a reconcile's State.
type inMemory struct {
	files tree.Files
	since since[edits]
	// wrote holds, for each run of the SDK's generator, the modules it wrote.
	wrote [][]string
}

// newInMemory returns the workspace with start applied, and up to date but for it.
func newInMemory(start edits, opts reconcile.Options) *inMemory {
	s := &inMemory{since: sinceStart(start, opts), files: tree.Files{
		model.Config: "[modules.first]\nsource = \"first\"\n[modules.second]\nsource = \"second\"\n" +
			"[sdks.fake]\nmodule = \"sdk\"\n[sdks.fake.scopes.first]\n[sdks.fake.scopes.second]\n",
		"first/dagger-module.toml":  "name = \"first\"\n",
		"second/dagger-module.toml": "name = \"second\"\n",
		firstSource:                 "one", "first/sdk.txt": "of one",
		secondSource: "from of one", "second/sdk.txt": "of from of one",
	}}
	maps.Copy(s.files, start)

	return s
}

func (*inMemory) Generators(context.Context) (map[string]reconcile.Generator, error) {
	return map[string]reconcile.Generator{
		sdkRuns: {Files: model.Files{
			Inputs:  []string{"*/*.src"},
			Outputs: []model.Output{{Kind: model.Exclusive, Paths: []string{"*/sdk.txt"}}},
		}},
		derivesRuns: {Files: model.Files{
			Inputs:  []string{"first/sdk.txt"},
			Outputs: []model.Output{{Kind: model.Exclusive, Paths: []string{secondSource}}},
		}},
	}, nil
}

func (s *inMemory) Run(
	ctx context.Context, name string, _ ownership.Declarations,
) (edits, error) {
	out := edits{}
	write := func(file, contents string) {
		if s.files[file] != contents {
			out[file] = contents
		}
	}

	if name == derivesRuns {
		write(secondSource, "from "+s.files["first/sdk.txt"])

		return out, nil
	}

	r, ok, err := s.since.reach(ctx, s.files, name, s.Changed)
	if err != nil {
		return nil, err
	}

	if !ok {
		return nil, errors.New(name + " is the generator of no SDK")
	}

	s.wrote = append(s.wrote, r.Modules)

	for _, dir := range r.Modules {
		for file, contents := range s.files {
			if path.Dir(file) == dir && path.Ext(file) == ".src" {
				write(dir+"/sdk.txt", "of "+contents)
			}
		}
	}

	return out, nil
}

func (s *inMemory) Apply(c edits) {
	maps.Copy(s.files, c)
	s.since.add(c)
}

func (*inMemory) Affects(_ context.Context, c edits, patterns []string) (bool, error) {
	matched, err := tree.Select(slices.Collect(maps.Keys(c)), patterns, nil)

	return len(matched) > 0, err
}

func (*inMemory) Changed(_ context.Context, c edits) ([]string, error) {
	return slices.Sorted(maps.Keys(c)), nil
}

func (s *inMemory) Matching(ctx context.Context, patterns []string) ([]string, error) {
	return s.files.Matching(ctx, patterns)
}

func (s *inMemory) Written(
	ctx context.Context, f model.Files, among func(string) bool,
) ([]ownership.Write, error) {
	return ownership.Written(ctx, f, s.files, among)
}

func (*inMemory) Declares(context.Context, edits) (bool, error) { return false, nil }

func (s *inMemory) Digest(context.Context) (string, error) {
	var b strings.Builder
	for _, file := range slices.Sorted(maps.Keys(s.files)) {
		b.WriteString(file + "=" + s.files[file] + "\n")
	}

	return b.String(), nil
}

// The modules an SDK's generator writes are found again for each of its runs:
// the change reaches the first module alone, whose SDK code another generator
// then writes a file of the second from, which reaches the second.
func TestReachEachRound(t *testing.T) {
	registerSDK()

	s := newInMemory(edits{firstSource: edited}, reconcile.Options{})

	start := s.since.changes[0]
	if err := reconcile.Settle[edits](t.Context(), s, start, reconcile.Options{}); err != nil {
		t.Fatal(err)
	}

	if s.files["second/sdk.txt"] != settled {
		t.Errorf("the second module's SDK code is %q, want %q, after runs that wrote %q",
			s.files["second/sdk.txt"], settled, s.wrote)
	}

	if len(s.wrote) < 2 || !slices.Equal(s.wrote[0], []string{"first"}) {
		t.Errorf("the generator's runs wrote %q, want first alone and then second too", s.wrote)
	}
}

// A module that is out of date and that the change does not reach stays so, and
// a reconcile of everything, whatever change it is given, brings it up to date.
func TestReachStale(t *testing.T) {
	registerSDK()

	for name, tc := range map[string]struct {
		opts reconcile.Options
		want string
	}{
		"from a change": {want: "stale"},
		"everything":    {reconcile.Options{All: true}, settled},
		"everything, in the other order": {
			reconcile.Options{All: true, Reverse: true}, settled,
		},
	} {
		t.Run(name, func(t *testing.T) {
			start := edits{firstSource: "one"}
			s := newInMemory(start, tc.opts)
			s.files["second/sdk.txt"] = "stale"

			if tc.opts.All {
				s.files[firstSource] = edited
			}

			if err := reconcile.Settle[edits](t.Context(), s, start, tc.opts); err != nil {
				t.Fatal(err)
			}

			if got := s.files["second/sdk.txt"]; got != tc.want {
				t.Errorf("the second module's SDK code is %q, want %q", got, tc.want)
			}
		})
	}
}

// The live workspace's reconcile starts from no change with All, and from the
// one it is given without.
func TestSinceStart(t *testing.T) {
	start := &core.Changeset{}

	if s := sinceStart(start, reconcile.Options{All: true}); !s.every || len(s.changes) != 0 {
		t.Errorf("sinceStart with All = %+v, want no change", s)
	}

	s := sinceStart(start, reconcile.Options{})
	if s.every || len(s.changes) != 1 || s.changes[0] != start {
		t.Errorf("sinceStart = %+v, want the change it was given", s)
	}
}

// Each run answers for every change so far, the one the reconcile started from
// among them, so one that failed writes, when it runs again, what it left.
func TestReachAllSoFar(t *testing.T) {
	registerSDK()

	s := newInMemory(edits{firstSource: edited}, reconcile.Options{})
	s.Apply(edits{secondSource: "other"})

	r, _, err := s.since.reach(t.Context(), s.files, sdkRuns, s.Changed)
	if want := []string{"first", "second"}; err != nil || !slices.Equal(r.Modules, want) {
		t.Errorf("reach = %q, %v, want %q", r.Modules, err, want)
	}
}

// Changes that cannot be listed fail the run, rather than reach nothing.
func TestReachUnlisted(t *testing.T) {
	registerSDK()

	s := newInMemory(edits{}, reconcile.Options{})
	refused := errors.New("refused")

	_, ok, err := s.since.reach(t.Context(), s.files, sdkRuns,
		func(context.Context, edits) ([]string, error) { return nil, refused })
	if ok || !errors.Is(err, refused) {
		t.Errorf("reach = %v, %v, want %v", ok, err, refused)
	}
}
