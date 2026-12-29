// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"
)

// goModules is the manager by which Renovate reads go.mod files, and direct the type it
// gives the modules one requires directly.
const (
	goModules = "gomod"
	direct    = "require"
)

// RequirementMoves is what Requirements found.
type RequirementMoves struct {
	Result

	// Moved are the requirements that move, each at the version it moves to.
	Moved []requirements.Requirement
	// all are those that Requirements judged, each at the version it was at.
	all []requirements.Requirement
}

// Requirements returns which direct requirements of source's go.mod files move to what
// text, Renovate's report.json, offers each, judged as Run judges a pin. The report names
// each by its module path under the go.mod that requires it, as Renovate's own does. A
// requirement that a replace directive reads from elsewhere is left out.
//
// It writes nothing. What a module requires follows from what its requirements do, so
// only Go can move one, and Strayed says what moved beside them.
func Requirements(
	ctx context.Context, source tree.Tree, text string, ask *Lookups,
) (*RequirementMoves, error) {
	all, err := requirements.Read(ctx, source)
	if err != nil {
		return nil, err
	}

	entries, problems, err := readEntries(text, requiredIn)
	if err != nil {
		return nil, err
	}

	entries = slices.DeleteFunc(entries, func(e entry) bool {
		return slices.ContainsFunc(all, func(r requirements.Requirement) bool {
			return r.Replaced && e.covers(&r.Pin)
		})
	})
	all = slices.DeleteFunc(all, func(r requirements.Requirement) bool { return r.Replaced })

	pins := make([]marker.Pin, len(all))
	for i := range all {
		pins[i] = all[i].Pin
	}

	m := &RequirementMoves{Unjudged: problems, all: all}

	now, err := m.judgeAll(ctx, source, pins, entries, &fileNames{}, ask)
	if err != nil {
		return nil, err
	}

	for i := range now {
		// A requirement's symbol is its module path.
		m.Moved = append(m.Moved, requirements.Requirement{Pin: now[i], Module: now[i].Symbol})
	}

	return m, nil
}

// requiredIn returns the modules that file, which manager read, requires directly, each
// named by its purl, with file as the one it is about.
func requiredIn(manager string, file *packageFile) []dependency {
	if manager != goModules {
		return nil
	}

	var required []dependency

	for i := range file.Deps {
		if file.Deps[i].DepType != direct {
			continue
		}

		of := file.Deps[i]
		of.DepName, of.DepType = "pkg:golang/"+of.DepName, file.Path
		required = append(required, of)
	}

	return required
}

// Strayed is a requirement that is not at the version it was judged to be at.
type Strayed struct {
	requirements.Requirement

	// Want is that version: the one it moved to, or the one it stays at.
	Want string
}

// Strayed returns those of after, the direct requirements once those of m moved, that are
// at another version than m has them at: one that m holds, or moved to an older version,
// and that a module it moved requires at a newer one. A requirement that m did not judge
// is not among them.
func (m *RequirementMoves) Strayed(after []requirements.Requirement) []Strayed {
	type at struct{ file, module string }

	want := map[at]string{}

	for _, of := range [][]requirements.Requirement{m.all, m.Moved} {
		for i := range of {
			want[at{of[i].File, of[i].Module}] = of[i].Version
		}
	}

	var strayed []Strayed

	for i := range after {
		version := want[at{after[i].File, after[i].Module}]
		if version != "" && !after[i].Replaced && after[i].Version != version {
			strayed = append(strayed, Strayed{Requirement: after[i], Want: version})
		}
	}

	return strayed
}

// Refuse records that s keeps every requirement where it is, naming by, the modules that
// require it at the version it strayed to, and why it is not to be there.
func (m *RequirementMoves) Refuse(s *Strayed, by []string) {
	requires := "what moved requires it so"
	if len(by) > 0 {
		requires = "it is required so by " + strings.Join(by, " and ")
	}

	why := "the report offers it no such version"

	for i := range m.Held {
		if m.Held[i].File == s.File && m.Held[i].Line == lineOf(m.all, s) {
			why = m.Held[i].Message
		}
	}

	m.refuse([]marker.Pin{s.Pin}, RuleStrayed, fmt.Sprintf(
		"it would be at %s and not %s, since %s, and %s: nothing moved, so hold what requires it or "+
			"let it move too", s.Version, s.Want, requires, why))
}

// lineOf returns the line s was at in all, before anything moved.
func lineOf(all []requirements.Requirement, s *Strayed) int {
	at := slices.IndexFunc(all, func(r requirements.Requirement) bool {
		return r.File == s.File && r.Module == s.Module
	})
	if at < 0 {
		return 0
	}

	return all[at].Line
}
