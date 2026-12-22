// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"context"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// BuiltElsewhere stands, among the patterns a Files reads, for the
// kustomizations a tool other than kustomize alone builds, whose documents
// kustomize cannot build by itself: what lies at or under a directory that
// kustomize-validate's setting in dagger.toml names. A tree with no
// dagger.toml names none, as kustomize-validate's own source of its roots,
// which has the setting as its argument.
const BuiltElsewhere = "kustomize:built-elsewhere"

// BuiltElsewhereSetting is kustomize-validate's setting, and its constructor's
// argument, that names those directories.
const BuiltElsewhereSetting = "builtElsewhere"

// validateSource matches the source of a kustomize-validate dagger.toml
// records, by the end of its path, wherever it is and whatever pins it.
var validateSource = regexp.MustCompile(`(^|[/:])kubernetes-sigs/kustomize/cmd/validate/?(@.*)?$`)

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{
		StandsIn: BuiltElsewhere,
		From:     []string{model.Config},
		Find:     builtElsewhere,
		Optional: true,
	})
}

// ValidateModules returns the names the dagger.toml text in contents records
// kustomize-validate by, sorted. A workspace names a module as it likes, so its
// source tells it: a directory of the workspace, or a pinned address.
func ValidateModules(contents string) ([]string, error) {
	sources, err := daggertoml.Modules(contents)
	if err != nil {
		return nil, err
	}

	elsewhere, err := daggertoml.Elsewhere(contents)
	if err != nil {
		return nil, err
	}

	maps.Copy(sources, elsewhere)
	maps.DeleteFunc(sources, func(_, source string) bool {
		return !validateSource.MatchString(source)
	})

	return slices.Sorted(maps.Keys(sources)), nil
}

// builtElsewhere returns the patterns of what lies at or under each directory
// the setting of a kustomize-validate that source's dagger.toml records names.
func builtElsewhere(ctx context.Context, source tree.Tree) ([]string, error) {
	ok, err := source.Exists(ctx, model.Config)
	if err != nil || !ok {
		return nil, err
	}

	contents, err := source.Contents(ctx, model.Config)
	if err != nil {
		return nil, err
	}

	names, err := ValidateModules(contents)
	if err != nil {
		return nil, err
	}

	var out []string

	for _, name := range names {
		directories, err := daggertoml.ListSetting(contents, name, BuiltElsewhereSetting)
		if err != nil {
			return nil, err
		}

		for _, d := range directories {
			out = append(out, under(d)...)
		}
	}

	slices.Sort(out)

	return slices.Compact(out), nil
}

// literally escapes each character of a path that a pattern reads as more than
// itself, the ! that begins an exclusion among them.
var literally = strings.NewReplacer(
	`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`, `]`, `\]`, `!`, `\!`,
)

// under returns the patterns of what lies at or under directory, which names
// one directory, so any glob character in it stands for itself.
func under(directory string) []string {
	directory = literally.Replace(path.Clean(directory))

	return []string{directory, directory + "/**"}
}

// LeftOut is the root kustomizations at or under Directory, which a tool other
// than kustomize builds, sorted.
type LeftOut struct {
	Directory string
	Roots     []string
}

// String returns l on one line, for a log. Paths are quoted, so one that holds
// a newline can't start a line of its own.
func (l LeftOut) String() string {
	return fmt.Sprintf("built elsewhere: left out %q, under %q", l.Roots, l.Directory)
}

// LeaveOut returns, for each of directories, the root kustomizations of source
// it leaves out: those at or under it, whatever dagger.toml says. It refuses a
// directory that leaves out none, which names nothing another tool builds: a
// mistyped one, or one whose kustomizations have moved.
func LeaveOut(ctx context.Context, source tree.Tree, directories []string) ([]LeftOut, error) {
	if len(directories) == 0 {
		return nil, nil
	}

	found, err := roots(ctx, source)
	if err != nil {
		return nil, err
	}

	out := make([]LeftOut, 0, len(directories))

	for _, d := range directories {
		l := LeftOut{Directory: d}

		for _, root := range slices.Sorted(maps.Keys(found)) {
			in, err := tree.AtOrUnder(root, under(d))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", d, err)
			}

			if in {
				l.Roots = append(l.Roots, root)
			}
		}

		if len(l.Roots) == 0 {
			return nil, fmt.Errorf("%s names %q, which holds no root kustomization: "+
				"remove it, or name where they are now", BuiltElsewhereSetting, d)
		}

		out = append(out, l)
	}

	return out, nil
}

// Kept returns those of roots that none of left leaves out, in order.
func Kept(roots []string, left []LeftOut) []string {
	return slices.DeleteFunc(slices.Clone(roots), func(root string) bool {
		return slices.ContainsFunc(left, func(l LeftOut) bool {
			return slices.Contains(l.Roots, root)
		})
	})
}
