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
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// memoryHost is a Host over files in memory.
type memoryHost struct {
	transformers []Transformer[tree.Files]
	rejected     []Rejection
	unchecked    error
	// asked are the setters whose signature rules were asked.
	asked []string
	// standing is how a version of an npm package stands at its source, and down why
	// the source can't be asked.
	standing map[string]pinsapply.Standing
	down     error
}

func (h *memoryHost) Applied(
	ctx context.Context, source tree.Files, report string,
) (*pinsapply.Result, error) {
	return pinsapply.Run(ctx, source, report, &pinsapply.Lookups{
		Versions: map[string]pinsapply.ReadVersion{
			"pkg:npm/": func(_ context.Context, name, version string) (pinsapply.Standing, error) {
				return h.standing[name+"@"+version], h.down
			},
		},
	})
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

// A pin whose new version its publisher withdrew is held, in every file that has it,
// with a record that says so, and the others move.
func TestPinsWithdrawn(t *testing.T) {
	const other = "b/env.yaml"

	source := tree.Files{foundFile: npmPin + movesToolPin, other: "# A comment.\n" + npmPin}
	host := &memoryHost{
		transformers: []Transformer[tree.Files]{npmMoves(), toolMoves()},
		standing: map[string]pinsapply.Standing{
			"prettier@" + foundTo: {Withdrawn: "use another"},
		},
	}

	pinned, records, err := Pins(t.Context(), host, source)
	if err != nil {
		t.Fatal(err)
	}

	if want := (tree.Files{foundFile: npmPin + movesToolTo, other: source[other]}); !maps.Equal(
		pinned, want) {
		t.Errorf("Pins wrote %q; want %q", pinned, want)
	}

	if len(records) != 2 || records[0].Source != foundNpm ||
		records[0].Reason != reasonHeldWithdrawn || records[0].To != foundTo ||
		!strings.Contains(records[0].Detail, "use another") || records[1].Reason != reasonNewest {
		t.Errorf("records = %+v; want prettier held as withdrawn, and tool moved", records)
	}
}

// A withdrawn pin's record is its source's, though its setter says more than the source,
// and no other's.
func TestRecordsWithout(t *testing.T) {
	pins := pinsOf(t, "TOOL: 1.0.0 # pin: pkg:npm/tool # kpt-set: ${"+movesTool+"?semver/string}\n")
	l := LookedUp{pins: pins, records: []Record{{Source: movesTool}, {Source: movesTool + "-other"}}}

	got := l.recordsWithout([]pinsapply.Refusal{{File: foundFile, Line: 1, Message: foundDown}})

	want := []Record{
		{Source: movesTool, Reason: reasonHeldWithdrawn, Detail: foundDown}, l.records[1],
	}
	if !slices.Equal(got, want) || l.records[0].Reason != "" {
		t.Errorf("recordsWithout = %+v, leaving %+v; want %+v", got, l.records, want)
	}

	// One that is too new names no release it moves to, as the floor's others don't.
	l.records[0].To = foundTo
	got = l.recordsWithout([]pinsapply.Refusal{
		{File: foundFile, Line: 1, Message: foundDown, Rule: pinsapply.RuleTooNew},
	})

	want[0].Reason = reasonHeldFloor
	if !slices.Equal(got, want) {
		t.Errorf("recordsWithout = %+v; want %+v", got, want)
	}

	// One that waits for approval names the release it may move to.
	got = l.recordsWithout([]pinsapply.Refusal{
		{File: foundFile, Line: 1, Message: foundDown, Rule: pinsapply.RuleApproval},
	})

	want[0].Reason, want[0].To = reasonHeldApproval, foundTo
	if !slices.Equal(got, want) {
		t.Errorf("recordsWithout = %+v; want %+v", got, want)
	}
}

// The pins that stay are those their publisher withdrew, those too new and those that wait
// for approval, but not those the report itself holds; any other refusal is an error.
func TestStaying(t *testing.T) {
	young := pinsapply.Refusal{File: foundFile, Rule: pinsapply.RuleTooNew}
	waits := pinsapply.Refusal{File: foundFile, Rule: pinsapply.RuleApproval}
	withdrawn := pinsapply.Refusal{File: foundFile, Rule: pinsapply.RuleWithdrawn}
	result := &pinsapply.Result{
		Held:    []pinsapply.Refusal{{File: foundFile, Rule: pinsapply.RuleReport}, young, waits},
		Refused: []pinsapply.Refusal{withdrawn},
	}

	got, err := staying(result)
	if want := []pinsapply.Refusal{young, waits, withdrawn}; err != nil || !slices.Equal(got, want) {
		t.Errorf("staying = %+v, %v; want %+v", got, err, want)
	}

	result.Refused[0].Rule = pinsapply.RuleMoved
	if got, err := staying(result); err == nil {
		t.Errorf("staying = %+v; want an error for a moved tag", got)
	}
}

// No pin moves when a transformer fails, when the signature rules or a source can't be
// asked, or when a source does not have what the lookup found there, and the error
// names every one that failed.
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
		"a source": {
			&memoryHost{
				transformers: []Transformer[tree.Files]{npmMoves(), toolMoves()},
				down:         errors.New(foundDown),
			},
			[]string{foundDown, "pkg:npm/prettier", "pkg:npm/tool"},
		},
		"a source without it": {
			&memoryHost{
				transformers: []Transformer[tree.Files]{npmMoves(), toolMoves()},
				standing: map[string]pinsapply.Standing{
					"prettier@" + foundTo: {Withdrawn: "use another"}, "tool@2.0.0": {Missing: "gone"},
				},
			},
			[]string{"run it again", foundFile, "pkg:npm/tool has no version 2.0.0"},
		},
		"a pin nothing looks up": {
			&memoryHost{transformers: []Transformer[tree.Files]{npmMoves()}},
			[]string{"pkg:npm/tool"},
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

	found, err := Lookup(t.Context(), host, source)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"npm could not read a/tool.go"}; !slices.Equal(found.Problems, want) {
		t.Errorf("problems = %q; want %q", found.Problems, want)
	}

	states := map[string]pinsreport.State{}

	for _, pin := range found.Found {
		states[pin.Pin.File] = pin.State

		if pin.To.Version == "" || pin.To.Version == pin.Pin.Version {
			t.Errorf("found %+v; want the version it would move to", pin)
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

	found, err := Lookup(t.Context(), host, tree.Files{foundFile: npmPin})
	if err != nil {
		t.Fatal(err)
	}

	if len(found.Found) != 1 || found.Found[0].State != pinsreport.Unreadable ||
		len(found.Problems) != 1 {
		t.Errorf("Lookup = %+v; want the pin unreadable and one problem", found)
	}
}
