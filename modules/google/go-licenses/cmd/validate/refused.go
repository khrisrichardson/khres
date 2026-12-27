// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// The rules a refused library breaks.
const (
	// missingRule is broken by a library whose license file is missing or unknown.
	missingRule = "license-missing"
	// refusedRule is broken by a library whose license is not allowed.
	refusedRule = "license-not-allowed"
)

// The lines go-licenses check prints for a library, the only form it reports in:
// https://github.com/google/go-licenses/blob/v2.0.1/check.go.
var (
	licensed   = regexp.MustCompile(`^Not allowed license '(.+)' found for library '(.+)'\.$`)
	unlicensed = regexp.MustCompile(`^Did not find license for library '(.+)'\.$`)
)

// library is a library go-licenses names, and one license of it, or none.
type library struct {
	name, license string
}

// libraries returns each library stderr, what go-licenses check printed, names, once
// for each license it has.
func libraries(stderr string) []library {
	var out []library

	for line := range strings.Lines(stderr) {
		line = strings.TrimSpace(line)

		if found := licensed.FindStringSubmatch(line); found != nil {
			out = append(out, library{name: found[2], license: found[1]})
		} else if found := unlicensed.FindStringSubmatch(line); found != nil {
			out = append(out, library{name: found[1]})
		}
	}

	return out
}

// named returns the libraries stderr names, what one run of go-licenses check told to
// allow no license printed before it exited with code. It fails when it could not have
// named every library of dependencies, the modules the checked one builds with.
// go-licenses exits 1 when it names a library, and when it fails.
func named(code int, stderr string, dependencies []string) ([]library, error) {
	found := libraries(stderr)

	if code > 1 || (code == 1) != (len(found) > 0) {
		return nil, fmt.Errorf("go-licenses exited %d and named %d libraries: %s",
			code, len(found), strings.TrimSpace(stderr))
	}

	if unread := unnamed(dependencies, found); len(unread) > 0 {
		return nil, fmt.Errorf("go-licenses named no library of %s", strings.Join(unread, ", "))
	}

	return found, nil
}

// judge fills run with the libraries found, and a result for each that is refused.
func (m *GoModule) judge(run *sarif.Run, found []library) {
	run.Results = []*sarif.Result{}

	outcome.Given(run, outcome.KindFile, m.goMod())

	for _, l := range found {
		outcome.Reported(run, outcome.KindGoPackage, l.name)

		switch {
		case l.license == "":
			run.AddResult(m.refusal(missingRule, l.name+" has no license the check knows"))
		case !slices.Contains(m.Allowed, l.license):
			run.AddResult(m.refusal(refusedRule,
				fmt.Sprintf("%s is under %s, which is not allowed", l.name, l.license)))
		}
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// refusal returns the result that the module's go.mod brings in a library that breaks
// rule, as message says.
func (m *GoModule) refusal(rule, message string) *sarif.Result {
	return sarif.NewRuleResult(rule).
		WithMessage(sarif.NewTextMessage(message)).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
			sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(m.goMod())))})
}

// unnamed returns each of modules that none of found is a library of.
func unnamed(modules []string, found []library) []string {
	return slices.DeleteFunc(slices.Clone(modules), func(module string) bool {
		return slices.ContainsFunc(found, func(l library) bool {
			return moduleOf(l.name, []string{module}) != ""
		})
	})
}

// moduleOf returns the one of modules the library named name is of, or "" for none. A
// library is named by what the import paths of its packages share, so by its module's
// path or one below it. A module may lie below another, so the longest path is it.
func moduleOf(name string, modules []string) string {
	var of string

	for _, module := range modules {
		if (name == module || strings.HasPrefix(name, module+"/")) && len(module) > len(of) {
			of = module
		}
	}

	return of
}

// goMod returns the path of the module's go.mod, relative to the workspace.
func (m *GoModule) goMod() string {
	return strings.TrimPrefix(m.Path+"/go.mod", "./")
}
