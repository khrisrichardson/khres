// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/git/git/internal/provider"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// dateTagRe matches a date-versioned release tag, YYYY_MM_DD with an optional .<short-hash>
// suffix, as passt publishes, e.g. "2026_06_11.a9c61ff".
var dateTagRe = regexp.MustCompile(`^(\d{4})_(\d{2})_(\d{2})(?:\.[0-9a-f]+)?$`)

// letterPrefixRe matches a run of lowercase letters at the start of a tag, as in "go1.22.3".
var letterPrefixRe = regexp.MustCompile(`^[a-z]+`)

// versionRe matches what a tag name must carry to count as a version: at least major.minor,
// with an optional "v", patch, pre-release and build metadata. semver.NewVersion alone is too
// lenient, reading "09" as 9.0.0 and "12-22" as 12.0.0-22, as in Go's "weekly.2011-12-22".
var versionRe = regexp.MustCompile(
	`^v?(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:\.(?:0|[1-9]\d*))?(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

// parseVersion parses s as a version a tag name carries, or returns nil.
func parseVersion(s string) *semver.Version {
	if !versionRe.MatchString(s) {
		return nil
	}

	sv, err := semver.NewVersion(s)
	if err != nil {
		return nil
	}

	return sv
}

// dateTagVersion returns the SemVer-ordered version of a date tag: "2026_06_11.a9c61ff" is
// 2026.6.11. It returns nil for any other tag, or for a month or day out of range.
func dateTagVersion(tag string) *semver.Version {
	m := dateTagRe.FindStringSubmatch(tag)
	if m == nil {
		return nil
	}

	y, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])

	d, _ := strconv.Atoi(m[3])
	if mo < 1 || mo > 12 || d < 1 || d > 31 {
		return nil
	}

	sv, err := semver.NewVersion(fmt.Sprintf("%d.%d.%d", y, mo, d))
	if err != nil {
		return nil
	}

	return sv
}

// prefixedTagVersion returns the version a tag carries after a non-SemVer prefix, with the
// version as written: after a '-', '/' or '@' ("helm-chart-4.12.0" is 4.12.0,
// "router@0.321.2" is 0.321.2), or after a run of lowercase letters ("go1.22.3" is 1.22.3).
// The prefix has no digits and the version has at least major.minor, so dates and weekly
// snapshots such as "weekly.2010-12-15.1" are not read as versions. It returns "" and nil
// when the tag carries none.
func prefixedTagVersion(tag string) (string, *semver.Version) {
	for i := 1; i < len(tag); i++ {
		if prev := tag[i-1]; prev != '-' && prev != '/' && prev != '@' {
			continue
		}
		// A prefix is a name: one with digits, as in "weekly.2010-12-15.1", is itself
		// part of a version or a date, so nothing after it is read as the version.
		if strings.ContainsAny(tag[:i], "0123456789") {
			break
		}

		rest := tag[i:]
		if sv := parseVersion(rest); sv != nil {
			return rest, sv
		}
	}

	if loc := letterPrefixRe.FindStringIndex(tag); len(loc) == 2 && loc[1] < len(tag) {
		rest := tag[loc[1]:]
		if sv := parseVersion(rest); sv != nil && rest[0] != 'v' {
			return rest, sv
		}
	}

	return "", nil
}

// taggedVersion is a candidate whose version was read out of its tag name.
type taggedVersion struct {
	value string
	sv    *semver.Version
	data  *provider.GitMetadata
}

// versionsInTagNames returns the candidates whose tag names carry a version, newest first. A
// dated tag keeps its name as its value, since that name is the tag to check out; a prefixed
// tag's value is the bare version.
func versionsInTagNames(candidates []*provider.GitMetadata) []taggedVersion {
	var out []taggedVersion

	for _, m := range candidates {
		name := m.Ref.Name().Short()
		if sv := dateTagVersion(name); sv != nil {
			out = append(out, taggedVersion{value: name, sv: sv, data: m})

			continue
		}

		if v, sv := prefixedTagVersion(name); sv != nil {
			out = append(out, taggedVersion{value: v, sv: sv, data: m})
		}
	}

	slices.SortStableFunc(out, func(a, b taggedVersion) int { return b.sv.Compare(a.sv) })

	return out
}

// usesDefaultSemVer reports whether t has the default filter and a SemVer policy without a
// template: the only configuration the tag-name fallback stands in for. An explicit filter
// says which tags count, so the fallback never looks past it.
func usesDefaultSemVer(t *v1alpha1.Transformer) bool {
	f, p := t.Spec.Filter, t.Spec.Policy
	defaultFilter := f != nil && f.Equals == nil && f.RegExp != nil &&
		f.RegExp.Expr == version.SemVerExpr

	return defaultFilter && p != nil && p.SemVer != nil && p.SemVer.Template == ""
}

// resolveFromTagNames resolves the newest version read out of a tag name that satisfies the
// SemVer constraints, falling back to the newest pre-release under "*", as the SemVer policy
// does. It returns nil when no tag carries a version or none satisfies the constraints.
func resolveFromTagNames(
	candidates []*provider.GitMetadata, constraints string,
) (resolved, latest *version.Version[*provider.GitMetadata], err error) {
	tagged := versionsInTagNames(candidates)
	if len(tagged) == 0 {
		return nil, nil, nil
	}

	constraints = cmp.Or(constraints, "*")

	c, err := semver.NewConstraint(constraints)
	if err != nil {
		return nil, nil, fmt.Errorf("constraints %q: %w", constraints, err)
	}

	i := slices.IndexFunc(tagged, func(t taggedVersion) bool { return c.Check(t.sv) })
	if i < 0 && constraints == "*" {
		i = 0 // the newest version, pre-release or not
	}

	if i < 0 {
		return nil, nil, nil
	}

	asVersion := func(t taggedVersion) *version.Version[*provider.GitMetadata] {
		return &version.Version[*provider.GitMetadata]{Value: t.value, SemVer: t.sv, Data: t.data}
	}

	return asVersion(tagged[i]), asVersion(tagged[0]), nil
}
