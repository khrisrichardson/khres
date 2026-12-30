// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package behind keeps the Go modules that are clients of a server at or behind the
// version of the server that a workspace pins. It reads which are from the statements of
// the module's clients setting, and writes their ranges into the update policy.
//
// A client newer than its server may ask for what the server doesn't have.
package behind

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy/limits"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/requirements"
)

// Region names the region of the update policy that holds the ranges.
const Region = "pins/server-versions"

// Rules returns the edit that gives the update policy of source the range of each client
// that statements, those of the clients setting, name. Each stays in what the rules before
// the region allow. With no statement the region is emptied.
func Rules(ctx context.Context, source tree.Tree, statements []string) (tree.Edits, error) {
	region := limits.Region{
		Name: Region, Beyond: "versions ahead of its server's",
		Remedy: "let one statement of the clients setting alone name it",
	}

	if len(statements) == 0 {
		return region.Write(ctx, source, nil)
	}

	return region.Write(ctx, source, func(earlier *policy.Policy) ([]limits.Group, error) {
		all, _, err := clientsOf(ctx, source, statements)
		if err != nil {
			return nil, err
		}

		return groups(all, earlier)
	})
}

// groups returns the limits of all, those of one go.mod and server together, given the
// rules earlier.
func groups(all []limited, earlier *policy.Policy) ([]limits.Group, error) {
	var of []limits.Group

	for i := range all {
		c := &all[i]

		narrowed, err := limits.Narrow(earlier, &c.Pin, c.bound.allowed())
		if err != nil {
			return nil, err
		}

		why := fmt.Sprintf("A client of %s, which %s has at %s, stays at or behind it.",
			c.server.Written, c.server.File, c.server.Version)
		if last := len(of) - 1; last >= 0 && of[last].Files == c.File && of[last].Description == why {
			of[last].Limits = append(of[last].Limits, narrowed...)
		} else {
			of = append(of, limits.Group{Description: why, Files: c.File, Limits: narrowed})
		}
	}

	return of, nil
}

// limited is a client that a go.mod requires, and what it stays behind.
type limited struct {
	requirements.Requirement

	server marker.Pin
	bound  bound
}

