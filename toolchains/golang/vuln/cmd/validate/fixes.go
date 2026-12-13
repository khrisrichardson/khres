// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/toolchains/golang/vuln/pkg/vulnjson"

	"dagger/vuln-validate/internal/dagger"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
)

// Fix is a vulnerability a binary reaches that a tagged release fixes: its ID,
// as Vulnerability, and the module and version that fix it. One in Go's standard library names
// the module stdlib and a Go release, such as v1.27.5.
type Fix struct {
	Vulnerability string
	Module        string
	Version       string
}

// Fixes returns the vulnerabilities binary, a Go executable, reaches that a
// tagged release fixes, each with the module and version that fix it, as
// Binaries reads a pinned binary: from its symbol table, with govulncheck. A
// binary built with that version of each module, and of Go, reaches none of
// them.
func (*VulnValidate) Fixes(ctx context.Context, binary *dagger.File) ([]Fix, error) {
	out, err := govulncheck.New().Ctr().
		WithMountedFile("/target/bin", binary).
		WithExec([]string{"sh", "-c", "govulncheck -mode binary -format json /target/bin"}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("scan: %w", err)
	}

	return fixesIn(strings.NewReader(out))
}

// fixesIn returns the fixes of the reached, tagged findings in govulncheck's
// JSON stream: one per vulnerability and module, at the highest version any of
// its findings names, sorted by ID, then module.
func fixesIn(stream io.Reader) ([]Fix, error) {
	found, err := vulnjson.Findings(stream)
	if err != nil {
		return nil, err
	}

	var fixes []Fix

	for i := range found {
		f := &found[i]
		if !f.Reached() || !f.Tagged() {
			continue
		}

		fix := Fix{Vulnerability: f.OSV, Module: f.Trace[0].Module, Version: f.FixedVersion}

		j := slices.IndexFunc(fixes, func(o Fix) bool {
			return o.Vulnerability == fix.Vulnerability && o.Module == fix.Module
		})
		switch {
		case j < 0:
			fixes = append(fixes, fix)
		case semver.Compare(fix.Version, fixes[j].Version) > 0:
			fixes[j].Version = fix.Version
		}
	}

	slices.SortFunc(fixes, func(a, b Fix) int {
		return strings.Compare(a.Vulnerability+" "+a.Module, b.Vulnerability+" "+b.Module)
	})

	return fixes, nil
}
