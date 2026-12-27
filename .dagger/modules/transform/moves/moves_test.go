// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package moves

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// memoryHost is a Host over files in memory.
type memoryHost struct {
	transformers []Transformer[tree.Files]
	rejected     []Rejection
	unchecked    error
	// asked are the setters whose signature rules were asked.
	asked []string
}

func (h *memoryHost) Transformers(
	_ context.Context, _, _ tree.Files,
) ([]Transformer[tree.Files], error) {
	return h.transformers, nil
}

func (h *memoryHost) Rejected(
	_ context.Context, _ tree.Files, moved []string,
) ([]Rejection, error) {
	h.asked = append(h.asked, moved...)

	return h.rejected, h.unchecked
}

func (*memoryHost) Edited(
	_ context.Context, from tree.Files, edits tree.Edits,
) (tree.Files, error) {
	out := maps.Clone(from)

	for i := range edits {
		if edits[i].Removed {
			delete(out, edits[i].Path)
		} else {
			out[edits[i].Path] = edits[i].Contents
		}
	}

	return out, edits.Valid()
}

// replacer is a transformer of one setter, which writes to where a file has from.
type replacer struct {
	setter, from, to string
	failure          string
}

func (r *replacer) Name(context.Context) (string, error) { return r.setter, nil }

func (r *replacer) Claims(_ context.Context, setters []string) ([]string, error) {
	return slices.DeleteFunc(slices.Clone(setters), func(s string) bool { return s != r.setter }), nil
}

func (r *replacer) Attempt(_ context.Context, source tree.Files) (*Attempt[tree.Files], error) {
	out := tree.Files{}
	for name, contents := range source {
		out[name] = strings.ReplaceAll(contents, r.from, r.to)
	}

	return &Attempt[tree.Files]{Tree: out, Failure: r.failure, Results: []Result{{
		Source: r.setter, Setter: r.setter, Reason: reasonNewest, Version: r.to,
	}}}, nil
}

const (
	movesTool    = "https://www.npmjs.com/package/tool"
	movesToolPin = "TOOL: 1.0.0 # pin: pkg:npm/tool # kpt-set: ${" + movesTool + "}\n"
	movesToolTo  = "TOOL: 2.0.0 # pin: pkg:npm/tool # kpt-set: ${" + movesTool + "}\n"
)

// npmMoves and toolMoves return the transformers of the two pins.
func npmMoves() *replacer { return &replacer{setter: foundNpm, from: foundWas, to: foundTo} }

func toolMoves() *replacer { return &replacer{setter: movesTool, from: "1.0.0", to: "2.0.0"} }

// Each transformer runs on what the one before it wrote. A move a signature rule
// rejects is taken back, the others stand, and a record says why of each. One that
// claims no setter does not run.
func TestPins(t *testing.T) {
	source := tree.Files{foundFile: npmPin + movesToolPin}
	host := &memoryHost{
		transformers: []Transformer[tree.Files]{
			npmMoves(), toolMoves(), &replacer{setter: foundImage, from: "TOOL", to: "BROKEN"},
		},
		rejected: []Rejection{{Setter: foundNpm, Reason: foundUnsigned}},
	}

	pinned, records, err := Pins(t.Context(), host, source)
	if err != nil {
		t.Fatal(err)
	}

	if want := npmPin + movesToolTo; pinned[foundFile] != want {
		t.Errorf("Pins wrote\n%s\nwant\n%s", pinned[foundFile], want)
	}

	if source[foundFile] != npmPin+movesToolPin {
		t.Error("Pins changed its source")
	}

	if want := []string{foundNpm, movesTool}; !slices.Equal(host.asked, want) {
		t.Errorf("asked the signature rules of %q; want %q", host.asked, want)
	}

	want := []Record{
		{
			Source: foundNpm, From: foundWas, To: foundTo, Reason: reasonHeldSignature,
			Detail: foundUnsigned,
		},
		{Source: movesTool, From: "1.0.0", To: "2.0.0", Reason: reasonNewest},
	}
	if !slices.Equal(records, want) {
		t.Errorf("records = %+v; want %+v", records, want)
	}
}

// No pin moves when a transformer fails, or when the signature rules can't be asked,
// and the error names every transformer that failed.
func TestPinsFail(t *testing.T) {
	npm, tool := npmMoves(), toolMoves()
	npm.failure, tool.failure = "npm is down", "tool is down"

	for name, c := range map[string]struct {
		host *memoryHost
		want []string
	}{
		"two transformers": {
			&memoryHost{transformers: []Transformer[tree.Files]{npm, tool}},
			[]string{npm.failure, tool.failure},
		},
		"the signature rules": {
			&memoryHost{
				transformers: []Transformer[tree.Files]{toolMoves()}, unchecked: errors.New(foundDown),
			},
			[]string{foundDown},
		},
	} {
		t.Run(name, func(t *testing.T) {
			pinned, records, err := Pins(t.Context(), c.host,
				tree.Files{foundFile: npmPin + movesToolPin})
			if err == nil || pinned != nil || records != nil {
				t.Fatalf("Pins = %v, %+v, %v; want only an error", pinned, records, err)
			}

			for _, want := range c.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Pins = %v; want it to say %q", err, want)
				}
			}
		})
	}
}

// Lookup says of each pin what Pins would do, a pin only a marker names among them,
// and names no stand-in. A transformer that fails moves none of its own pins, and is a
// problem, and the others are still looked up.
func TestLookup(t *testing.T) {
	const alone = "const tool = \"1.0.0\" // pin: pkg:npm/tool\n"

	npm := npmMoves()
	npm.failure = "npm could not read a/tool.go.pins.yaml"

	source := tree.Files{foundFile: npmPin, "a/tool.go": "package a\n\n" + alone}
	host := &memoryHost{transformers: []Transformer[tree.Files]{npm, toolMoves()}}

	found, problems, err := Lookup(t.Context(), host, source)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"npm could not read a/tool.go"}; !slices.Equal(problems, want) {
		t.Errorf("problems = %q; want %q", problems, want)
	}

	states := map[string]pinsreport.State{}

	for i := range found {
		states[found[i].Pin.File] = found[i].State

		if found[i].To.Version == "" || found[i].To.Version == found[i].Pin.Version {
			t.Errorf("found %+v; want the version it would move to", found[i])
		}
	}

	want := map[string]pinsreport.State{
		foundFile: pinsreport.Held, "a/tool.go": pinsreport.Moves,
	}
	if !maps.Equal(states, want) {
		t.Errorf("states = %v; want %v", states, want)
	}
}

// When the signature rules can't be asked, a pin that would move is unreadable, never
// free to move.
func TestLookupUnchecked(t *testing.T) {
	host := &memoryHost{
		transformers: []Transformer[tree.Files]{npmMoves()}, unchecked: errors.New(foundDown),
	}

	found, problems, err := Lookup(t.Context(), host, tree.Files{foundFile: npmPin})
	if err != nil {
		t.Fatal(err)
	}

	if len(found) != 1 || found[0].State != pinsreport.Unreadable || len(problems) != 1 {
		t.Errorf("Lookup = %+v, %q; want the pin unreadable and one problem", found, problems)
	}
}
