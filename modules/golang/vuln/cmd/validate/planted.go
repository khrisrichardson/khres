// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"
	openvex "github.com/openvex/go-vex/pkg/vex"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"dagger/vuln-validate/internal/dagger"
	gotool "dagger/vuln-validate/internal/dagger/clients/golang"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
)

// The planted advisories. No Go advisory is of the year 0, so neither ID is
// ever a real one's.
const (
	// plantedReached is of a function the planted program calls.
	plantedReached = "GO-0000-0001"
	// plantedUnreached is of a function the program never calls, of a package it
	// imports.
	plantedUnreached = "GO-0000-0002"
)

const (
	// plantedName is the name of the planted program's binary.
	plantedName = "planted"
	// plantedProgram calls os.Getwd, and not os.Hostname. It is of the standard
	// library alone, so that building and scanning it downloads nothing.
	plantedProgram = "package main\n\nimport \"os\"\n\n" +
		"func main() {\n\tdir, _ := os.Getwd()\n\tprintln(dir)\n}\n"
	// plantedModule is the program's go.mod.
	plantedModule = "module example.com/planted\n\ngo 1.24\n"
	// plantedSummary is what each advisory says of itself.
	plantedSummary = "Planted by vuln-validate to test itself: not a vulnerability"
	// rulePlantedMisread is a reader that does not tell what govulncheck found in
	// the planted program.
	rulePlantedMisread = "planted-misread"
)

// The packages that read each of govulncheck's formats, by import path.
const (
	sarifReader   = "dagger/vuln-validate"
	jsonReader    = "github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vulnjson"
	openvexReader = "github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"
)

// Planted fails when a reader of govulncheck's output misses a planted vulnerability.
//
// It fails too when a reader reports one the planted program does not reach.
//
// govulncheck writes SARIF, JSON and OpenVEX, and a release that renames what a
// reader looks for would have it find nothing, which reads as a program with no
// vulnerability. So this runs the pinned govulncheck, through what the other
// checks run it with, over a program that reaches one advisory of a planted
// database and not the other. It reads neither the workspace nor vuln.go.dev, so
// its verdict moves only with the pins and the readers.
//
// Its receipt examines the Go package that reads each format, and finds each
// that does not read what it must.
// +check
func (*VulnValidate) Planted(ctx context.Context) error {
	pinned, pinnedErr := govulncheck.New().Pinned(ctx)
	run := outcome.NewRun("govulncheck", pinned)

	return receipt(ctx, run, pinnedErr, func(run *sarif.Run) error {
		read, err := readPlanted(ctx)
		if err != nil {
			return err
		}

		for _, r := range read {
			outcome.Reported(run, outcome.KindGoPackage, r.reader)
		}

		judgePinned(run, misread(read))

		return nil
	})
}

// reading is what the package reader says of the planted program from one of
// govulncheck's formats, and what it must say, a line each.
type reading struct {
	reader, format string
	got, want      []string
}

// misread returns a result for each reading that is not what it must be.
func misread(all []reading) []result {
	var out []result

	for _, r := range all {
		if !slices.Equal(r.got, r.want) {
			out = append(out, result{r.reader, rulePlantedMisread, fmt.Sprintf(
				"read %q from the pinned govulncheck's %s of a planted program, want %q: "+
					"it no longer reads what govulncheck writes", r.got, r.format, r.want)})
		}
	}

	return out
}

// readPlanted returns what each reader says of the planted program.
func readPlanted(ctx context.Context) ([]reading, error) {
	database, err := plantedDatabase()
	if err != nil {
		return nil, err
	}

	source := core.NewDirectory().
		WithNewFile("go.mod", plantedModule).
		WithNewFile("main.go", plantedProgram)

	module := &GoModule{Path: ".", Source: source, Database: database}

	fromSARIF, err := reachedBySARIF(module.vulnerabilitiesRun(ctx, ""))
	if err != nil {
		return nil, fmt.Errorf("scan the planted program's source: %w", err)
	}

	// The golang module strips what it builds, and in a binary with no symbols
	// govulncheck takes every function of a module for one reached, so this one
	// keeps them.
	binary := gotool.New(gotool.GolangOpts{Source: source}).Build().
		WithExec([]string{"-ldflags=", "-o", "/out/" + plantedName, "."}).
		Container().File("/out/" + plantedName)

	ctr, args, err := withDatabase(ctx, govulncheck.New().Ctr(), database, time.Time{})
	if err != nil {
		return nil, err
	}

	fromJSON, err := reachedByJSON(ctx, ctr, args, binary)
	if err != nil {
		return nil, fmt.Errorf("scan the planted binary: %w", err)
	}

	fromOpenVEX, err := statedByOpenVEX(ctx, ctr, args, binary)
	if err != nil {
		return nil, fmt.Errorf("state what the planted binary reaches: %w", err)
	}

	product := binaryProduct(plantedName)

	return []reading{
		{sarifReader, "SARIF", fromSARIF, []string{plantedReached}},
		{jsonReader, "JSON", fromJSON, []string{plantedReached + " fixed"}},
		{openvexReader, "OpenVEX", fromOpenVEX, []string{
			stated(plantedReached, product, openvex.StatusAffected),
			stated(plantedUnreached, product, openvex.StatusNotAffected),
		}},
	}, nil
}