// clientsOf returns the clients in source that statements name, statement by statement and
// go.mod by go.mod, and which names that statements leave out are of none. It fails for a
// statement whose client, server or files name nothing in source, and for a server with
// more than one version.
func clientsOf(
	ctx context.Context, source tree.Tree, statements []string,
) (all []limited, unused []string, err error) {
	marked, err := khrespins.Markers(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	required, err := requirements.All(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	required = slices.DeleteFunc(required, func(r requirements.Requirement) bool {
		return r.Replaced
	})

	var errs []error

	for _, written := range statements {
		s, err := parse(written)
		if err != nil {
			errs = append(errs, err)

			continue
		}

		server, err := s.serverIn(marked)
		if err != nil {
			errs = append(errs, fmt.Errorf("the clients setting's %q: %w", written, err))

			continue
		}

		of, none, err := s.clientsIn(required, &server)
		if err != nil {
			errs = append(errs, fmt.Errorf("the clients setting's %q: %w", written, err))
		}

		all, unused = append(all, of...), append(unused, none...)
	}

	return all, unused, errors.Join(errs...)
}

// serverIn returns the pin among marked of the server that s names. Several at one version
// are as one.
func (s *statement) serverIn(marked []marker.Pin) (marker.Pin, error) {
	for _, file := range s.files {
		if !slices.ContainsFunc(marked, func(pin marker.Pin) bool {
			return named(&pin, nil, []string{file})
		}) {
			return marker.Pin{}, fmt.Errorf("%q is no purl, and matches no file with a pin", file)
		}
	}

	var of []marker.Pin

	for i := range marked {
		if marked[i].Purl == s.server && (len(s.files) == 0 || named(&marked[i], nil, s.files)) {
			of = append(of, marked[i])
		}
	}

	if len(of) == 0 {
		return marker.Pin{}, fmt.Errorf("no pin in those files is of the server %s", s.server)
	}

	for i := range of {
		if of[i].Version != of[0].Version {
			return marker.Pin{}, fmt.Errorf("the server is at %s in %s and at %s in %s: name the files "+
				"of one", of[0].Version, at(of[0].File, of[0].Line), of[i].Version,
				at(of[i].File, of[i].Line))
		}
	}

	return of[0], nil
}

// clientsIn returns those of required that s names as clients of server, and which of the
// names it leaves out are of none.
func (s *statement) clientsIn(
	required []requirements.Requirement, server *marker.Pin,
) (all []limited, unused []string, err error) {
	bounds, found := make([]bound, len(s.clients)), make([]bool, len(s.clients))
	excepts := map[string]bool{}

	for i := range s.clients {
		if bounds[i], err = boundOf(s.clients[i].template, server.Version); err != nil {
			return nil, nil, fmt.Errorf("the server in %s: %w", at(server.File, server.Line), err)
		}
	}

	for n := range required {
		r := &required[n]

		i := slices.IndexFunc(s.clients, func(c client) bool {
			return named(&r.Pin, []string{c.name}, nil)
		})
		if i < 0 {
			continue
		}

		found[i] = true

		if j := slices.IndexFunc(s.except, func(name string) bool {
			return named(&r.Pin, []string{name}, nil)
		}); j >= 0 {
			excepts[s.except[j]] = true

			continue
		}

		all = append(all, limited{Requirement: *r, server: *server, bound: bounds[i]})
	}

	for i := range found {
		if !found[i] {
			err = errors.Join(err, fmt.Errorf("no go.mod requires the client %s", s.clients[i].name))
		}
	}

	for _, name := range s.except {
		if !excepts[name] {
			unused = append(unused, name)
		}
	}

	return all, unused, err
}

// named reports whether pin has one of names and is in one of files, as a rule of the
// update policy names its pins. An empty list is of any.
func named(pin *marker.Pin, names, files []string) bool {
	rule := policy.Policy{PackageRules: []policy.Rule{{
		MatchDepNames: names, MatchFileNames: files, AllowedVersions: "*",
	}}}

	return rule.For(pin).AllowedVersions != ""
}

// Wrong is what is wrong with a client, at a line of File, or 0 for the whole of it.
type Wrong struct {
	File, Message string
	Line          int
	// Kind says which it is.
	Kind Kind
}

// Kind is one of what may be wrong.
type Kind int

// What may be wrong.
const (
	// Ahead is a client newer than its server.
	Ahead Kind = iota
	// Empty is a client that the update policy leaves no version to move to.
	Empty
	// Unused is a name that a statement leaves out, and that is of no client.
	Unused
)

// Check returns what is wrong with the clients in source that statements name, and the
// go.mod files that require them. It fails as Rules does. An indirect requirement counts
// too, since a direct one raises it.
func Check(
	ctx context.Context, source tree.Tree, statements []string,
) (wrong []Wrong, files []string, err error) {
	if len(statements) == 0 {
		return nil, nil, nil
	}

	all, unused, err := clientsOf(ctx, source, statements)
	if err != nil {
		return nil, nil, err
	}

	rules, err := policy.Stated(ctx, source)
	if err != nil {
		return nil, nil, err
	}

	for i := range all {
		c := &all[i]
		if !slices.Contains(files, c.File) {
			files = append(files, c.File)
		}

		ahead, err := c.bound.passed(c.Version)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %s: %w", at(c.File, c.Line), c.Module, err)
		}

		// One that is ahead has often no version to move to either, until it is lowered.
		if ahead {
			wrong = append(wrong, Wrong{File: c.File, Line: c.Line, Kind: Ahead, Message: c.isAhead()})

			continue
		}

		if allowed := rules.For(&c.Pin).AllowedVersions; allowed != "" && empty(allowed) {
			wrong = append(wrong, Wrong{File: policy.File, Kind: Empty, Message: fmt.Sprintf(
				"no version of %s in %s is within %q: a rule and the limit of its server %s, at %s, "+
					"have none in common", c.Module, c.File, allowed, c.server.Written, c.server.Version)})
		}
	}

	for _, name := range unused {
		wrong = append(wrong, Wrong{File: policy.File, Kind: Unused, Message: fmt.Sprintf(
			"the clients setting leaves out %s, which is none of the clients it names", name)})
	}

	return wrong, files, nil
}

// isAhead says that c is newer than its server allows, and what to do.
func (c *limited) isAhead() string {
	var b strings.Builder

	fmt.Fprintf(&b, "%s %s is ahead of its server %s, which %s has at %s: the newest it may be is "+
		"%s. ",
		c.Module, c.Version, c.server.Written, at(c.server.File, c.server.Line), c.server.Version,
		c.bound)

	if c.Indirect {
		fmt.Fprintf(&b, "Another requirement of %s brings it in: `go mod why -m %s` says which. "+
			"Lower that one, or move the server first", c.File, c.Module)
	} else {
		b.WriteString("Lower it, or move the server first")
	}

	return b.String()
}
