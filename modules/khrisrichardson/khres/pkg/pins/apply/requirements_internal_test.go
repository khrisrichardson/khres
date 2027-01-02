// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"
)

const (
	toolMod, libraryMod = "tool/go.mod", "library/go.mod"

	netModule, textModule, yamlModule = "example.com/net", "example.com/Text", "example.com/yaml"
	libraryModule                     = "example.com/library"

	atFirst, atNext, atLater = "v0.1.0", "v0.2.0", "v1.0.0"
)

// requiring is a workspace of a tool that requires two modules and a library it replaces
// with its directory, and of that library, which requires one of the same.
func requiring() tree.Files {
	return tree.Files{
		toolMod: "module example.com/tool\n\ngo 1.26.0\n\nrequire (\n\t" + netModule + " " + atFirst +
			"\n\t" + textModule + " " + atFirst + "\n\t" + libraryModule + " v0.0.0\n\t" + yamlModule +
			" " + atFirst + " // indirect\n)\n\nreplace " + libraryModule + " => ../library\n",
		libraryMod: "module " + libraryModule + "\n\ngo 1.26.0\n\nrequire " + netModule + " " +
			atFirst + "\n",
	}
}

// requirementsReport returns the report of source in which each requirement is as states
// has its module, or current. One that moves is offered atNext, and one held waits for it.
func requirementsReport(
	t *testing.T, source tree.Tree, states map[string]pinsreport.State,
) string {
	t.Helper()

	all, err := requirements.Read(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	found := make([]pinsreport.Requirement, len(all))

	for i := range all {
		state, ok := states[all[i].Module]
		if !ok {
			state = pinsreport.Current
		}

		to := all[i].Pin
		to.Version = atNext
		found[i] = pinsreport.Requirement{
			Pin: all[i].Pin, State: state, To: to, Why: "as " + all[i].Module,
			Module: all[i].Module, Replaced: all[i].Replaced,
		}
	}

	text, err := pinsreport.WriteRequirements(found, nil)
	if err != nil {
		t.Fatal(err)
	}

	return text
}

// listing has every version but missing.
func listing() *Lookups {
	return &Lookups{Versions: map[string]ReadVersion{
		"pkg:golang/": func(_ context.Context, _, version string) (Standing, error) {
			if version == missing {
				return Standing{Missing: "it was withdrawn"}, nil
			}

			return Standing{}, nil
		},
	}}
}

// movedTo returns the requirements m moves, each as its file, module and version.
func movedTo(m *RequirementMoves) []string {
	moved := make([]string, len(m.Moved))
	for i := range m.Moved {
		moved[i] = strings.Join([]string{m.Moved[i].File, m.Moved[i].Module, m.Moved[i].Version}, " ")
	}

	return moved
}

// A requirement moves in every go.mod whose entry says so, named as its go.mod writes it.
// One that is held waits, one that could not be looked up is not judged, and a replaced
// one is left out.
func TestRequirements(t *testing.T) {
	source := requiring()

	got, err := Requirements(t.Context(), source, requirementsReport(t, source,
		map[string]pinsreport.State{
			netModule: pinsreport.Moves, textModule: pinsreport.Moves,
		}), listing())
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		libraryMod + " " + netModule + " " + atNext, toolMod + " " + netModule + " " + atNext,
		toolMod + " " + textModule + " " + atNext,
	}
	if moved := movedTo(got); !slices.Equal(moved, want) || got.Err() != nil ||
		len(got.Refused)+len(got.Held) != 0 ||
		!slices.Equal(got.Examined, []string{libraryMod, toolMod}) {
		t.Errorf("Requirements = %+v, moving %q; want %q", got, moved, want)
	}

	got, err = Requirements(t.Context(), source, requirementsReport(t, source,
		map[string]pinsreport.State{
			netModule: pinsreport.Held, textModule: pinsreport.Unreadable,
		}), listing())
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Moved) != 0 || len(got.Held) != 2 || got.Held[0].Rule != RuleReport ||
		len(got.Unjudged) != 1 || !strings.Contains(got.Unjudged[0], "text") {
		t.Errorf("Requirements = %+v; want net held in both files and Text not judged", got)
	}
}

// A requirement the update policy keeps from what it is offered waits, one that waits for
// approval does too, and a version Go does not list is refused.
func TestRequirements_Judged(t *testing.T) {
	source := requiring()
	moves := requirementsReport(t, source, map[string]pinsreport.State{netModule: pinsreport.Moves})

	for name, c := range map[string]struct {
		text, rule string
		ask        func(ask *Lookups)
		refused    bool
	}{
		"policy": {moves, RulePolicy, func(ask *Lookups) {
			ask.Outside = func([]marker.Pin) func(string) string {
				return func(string) string { return "patches alone" }
			}
		}, false},
		"approval": {moves, RuleApproval, func(ask *Lookups) {
			ask.Approval = func([]marker.Pin) string { return "someone approves it" }
		}, false},
		"not listed": {
			strings.ReplaceAll(moves, atNext, missing), RuleMissing, func(*Lookups) {}, true,
		},
		"older": {
			strings.ReplaceAll(moves, atNext, "v0.0.9"), RuleDowngrade, func(*Lookups) {}, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			ask := listing()
			c.ask(ask)

			got, err := Requirements(t.Context(), source, c.text, ask)
			if err != nil {
				t.Fatal(err)
			}

			stay := got.Held
			if c.refused {
				stay = got.Refused
			}

			if len(got.Moved) != 0 || len(stay) != 2 || stay[0].Rule != c.rule ||
				len(got.Held)+len(got.Refused) != 2 {
				t.Errorf("Requirements = %+v; want both kept by %s", got, c.rule)
			}
		})
	}
}

