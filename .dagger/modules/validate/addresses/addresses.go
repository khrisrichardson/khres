// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package addresses finds the Go files that name a public host of packages or advisories
// outside the one that declares it, for the module's Hostnames check, from any tree.
package addresses

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
)

const (
	// RuleNamed is the rule of a file that names a host it may not.
	RuleNamed = "hostname-named-elsewhere"
	// RuleUnused is the rule of an exception for a file that no longer names the host.
	RuleUnused = "hostname-exception-unused"
)

// Declares is the file that declares the hosts.
const Declares = "modules/khrisrichardson/khres/pkg/pins/hosts/hosts.go"

// Inputs are the files Check reads: the Go files.
var Inputs = []string{"**/*.go"}

// Exception is a file that may name hosts by itself.
type Exception struct {
	File  string
	Hosts []string
}

// Exceptions are the files that may. The list only shrinks: Check fails on an entry whose
// file no longer names its host.
var Exceptions = []Exception{
	// Each of these is in a Go module that requires none of the library that declares the
	// hosts. The first is what go mod asks when its caller, which reads the update policy,
	// gives no other, the second serves where no registryUrls rule names another, and what
	// the third says can be kept in advisories.json.
	{
		File:  "modules/golang/go/cmd/golang/command.go",
		Hosts: []string{hosts.GoProxy, hosts.GoChecksumDatabase},
	},
	{File: "modules/rust-lang/cargo/pkg/crate/crate.go", Hosts: []string{hosts.CratesIndex}},
	{File: "modules/google/osv.dev/pkg/osv/osv.go", Hosts: []string{hosts.OSV}},
	// The transformers of apk and cargo setters read no update policy, and go with the
	// setters.
	{File: "modules/alpinelinux/apk-tools/api/v1alpha1/hosts.go", Hosts: []string{hosts.Wolfi}},
	{
		File:  "modules/alpinelinux/apk-tools/api/v1alpha1/repository.go",
		Hosts: []string{hosts.Wolfi},
	},
	{
		File:  "modules/alpinelinux/apk-tools/internal/provider/remote_lister.go",
		Hosts: []string{hosts.Wolfi},
	},
	{
		File:  "modules/alpinelinux/apk-tools/internal/transform/transform.go",
		Hosts: []string{hosts.Wolfi},
	},
	{
		File:  "modules/rust-lang/cargo/internal/transform/transform.go",
		Hosts: []string{hosts.CratesIndex},
	},
}

// Check is the check that no other Go file names one.
var Check = &checks.Check{
	Name:  "validate hostnames",
	Files: model.Files{Inputs: Inputs},
	Judge: func(ctx context.Context, place checks.Place) (*checks.Judgment, error) {
		return Judge(ctx, place.Tree)
	},
}

// Judge returns the judgment of each Go file of source that has a host's name in it: it finds
// each string that names one outside Declares and Exceptions, and each of Exceptions that
// names none. A comment may name any. It leaves out tests, whose servers stand in for the
// hosts, and what is generated.
func Judge(ctx context.Context, source tree.Tree) (*checks.Judgment, error) {
	files, err := holding(ctx, source)
	if err != nil {
		return nil, err
	}

	judgment := &checks.Judgment{Kind: outcome.KindFile}
	names := map[string][]string{}

	for _, file := range files {
		parsed, err := parse(ctx, source, file)
		if err != nil {
			return nil, err
		}

		if ast.IsGenerated(parsed) {
			continue
		}

		judgment.Examined = append(judgment.Examined, file)
		names[file] = named(parsed)

		for _, host := range names[file] {
			if !mayName(file, host) {
				judgment.Found = append(judgment.Found, checks.Finding{
					URI: file, Rule: RuleNamed,
					Message: fmt.Sprintf("%s is named here, so a workspace that names another host "+
						"may be passed over: use the constant of %s, and read what the workspace "+
						"says first", host, Declares),
				})
			}
		}
	}

	judgment.Found = append(judgment.Found, unused(names)...)

	return judgment, nil
}

// holding returns the Go files of source, but for tests, with the name of a host in them.
func holding(ctx context.Context, source tree.Tree) ([]string, error) {
	quoted := hosts.All()
	for i, host := range quoted {
		quoted[i] = regexp.QuoteMeta(host)
	}

	matches, err := source.Search(ctx, "(?i)"+strings.Join(quoted, "|"), Inputs)
	if err != nil {
		return nil, fmt.Errorf("find what names a host: %w", err)
	}

	var files []string

	for _, match := range matches {
		if !strings.HasSuffix(match.File, "_test.go") {
			files = append(files, match.File)
		}
	}

	slices.Sort(files)

	return slices.Compact(files), nil
}

// parse returns the syntax of the Go file at file in source.
func parse(ctx context.Context, source tree.Tree, file string) (*ast.File, error) {
	contents, err := source.Contents(ctx, file)
	if err != nil {
		return nil, err
	}

	parsed, err := parser.ParseFile(token.NewFileSet(), file, contents, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}

	return parsed, nil
}

// named returns the hosts that the strings of file name.
func named(file *ast.File) []string {
	var text strings.Builder

	for node := range ast.Preorder(file) {
		literal, ok := node.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			continue
		}

		// The parser took it, so it can be unquoted.
		if value, err := strconv.Unquote(literal.Value); err == nil {
			text.WriteString(strings.ToLower(value) + "\n")
		}
	}

	return slices.DeleteFunc(hosts.All(), func(host string) bool {
		return !strings.Contains(text.String(), host)
	})
}

// mayName reports whether file may name host.
func mayName(file, host string) bool {
	return file == Declares || slices.ContainsFunc(Exceptions, func(e Exception) bool {
		return e.File == file && slices.Contains(e.Hosts, host)
	})
}

// unused returns a finding for each host of Exceptions that its file does not name, by names,
// the hosts each file does.
func unused(names map[string][]string) []checks.Finding {
	var found []checks.Finding

	for _, exception := range Exceptions {
		for _, host := range exception.Hosts {
			if !slices.Contains(names[exception.File], host) {
				found = append(found, checks.Finding{
					URI: exception.File, Rule: RuleUnused,
					Message: "it no longer names " + host + ": remove that from the exceptions of " +
						"validate/hostnames",
				})
			}
		}
	}

	return found
}
