// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"go.yaml.in/yaml/v3"

	"dagger/golangci-lint-validate/internal/dagger"
	golangcilint "dagger/golangci-lint-validate/internal/dagger/clients/golangci-lint"
)

// needsSettings are golangci-lint's linters that report nothing until
// configured, each with the settings it needs. It is a hand list, since
// golangci-lint's own metadata, help linters --json, says nothing of settings.
// It was measured at golangci-lint 2.16.0, the version pinned when it was
// written: each linter, run alone over golangci-lint's own fixtures for it,
// reported nothing with no settings, and reported the fixtures' violations
// with them. Every other linter of that version reported with no settings.
// Measure it again when the pin moves.
var needsSettings = map[string]string{
	"decorder":      "dec-order, and the checks of it to turn on",
	"goheader":      "a template",
	"gomodguard":    "allowed or blocked modules",
	"gomodguard_v2": "allowed or blocked modules",
	"grouper":       "the declarations to require grouped or single",
	"importas":      "aliases",
}

// configFile is golangci-lint's configuration, what Configured examines.
const configFile = ".golangci.yml"

// ruleNeedsSettings is the rule of a linter on with no settings.
const ruleNeedsSettings = "linter-needs-settings"

// configuredFiles is what Configured reads: golangci-lint's configuration.
var configuredFiles = declaration.Files{Inputs: []string{configFile}}

// Configured fails when a linter that needs settings is on without them.
//
// A linter that reports nothing until configured counts as on while it checks
// nothing, as goheader does with no template. Which linters are on comes from
// the pinned golangci-lint itself, run with the configuration. Its receipt,
// judged by this module's own list of such linters, examines .golangci.yml and
// finds each linter on there without its settings. A configuration that turns
// no linter on, and a list that names a linter golangci-lint does not have,
// could not run.
// +check
func (*GolangciLintValidate) Configured(ctx context.Context, ws *dagger.Workspace) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun("golangci-lint-validate configured", version)

	if err == nil {
		err = configured(ctx, configuredFiles.Source(ws), run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// configured fills run with what golangci-lint, run with src's configuration,
// has on without settings, and returns why it could not run, if it could not.
func configured(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	config, err := src.File(configFile).Contents(ctx)
	if err != nil {
		return fmt.Errorf("read %s: %w", configFile, err)
	}

	linters, err := golangcilint.New(golangcilint.GolangciLintOpts{Source: src}).
		Linters().WithExec([]string{"--json"}).Stdout(ctx)
	if err != nil {
		return err
	}

	found, err := unconfigured([]byte(linters), []byte(config))
	if err != nil {
		return err
	}

	judgeConfiguration(run, found)

	return nil
}

// judgeConfiguration fills run with .golangci.yml, what Configured examined,
// and a result there for each message of found.
func judgeConfiguration(run *sarif.Run, found []string) {
	run.Results = []*sarif.Result{}
	outcome.Reported(run, outcome.KindFile, configFile)

	for _, message := range found {
		run.Results = append(run.Results, sarif.NewRuleResult(ruleNeedsSettings).
			WithMessage(sarif.NewTextMessage(message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(configFile)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// linterList is what golangci-lint linters --json prints: the linters the
// configuration turns on, and those it leaves off.
type linterList struct {
	Enabled  []linterName `json:"Enabled"`
	Disabled []linterName `json:"Disabled"`
}

// linterName is one linter of a linterList.
type linterName struct {
	Name string `json:"name"`
}

// unconfigured returns a message for each linter of needsSettings that
// linters, the output of golangci-lint linters --json, has on and config, the
// configuration it ran with, gives no settings, in order. It cannot judge when
// linters has none on, which reads nothing, or when needsSettings names a
// linter that golangci-lint does not have, a list measured at another version.
func unconfigured(linters, config []byte) (found []string, err error) {
	var list linterList
	if err = json.Unmarshal(linters, &list); err != nil {
		return nil, fmt.Errorf("read golangci-lint linters --json: %w", err)
	}

	if len(list.Enabled) == 0 {
		return nil, errors.New(
			"golangci-lint linters --json turns on no linter: it read no configuration")
	}

	var parsed struct {
		Linters struct {
			Settings map[string]yaml.Node `yaml:"settings"`
		} `yaml:"linters"`
	}
	if err = yaml.Unmarshal(config, &parsed); err != nil {
		return nil, fmt.Errorf("read %s: %w", configFile, err)
	}

	known := map[string]bool{}
	for _, l := range slices.Concat(list.Enabled, list.Disabled) {
		known[l.Name] = true
	}

	var unknown []error

	for _, name := range slices.Sorted(maps.Keys(needsSettings)) {
		if !known[name] {
			unknown = append(unknown, fmt.Errorf(
				"%s: golangci-lint has no such linter; measure the list again", name))
		}
	}

	if len(unknown) > 0 {
		return nil, errors.Join(unknown...)
	}

	for _, l := range list.Enabled {
		need, ok := needsSettings[l.Name]
		if !ok {
			continue
		}

		if settings, set := parsed.Linters.Settings[l.Name]; set && len(settings.Content) > 0 {
			continue
		}

		found = append(found, fmt.Sprintf(
			"%s is on with no settings, so it reports nothing; give it %s, or turn it off",
			l.Name, need))
	}

	slices.Sort(found)

	return found, nil
}
