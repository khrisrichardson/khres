// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/osv.dev/pkg/osv"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories/marked"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	_ "github.com/khrisrichardson/khres/modules/npm/cli/pkg/pins"
	_ "github.com/khrisrichardson/khres/modules/rust-lang/cargo/pkg/pins"
)

// The sources of advisories that the checks of what is pinned judge by, as the packages that
// know each ecosystem register them, which is what two of the imports above are for.
const (
	npmSource    = "npm"
	cratesSource = "cargo"
	wolfiSource  = "wolfi"
)

// answerOf returns what the source of advisories name says of packages: as the
// advisories.json of workspace has it, or asked now where there is none, with each registry
// that its update policy names in place of a public one.
func answerOf(
	ctx context.Context, workspace tree.Tree, name string, packages map[string][]string,
) (*advisories.Answer, error) {
	recorded, err := workspace.Exists(ctx, advisories.Recording)
	if err != nil {
		return nil, fmt.Errorf("find %s: %w", advisories.Recording, err)
	}

	if !recorded {
		rules, statedErr := policy.Stated(ctx, workspace)
		if statedErr != nil {
			return nil, statedErr
		}

		return advisories.Ask(policy.With(ctx, rules), fetch.RetryClient, name, packages)
	}

	file, err := workspace.Contents(ctx, advisories.Recording)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", advisories.Recording, err)
	}

	answer, err := advisories.Recorded([]byte(file), name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", advisories.Recording, err)
	}

	return answer, nil
}

// decoded returns the section of answer, or an empty one when it has none.
func decoded[T any](answer *advisories.Answer) (*T, error) {
	var section T

	if answer.Section == nil {
		return &section, nil
	}

	if err := json.Unmarshal(answer.Section, &section); err != nil {
		return nil, fmt.Errorf("read the advisories: %w", err)
	}

	return &section, nil
}

// unjudged returns why nothing was judged of what, the packages that advisories.json was not
// asked about, or nil when there are none.
func unjudged(what []string) error {
	if len(what) == 0 {
		return nil
	}

	return fmt.Errorf("%s was not asked about: %s; write it again with "+
		"dagger generate pins/advisories", advisories.Recording, strings.Join(what, ", "))
}

// writtenOn says when answer's file was written, or "" for what was asked now.
func writtenOn(answer *advisories.Answer) string {
	if answer == nil || answer.On == "" {
		return ""
	}

	return advisories.Recording + " was written on " + answer.On
}

// versionsOf returns packages by name, each with its versions.
func versionsOf(packages []osv.Package) map[string][]string {
	versions := map[string][]string{}

	for _, p := range packages {
		if !slices.Contains(versions[p.Name], p.Version) {
			versions[p.Name] = append(versions[p.Name], p.Version)
		}
	}

	return versions
}

// standing is what can be done about a vulnerability of a locked version. A higher one is the
// more pressing.
type standing int

const (
	// unfixed has no later version that fixes it, so no move clears it.
	unfixed standing = iota
	// fixed has one.
	fixed
	// refused is of a record of a malicious release, or one that names the locked version and
	// no range: that version is not to be used at all.
	refused
)

// standingsIn returns, for each of packages, the IDs of section's vulnerabilities that affect
// it, each with its standing.
func standingsIn(
	section *marked.Section, packages []osv.Package,
) map[osv.Package]map[string]standing {
	known := map[osv.Package]map[string]standing{}

	for _, p := range packages {
		if _, seen := known[p]; seen {
			continue
		}

		known[p] = map[string]standing{}
		named := osv.Naming(p, section.Vulnerabilities)

		for id, versions := range osv.Fixed(p, section.Vulnerabilities) {
			switch {
			case osv.IsMalicious(id):
				known[p][id] = refused
			case slices.ContainsFunc(versions, func(v string) bool { return semverAbove(v, p.Version) }):
				known[p][id] = fixed
			case slices.Contains(named, id):
				known[p][id] = refused
			default:
				known[p][id] = unfixed
			}
		}
	}

	return known
}
