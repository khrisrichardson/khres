// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package module

import (
	"fmt"
	"strings"

	"golang.org/x/mod/modfile"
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
			return maskRequires(contents)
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
			return maskHeld(contents)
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

// maskRequires masks the version of each requirement of a go.mod not marked
// // indirect.
func maskRequires(contents string) (declaration.Masked, error) {
	f, err := modfile.Parse(goModFile, []byte(contents), nil)
	if err != nil {
		return declaration.Masked{}, fmt.Errorf("read the requirements: %w", err)
	}

	var held []versioned

	for _, r := range f.Require {
		if !r.Indirect {
			held = append(held, versioned{r.Mod.Path, r.Mod.Version, r.Syntax})
		}
	}

	return maskVersions(contents, held), nil
}

// maskHeld masks the version of each replace of a go.mod that replaces every
// version of a module by one of its own.
func maskHeld(contents string) (declaration.Masked, error) {
	f, err := modfile.Parse(goModFile, []byte(contents), nil)
	if err != nil {
		return declaration.Masked{}, fmt.Errorf("read the replaces: %w", err)
	}

	var held []versioned

	for _, r := range f.Replace {
		if r.Old.Version == "" && r.New.Version != "" && r.Old.Path == r.New.Path {
			held = append(held, versioned{r.New.Path, r.New.Version, r.Syntax})
		}
	}

	return maskVersions(contents, held), nil
}

// A versioned is a module at a version, and the line of a go.mod that ends in it.
type versioned struct {
	path, version string
	line          *modfile.Line
}

// maskVersions masks each of held in contents, the go.mod they are read from in
// their order: its line up to the end of its version becomes its path, so how the
// version is written is no change, and a comment after it stays.
func maskVersions(contents string, held []versioned) declaration.Masked {
	var (
		b      strings.Builder
		masked declaration.Masked
	)

	last := 0

	for _, v := range held {
		from, to := VersionAt(contents, v.line)
		masked.Values = append(masked.Values, declaration.Value{Name: v.path, Content: v.version})
		masked.Ranges = append(masked.Ranges, declaration.Range{Name: v.path, From: from, To: to})

		start := strings.LastIndexByte(contents[:v.line.Start.Byte], '\n') + 1
		b.WriteString(contents[last:start] + declaration.Owned + " " + v.path)

		last = v.line.End.Byte
	}

	b.WriteString(contents[last:])

	masked.Text = b.String()

	return masked
}

// VersionAt returns where in contents, a go.mod, the version is that line, a
// requirement or a replace read from it, ends in: from the byte from up to the
// byte to, without the quotes it may have.
func VersionAt(contents string, line *modfile.Line) (from, to int) {
	const quotes = "\"`"

	text := strings.TrimRight(contents[:line.End.Byte], quotes)

	return strings.LastIndexAny(text, " \t"+quotes) + 1, len(text)
}