// A report of another tree moves nothing, and a requirement with no entry is not judged.
func TestRequirements_Stale(t *testing.T) {
	source := requiring()
	text := requirementsReport(t, source, map[string]pinsreport.State{netModule: pinsreport.Moves})

	moved := requiring()
	moved[libraryMod] = strings.ReplaceAll(moved[libraryMod], atFirst, atNext)

	if got, err := Requirements(t.Context(), moved, text, listing()); err == nil ||
		!strings.Contains(err.Error(), libraryMod) {
		t.Errorf("Requirements = %+v, %v; want the report refused for %s", got, err, libraryMod)
	}

	added := requiring()
	added[libraryMod] += "\nrequire " + yamlModule + " " + atFirst + "\n"

	got, err := Requirements(t.Context(), added, text, listing())
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Unjudged) != 1 || !strings.Contains(got.Unjudged[0], yamlModule) {
		t.Errorf("Requirements = %+v; want %s not judged", got, yamlModule)
	}
}

// Once Go has moved the requirements, one that is where the report has it did not stray,
// and one that what moved requires at a newer version did, with why it is not to be there:
// a held one, and a private one, which the report offers no version.
func TestRequirementMoves_Strayed(t *testing.T) {
	t.Run("held", func(t *testing.T) { strays(t, pinsreport.Held, "as "+textModule) })
	t.Run("private", func(t *testing.T) {
		strays(t, pinsreport.Follows, "the report offers it no such version")
	})
}

// strays checks that textModule, which the report has in state, strays when what moved
// requires it newer, and that the refusal gives why.
func strays(t *testing.T, state pinsreport.State, why string) {
	t.Helper()

	source := requiring()

	m, err := Requirements(t.Context(), source, requirementsReport(t, source,
		map[string]pinsreport.State{netModule: pinsreport.Moves, textModule: state}), listing())
	if err != nil {
		t.Fatal(err)
	}

	read := func(text string) []requirements.Requirement {
		moved := requiring()
		for file := range moved {
			moved[file] = strings.ReplaceAll(moved[file], netModule+" "+atFirst, netModule+" "+atNext)
		}

		moved[toolMod] = strings.ReplaceAll(moved[toolMod], textModule+" "+atFirst, textModule+" "+text)

		now, readErr := requirements.Read(t.Context(), moved)
		if readErr != nil {
			t.Fatal(readErr)
		}

		return now
	}

	if strayed := m.Strayed(read(atFirst)); len(strayed) != 0 {
		t.Errorf("Strayed = %+v; want none", strayed)
	}

	strayed := m.Strayed(read(atLater))
	if len(strayed) != 1 || strayed[0].Module != textModule || strayed[0].Version != atLater ||
		strayed[0].Want != atFirst {
		t.Fatalf("Strayed = %+v; want %s alone", strayed, textModule)
	}

	m.Refuse(&strayed[0], []string{netModule + "@" + atNext})

	if len(m.Refused) != 1 || m.Refused[0].Rule != RuleStrayed || m.Refused[0].File != toolMod {
		t.Fatalf("Refused = %+v; want %s by %s", m.Refused, textModule, RuleStrayed)
	}

	for _, says := range []string{
		textModule, atLater, atFirst, netModule + "@" + atNext, why,
	} {
		if !strings.Contains(m.Refused[0].Message, says) {
			t.Errorf("the refusal says %q; want it to name %q", m.Refused[0].Message, says)
		}
	}
}

// A requirement that was not judged did not stray, nor did one that is replaced now.
func TestRequirementMoves_Strayed_Unjudged(t *testing.T) {
	at := func(module, version string, replaced bool) requirements.Requirement {
		return requirements.Requirement{
			File: toolMod, Version: version, Module: module, Replaced: replaced,
		}
	}

	m := &RequirementMoves{all: []requirements.Requirement{at(netModule, atFirst, false)}}

	if got := m.Strayed([]requirements.Requirement{
		at(netModule, atNext, true), at(yamlModule, atNext, false),
	}); len(got) != 0 {
		t.Errorf("Strayed = %+v; want none", got)
	}
}

// A refusal gives the reason that holds the requirement itself, the first of its go.mod too,
// and says that what moved requires it when no module is named.
func TestRequirementMoves_Refuse(t *testing.T) {
	first := requirements.Requirement{
		File: toolMod, Version: atFirst, Line: 3, Module: netModule,
	}
	m := &RequirementMoves{all: []requirements.Requirement{first}}
	m.Held = []Refusal{
		{File: toolMod, Message: "it is too new", Line: 3},
		{File: toolMod, Message: "another line", Line: 4},
		{File: libraryMod, Message: "another file", Line: 3},
	}

	m.Refuse(&Strayed{Requirement: first, Want: atNext}, nil)

	if len(m.Refused) != 1 || !strings.Contains(m.Refused[0].Message,
		"since what moved requires it so, and it is too new: ") {
		t.Errorf("Refused = %+v; want what moved, and its own reason", m.Refused)
	}
}
