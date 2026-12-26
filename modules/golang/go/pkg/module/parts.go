// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
)

//nolint:gochecknoinits // an owner registers its parts in init, as a database/sql driver does
func init() {
	declaration.RegisterPart(GoRequires)
	declaration.RegisterPart(GoReplaces)
	declaration.RegisterPart(Tidy)
	declaration.RegisterPart(WorkspaceReplaces)
}

// The kinds of part of a go.mod a generator may own, one for each constructor
// below; WorkspaceReplaces is the fourth.
var (
	goRequires = &declaration.PartKind{
		Name: "GoRequires",
		Mask: func(contents string, _ []string) (declaration.Masked, error) {
			return maskGoLines(contents, "require", directRequire)
		},
		Owns: "requirement",
		Keeps: func(was, is []declaration.Value, _ bool) bool {
			return declaration.KeepsEachValue(was, is)
		},
		Order: orderVersions,
	}
	goReplaces = &declaration.PartKind{
		Name: "GoReplaces",
		Mask: func(contents string, _ []string) (declaration.Masked, error) {
			return maskGoLines(contents, "replace", heldReplace)
		},
		Owns: "replace",
	}
	tidy = &declaration.PartKind{Name: "Tidy", Normalizes: true}
)

// GoRequires is the versions of a go.mod's direct requirements: those not
// marked // indirect. Which requirements a module has follows from what its
// packages import, which Tidy derives, so tidying may add one or drop one,
// but not move the version of one it keeps. Its versions are ordered as
// semantic versions, so a floor may raise one.
func GoRequires() declaration.Part {
	return goRequires.Part()
}

// GoReplaces is a go.mod's held versions: each replace of a module by itself at
// a version, which holds it there.
func GoReplaces() declaration.Part {
	return goReplaces.Part()
}

// Tidy is all of a go.mod and go.sum that go mod tidy derives from the rest:
// indirect requirements and checksums. It is a normalizer's claim, as
// declaration.Layout is, so every generator that tidies a module may hold it.
func Tidy() declaration.Part {
	return tidy.Part()
}

// orderVersions orders two versions of the module path in semantic version
// order, as go get does. It fails on one that is not a semantic version.
func orderVersions(path, a, b string) (int, error) {
	for _, v := range []string{a, b} {
		if !semver.IsValid(v) {
			return 0, fmt.Errorf("%s requires %s, which is no semantic version", path, v)
		}
	}

	return semver.Compare(a, b), nil
}

// directRequire matches a requirement not marked // indirect: its path and its
// version.
var directRequire = regexp.MustCompile(`^(\S+) (v\S+)$`)

// heldReplace matches a replace of a module by itself at a version: its path
// and the version.
var heldReplace = regexp.MustCompile(`^(\S+) => (\S+) (v\S+)$`)

// maskGoLines masks the entries of a go.mod's directive, require or replace,
// that entry matches, whether in a block or on the directive's line, each as
// its path and its version.
func maskGoLines(contents, directive string, entry *regexp.Regexp) (declaration.Masked, error) {
	var (
		b      strings.Builder
		masked declaration.Masked
	)

	inBlock, at := false, 0

	for line := range strings.Lines(contents) {
		text := strings.TrimSpace(line)
		switch {
		case text == directive+" (":
			inBlock = true
		case inBlock && text == ")":
			inBlock = false
		case inBlock || strings.HasPrefix(text, directive+" "):
			text = strings.TrimSpace(strings.TrimPrefix(text, directive+" "))

			m := entry.FindStringSubmatch(text)
			if len(m) < 2 || (len(m) == 4 && m[1] != m[2]) {
				break
			}

			version := m[len(m)-1]
			from := at + strings.LastIndex(line, version)
			masked.Values = append(masked.Values, declaration.Value{Name: m[1], Content: version})
			masked.Ranges = append(masked.Ranges, declaration.Range{
				Name: m[1], From: from, To: from + len(version),
			})

			b.WriteString(declaration.Owned + " " + m[1] + "\n")

			at += len(line)

			continue
		}

		b.WriteString(line)

		at += len(line)
	}

	masked.Text = b.String()

	return masked, nil
}
