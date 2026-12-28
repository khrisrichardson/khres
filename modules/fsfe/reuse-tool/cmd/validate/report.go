// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

const (
	// notCompliant is the status reuse exits with when it refuses something. Any other
	// but 0 is a run that failed.
	notCompliant = 1
	// texts is the directory reuse reads the texts of licenses from.
	texts = "LICENSES"
)

// lintReport is reuse's JSON report, as reuse lint --json prints it.
type lintReport struct {
	Files        []file       `json:"files"`
	NonCompliant nonCompliant `json:"non_compliant"`
	Summary      *struct {
		Compliant bool `json:"compliant"`
	} `json:"summary"`
}

// file is a file reuse read, by its path in the workspace, with each license it names.
type file struct {
	Path     string `json:"path"`
	Licenses []struct {
		Name  string `json:"value"`
		Valid bool   `json:"is_valid"`
	} `json:"spdx_expressions"`
}

// nonCompliant is what reuse refuses, by why: files by their path in its container, and
// licenses by their SPDX identifier.
type nonCompliant struct {
	MissingCopyright         []string `json:"missing_copyright_info"`
	MissingLicensing         []string `json:"missing_licensing_info"`
	ReadErrors               []string `json:"read_errors"`
	BadLicenses              []string `json:"bad_licenses"`
	DeprecatedLicenses       []string `json:"deprecated_licenses"`
	LicensesWithoutExtension []string `json:"licenses_without_extension"`
	MissingLicenses          []string `json:"missing_licenses"`
	UnusedLicenses           []string `json:"unused_licenses"`
}

// judge fills run from one reuse run, which exited with code and printed report, as
// JSON, and stderr, and returns why it could not run, if it could not.
func judge(run *sarif.Run, code int, report, stderr string) error {
	invocation := run.Invocations[0].WithExitCode(code)

	read, err := parse(code, report, stderr)
	if err != nil {
		return err
	}

	names := make([]string, len(read.Files))
	for i, f := range read.Files {
		names[i] = f.Path
	}

	refused, err := read.NonCompliant.results(names)
	if err != nil {
		return err
	}

	refused = append(refused, invalid(read.Files)...)

	// The status, the summary and the lists each say whether something was refused. One
	// that disagrees is a kind of problem this check does not know.
	if clean := code == 0; clean != read.Summary.Compliant || clean != (len(refused) == 0) {
		return fmt.Errorf("reuse exited %d with %d problems, and its summary says compliant is %t",
			code, len(refused), read.Summary.Compliant)
	}

	outcome.Reported(run, outcome.KindFile, names...)

	run.Results = refused

	invocation.WithExecutionSuccessful(true)

	return nil
}

// parse returns report, which reuse printed as JSON, with stderr, before it exited with
// code.
func parse(code int, report, stderr string) (*lintReport, error) {
	stderr = strings.TrimSpace(stderr)

	if code != 0 && code != notCompliant {
		return nil, fmt.Errorf("reuse exited %d: %s", code, stderr)
	}

	var read lintReport
	if err := json.Unmarshal([]byte(report), &read); err != nil {
		return nil, fmt.Errorf("read reuse's JSON: %w: %s", err, stderr)
	}

	if read.Summary == nil {
		return nil, errors.New("reuse's JSON has no summary")
	}

	return &read, nil
}

// results returns what reuse refuses as results of a receipt: each at its file, one of
// files, or, for a license, at its text.
func (n *nonCompliant) results(files []string) ([]*sarif.Result, error) {
	out := []*sarif.Result{}

	for _, p := range []struct {
		rule, message string
		paths         []string
	}{
		{"missing-copyright", "the file does not say who holds its copyright", n.MissingCopyright},
		{"missing-license", "the file does not say its license as SPDX does", n.MissingLicensing},
		{"read-error", "reuse could not read the file", n.ReadErrors},
	} {
		for _, at := range p.paths {
			name, err := relative(at, files)
			if err != nil {
				return nil, err
			}

			out = append(out, result(p.rule, p.message, name))
		}
	}

	for _, p := range []struct {
		rule, message string
		licenses      []string
	}{
		{"bad-license", "%s is not an SPDX license identifier, nor a LicenseRef- name", n.BadLicenses},
		{"deprecated-license", "SPDX deprecates the identifier %s", n.DeprecatedLicenses},
		{"no-extension", "the text of %s has no .txt extension", n.LicensesWithoutExtension},
		{"no-text", "a file names %s, whose text is not here", n.MissingLicenses},
		{"unused-license", "no file names %s, whose text is here", n.UnusedLicenses},
	} {
		for _, license := range p.licenses {
			out = append(out, result(p.rule, fmt.Sprintf(p.message, license), texts))
		}
	}

	return out, nil
}

// invalid returns, as results of a receipt, each license of files that is not an SPDX
// expression. reuse refuses one, but its report says so only beside the license.
func invalid(files []file) []*sarif.Result {
	var out []*sarif.Result

	for _, f := range files {
		for _, license := range f.Licenses {
			if !license.Valid {
				out = append(out, result("invalid-license",
					fmt.Sprintf("%q is not an SPDX license expression", license.Name), f.Path))
			}
		}
	}

	return out
}

// relative returns the one of files, relative to the workspace, that at, a path in
// reuse's container, is.
func relative(at string, files []string) (string, error) {
	for name := strings.TrimPrefix(path.Clean(at), "/"); ; {
		if slices.Contains(files, name) {
			return name, nil
		}

		_, below, found := strings.Cut(name, "/")
		if !found {
			return "", fmt.Errorf("reuse refuses %s, which is none of the files it names", at)
		}

		name = below
	}
}

// result returns a result of a receipt under rule, saying message of the file at.
func result(rule, message, at string) *sarif.Result {
	return sarif.NewRuleResult(rule).
		WithMessage(sarif.NewTextMessage(message)).
		WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
			sarif.NewPhysicalLocation().
				WithArtifactLocation(sarif.NewSimpleArtifactLocation(at)))})
}
