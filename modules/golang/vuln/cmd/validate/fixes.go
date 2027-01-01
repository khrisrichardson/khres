// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"
	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vulnjson"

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
//
// It runs once a session, since the vulnerability database changes with no
// change here.
// +cache="session"
func (v *VulnValidate) Fixes(ctx context.Context, binary *dagger.File) ([]Fix, error) {
	out, err := v.scanBinary(ctx, binary)
	if err != nil {
		return nil, err
	}

	return fixesIn(strings.NewReader(out))
}

// Unfixed returns the IDs of the vulnerabilities binary, a Go executable,
// reaches that no tagged release fixes, sorted: those Fixes leaves out.
//
// It runs once a session, as Fixes does.
// +cache="session"
func (v *VulnValidate) Unfixed(ctx context.Context, binary *dagger.File) ([]string, error) {
	out, err := v.scanBinary(ctx, binary)
	if err != nil {
		return nil, err
	}

	return unfixedIn(strings.NewReader(out))
}

// scanBinary returns the JSON stream govulncheck writes of binary.
func (v *VulnValidate) scanBinary(ctx context.Context, binary *dagger.File) (string, error) {
	ctr, database, err := withDatabase(ctx, govulncheck.New().Ctr(), v.Database, time.Now())
	if err != nil {
		return "", err
	}

	out, err := ctr.
		WithMountedFile("/target/bin", binary).
		WithExec(append(database, "-mode", "binary", "-format", "json", "/target/bin"),
			core.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
	if err != nil {
		return "", fmt.Errorf("scan: %w", err)
	}

	return out, nil
}

// unfixedIn returns the IDs of the reached findings in govulncheck's JSON
// stream that none of its findings names a tagged fix for, sorted.
func unfixedIn(stream io.Reader) ([]string, error) {
	found, err := findings("", stream)
	if err != nil {
		return nil, err
	}

	ids := []string{}

	for _, f := range found {
		if !f.fixed {
			ids = append(ids, f.id)
		}
	}

	return ids, nil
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
		if !f.Reached() && !f.Unknown() || !f.Tagged() {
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
