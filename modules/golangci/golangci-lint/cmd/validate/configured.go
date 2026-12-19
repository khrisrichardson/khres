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
	"strings"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"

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

// configuredFiles is what Configured reads: golangci-lint's configuration.
var configuredFiles = declaration.Files{Inputs: []string{".golangci.yml"}}

// Configured fails when a linter that needs settings is on without them.
//
// A linter that reports nothing until configured counts as on while it checks
// nothing, as goheader does with no template. Which linters are on comes from
// the pinned golangci-lint itself, run with the configuration.
// +check
func (*GolangciLintValidate) Configured(ctx context.Context, ws *dagger.Workspace) error {
	src := configuredFiles.Source(ws)

	config, err := src.File(".golangci.yml").Contents(ctx)
	if err != nil {
		return fmt.Errorf("read .golangci.yml: %w", err)
	}

	linters, err := golangcilint.New(golangcilint.GolangciLintOpts{Source: src}).
		Linters().WithExec([]string{"--json"}).Stdout(ctx)
	if err != nil {
		return declaration.Explain(err)
	}

	return unconfigured([]byte(linters), []byte(config))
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

// unconfigured returns an error naming each linter of needsSettings that
// linters, the output of golangci-lint linters --json, has on and config, the
// configuration it ran with, gives no settings. It also fails when linters has
// none on, which reads nothing, and when needsSettings names a linter that
// golangci-lint does not have, a list measured at another version.
func unconfigured(linters, config []byte) error {
	var list linterList
	if err := json.Unmarshal(linters, &list); err != nil {
		return fmt.Errorf("read golangci-lint linters --json: %w", err)
	}

	if len(list.Enabled) == 0 {
		return errors.New("golangci-lint linters --json turns on no linter: it read no configuration")
	}

	var parsed struct {
		Linters struct {
			Settings map[string]yaml.Node `yaml:"settings"`
		} `yaml:"linters"`
	}
	if err := yaml.Unmarshal(config, &parsed); err != nil {
		return fmt.Errorf("read .golangci.yml: %w", err)
	}

	known := map[string]bool{}
	for _, l := range slices.Concat(list.Enabled, list.Disabled) {
		known[l.Name] = true
	}

	var problems []string

	for _, name := range slices.Sorted(maps.Keys(needsSettings)) {
		if !known[name] {
			problems = append(problems,
				name+": golangci-lint has no such linter; measure the list again")
		}
	}

	for _, l := range list.Enabled {
		need, ok := needsSettings[l.Name]
		if !ok {
			continue
		}

		if settings, set := parsed.Linters.Settings[l.Name]; set && len(settings.Content) > 0 {
			continue
		}

		problems = append(problems, fmt.Sprintf(
			"%s: on with no settings, so it reports nothing; give it %s, or turn it off",
			l.Name, need))
	}

	if len(problems) > 0 {
		slices.Sort(problems)

		return errors.New(".golangci.yml:\n" + strings.Join(problems, "\n"))
	}

	return nil
}