// plantedDatabase returns a vulnerability database of the two planted
// advisories, each of every version of Go before one far above any release's.
func plantedDatabase() (*dagger.Directory, error) {
	dir := core.NewDirectory()

	// In one order, since Dagger keeps a scan's result by how its files were made.
	for _, a := range []struct{ id, symbol string }{
		{plantedReached, "Getwd"}, {plantedUnreached, "Hostname"},
	} {
		advisory, err := plantedAdvisory(a.id, a.symbol)
		if err != nil {
			return nil, err
		}

		dir = dir.WithNewFile(a.id+".json", advisory)
	}

	return dir, nil
}

// plantedAdvisory returns the advisory id, in OSV's format, of the function
// symbol of the package os.
func plantedAdvisory(id, symbol string) (string, error) {
	const planted = "2026-01-01T00:00:00Z"

	type object = map[string]any

	advisory, err := json.Marshal(object{
		"schema_version": "1.3.1",
		"id":             id,
		"modified":       planted,
		"published":      planted,
		"summary":        plantedSummary,
		"details":        plantedSummary,
		"affected": []object{{
			"package": object{"name": "stdlib", "ecosystem": "Go"},
			"ranges": []object{{
				"type":   "SEMVER",
				"events": []object{{"introduced": "0"}, {"fixed": "1.9999.0"}},
			}},
			"ecosystem_specific": object{
				"imports": []object{{"path": "os", "symbols": []string{symbol}}},
			},
		}},
	})
	if err != nil {
		return "", fmt.Errorf("write advisory %s: %w", id, err)
	}

	return string(advisory), nil
}

// reachedBySARIF returns the ID of each vulnerability run, the receipt of a
// module's scan, finds, and why the scan could not run.
func reachedBySARIF(run *sarif.Run) ([]string, error) {
	if outcome.Of(run) == outcome.CouldNotRun {
		return nil, outcome.Err(run)
	}

	ids := []string{}

	for _, r := range run.Results {
		if r.RuleID != nil {
			ids = append(ids, *r.RuleID)
		}
	}

	return ids, nil
}

// reachedByJSON returns the ID of each vulnerability the check of a prebuilt
// package finds binary reaching, and whether a release fixes it. ctr runs
// govulncheck with args.
func reachedByJSON(
	ctx context.Context, ctr *core.Container, args []string, binary *dagger.File,
) ([]string, error) {
	out, err := scanTarget(ctx, ctr, args, target{
		root:  core.NewDirectory().WithFile(plantedName, binary),
		paths: []string{plantedName},
	})
	if err != nil {
		return nil, err
	}

	_, found, err := sections(out)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(found))

	for _, f := range found {
		id := f.id
		if f.fixed {
			id += " fixed"
		}

		ids = append(ids, id)
	}

	return ids, nil
}

// statedByOpenVEX returns what govulncheck's OpenVEX states of binary, once vex
// has named the product. ctr runs govulncheck with args.
func statedByOpenVEX(
	ctx context.Context, ctr *core.Container, args []string, binary *dagger.File,
) ([]string, error) {
	const at = "/" + plantedName

	out, err := ctr.WithMountedFile(at, binary).
		WithExec(slices.Concat(args, []string{"-mode=binary", "-format", "openvex", at}),
			core.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
	if err != nil {
		return nil, err
	}

	return statements([]byte(out))
}

// statements returns what doc, an OpenVEX document govulncheck wrote of the
// planted binary, states once vex has named the product, in order.
func statements(doc []byte) ([]string, error) {
	named, err := vex.WithProduct(doc, binaryProduct(plantedName), "vuln-validate")
	if err != nil {
		return nil, err
	}

	v, err := openvex.Parse(named)
	if err != nil {
		return nil, err
	}

	lines := []string{}

	for i := range v.Statements {
		s := &v.Statements[i]
		for j := range s.Products {
			lines = append(lines, stated(string(s.Vulnerability.Name), s.Products[j].ID, s.Status))
		}
	}

	slices.Sort(lines)

	return lines, nil
}

// stated is one statement of an OpenVEX document as a line.
func stated(id, product string, status openvex.Status) string {
	return strings.Join([]string{id, product, string(status)}, " ")
}
