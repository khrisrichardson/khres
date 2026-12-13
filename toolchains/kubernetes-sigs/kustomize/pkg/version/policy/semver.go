// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/Masterminds/semver/v3"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// SemVer is a Selector that picks the highest version satisfying a semantic version constraint.
// T is the protocol-specific carrier (e.g., *plumbing.Reference).
type SemVer[T any] struct {
	*version.SemVer

	// NameFn returns the name of a candidate.
	NameFn func(T) string
}

// anyVersion is the constraint that admits every release; when no release meets
// it, Apply falls back to the highest pre-release.
const anyVersion = "*"

// anyPreRelease admits every version, pre-releases included.
const anyPreRelease = ">=0.0.0-0"

// Apply returns the highest candidate satisfying the constraints as the winner and the highest
// candidate overall as latest. With the "*" constraint and no release, the highest pre-release
// wins. The winner is nil if none satisfies; unparsable names are skipped. The result does not
// depend on the order of candidates.
func (s *SemVer[T]) Apply(
	candidates []T, re *regexp.Regexp,
) (selected, newest *version.Version[T], err error) {
	constraints, err := semver.NewConstraint(s.Constraints)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid semver constraint %q: %w", s.Constraints, err)
	}

	ranked := s.rank(candidates, re)
	if len(ranked) == 0 {
		return nil, nil, nil
	}

	for _, v := range ranked {
		if constraints.Check(v.SemVer) {
			return v, ranked[0], nil
		}
	}

	if s.Constraints == anyVersion {
		preRelease, _ := semver.NewConstraint(anyPreRelease)
		for _, v := range ranked {
			if preRelease.Check(v.SemVer) {
				return v, ranked[0], nil
			}
		}
	}

	// No match is not an error: the winner is nil so the engine skips.
	return nil, ranked[0], nil
}

// rank parses the candidates' names as semantic versions, skipping those that do not
// parse, and orders them highest first. Equal versions, such as the line alias "6.65" and
// the release "6.65.0", go to the name with more version components, then to the greater
// name, so the order is total.
func (s *SemVer[T]) rank(candidates []T, re *regexp.Regexp) []*version.Version[T] {
	ranked := make([]*version.Version[T], 0, len(candidates))
	for _, c := range candidates {
		name := s.NameFn(c)
		// Strip a leading "v" or "go" so "v5.8.1" and "go1.22.1" parse.
		clean := strings.TrimPrefix(strings.TrimLeft(FormatVersion(name, re, s.Template), "v"), "go")

		v, err := semver.NewVersion(clean)
		if err != nil {
			continue
		}

		ranked = append(ranked, &version.Version[T]{Value: name, SemVer: v, Data: c})
	}

	slices.SortStableFunc(ranked, func(a, b *version.Version[T]) int {
		if c := b.SemVer.Compare(a.SemVer); c != 0 {
			return c
		}

		if c := cmp.Compare(components(b.Value), components(a.Value)); c != 0 {
			return c
		}

		return strings.Compare(b.Value, a.Value)
	})

	return ranked
}

// components counts the dot-separated numbers a name's version starts with: 3 for
// "v1.20.2-alpine", 2 for "6.65", 1 for "26-jdk".
func components(name string) int {
	n := 0

	for part := range strings.SplitSeq(strings.TrimPrefix(name, "v"), ".") {
		digits := 0
		for digits < len(part) && part[digits] >= '0' && part[digits] <= '9' {
			digits++
		}

		if digits == 0 {
			break
		}

		n++

		if digits < len(part) {
			break
		}
	}

	return n
}

// FormatVersion builds a semantic version string from the named capture groups of re matched
// against val, by executing templateStr as a text/template over the groups, or as
// major.minor.patch-prerelease+buildmetadata when templateStr is empty.
// It returns val unchanged when re is nil or does not match, or the template names a group re
// does not have.
func FormatVersion(val string, re *regexp.Regexp, templateStr string) string {
	if re == nil {
		return val
	}

	matches := re.FindStringSubmatch(val)
	if len(matches) <= 1 {
		return val
	}

	groupMap := make(map[string]string)

	for i, name := range re.SubexpNames() {
		if i > 0 && name != "" {
			groupMap[name] = matches[i]
		}
	}

	if templateStr != "" {
		tmpl, err := template.New("semver").Option("missingkey=error").Parse(templateStr)
		if err != nil {
			return val
		}

		var b strings.Builder
		if err := tmpl.Execute(&b, groupMap); err != nil {
			return val
		}

		return b.String()
	}

	return reconstructDefault(groupMap, val)
}

func reconstructDefault(groups map[string]string, original string) string {
	var result string

	if val, ok := groups["major"]; ok && val != "" {
		result = val
	}

	if val, ok := groups["minor"]; ok && val != "" {
		result += "." + val
	}

	if val, ok := groups["patch"]; ok && val != "" {
		result += "." + val
	}

	if val, ok := groups["prerelease"]; ok && val != "" {
		result += "-" + val
	}

	if val, ok := groups["buildmetadata"]; ok && val != "" {
		result += "+" + val
	}

	if result == "" {
		return original
	}

	return result
}
