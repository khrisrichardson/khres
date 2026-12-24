// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"

	"github.com/pelletier/go-toml/v2"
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

// configFiles are what may be a golangci-lint configuration, wherever the
// workspace keeps one. golangci-lint takes the first file it finds named
// .golangci with an extension it reads, from where it runs up to the root:
// setupConfigFileSearch in its pkg/config/base_loader.go. Which one it takes is
// asked of golangci-lint itself (see usedConfigs), so no extension is listed.
const configFiles = "**/.golangci.*"

// ruleNeedsSettings is the rule of a linter on with no settings.
const ruleNeedsSettings = "linter-needs-settings"

// configuredFiles is what Configured reads: golangci-lint's configurations.
var configuredFiles = declaration.Files{Inputs: []string{configFiles}}

// Configured fails when a linter that needs settings is on without them.
//
// A linter that reports nothing until configured counts as on while it checks
// nothing, as goheader does with no template. Which linters are on comes from
// the pinned golangci-lint itself, run with each configuration of the
// workspace. Its receipt, judged by this module's own list of such linters,
// examines each configuration golangci-lint uses and finds each linter on there
// without its settings. A workspace with no configuration, one that turns no
// linter on, and a list that names a linter golangci-lint does not have, could
// not run. A workspace that means to lint with golangci-lint's defaults leaves
// this check out, and Lint runs with them.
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

// configured fills run with what golangci-lint, run with each configuration of
// src, has on without settings, and returns why it could not run, if it could
// not.
func configured(ctx context.Context, src *dagger.Directory, run *sarif.Run) error {
	files, err := src.Glob(ctx, configFiles)
	if err != nil {
		return fmt.Errorf("find golangci-lint's configurations: %w", err)
	}

	configs, err := usedConfigs(ctx, src, files)
	if err != nil {
		return err
	}

	if len(configs) == 0 {
		return errors.New("the workspace has no golangci-lint configuration, such as a " +
			".golangci.yml, so golangci-lint runs with its defaults")
	}

	found := map[string][]string{}

	for _, config := range configs {
		contents, readErr := src.File(config).Contents(ctx)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", config, readErr)
		}

		linters, runErr := golangcilint.New(golangcilint.GolangciLintOpts{
			Source: src, Path: path.Dir(config),
		}).Linters().WithExec([]string{"--json"}).Stdout(ctx)
		if runErr != nil {
			return fmt.Errorf("%s: %w", config, runErr)
		}

		found[config], err = unconfigured([]byte(linters), config, []byte(contents))
		if err != nil {
			return fmt.Errorf("%s: %w", config, err)
		}
	}

	judgeConfiguration(run, found)

	return nil
}

// usedConfigs returns the configurations golangci-lint uses in the directories
// of files, sorted: of two in one directory it uses one, and a file named like
// one with an extension it does not read is none.
func usedConfigs(ctx context.Context, src *dagger.Directory, files []string) ([]string, error) {
	dirs := make([]string, 0, len(files))

	for _, file := range files {
		dirs = append(dirs, path.Dir(file))
	}

	slices.Sort(dirs)

	var used []string

	for _, dir := range slices.Compact(dirs) {
		printed, err := golangcilint.New(golangcilint.GolangciLintOpts{Source: src, Path: dir}).
			Config().Path(golangcilint.GolangciLintConfigPathOpts{JSONFlag: "true"}).Stdout(ctx)
		if err != nil {
			return nil, fmt.Errorf("find the configuration golangci-lint uses in %s: %w", dir, err)
		}

		config, err := usedConfig(dir, printed)
		if err != nil {
			return nil, err
		}

		if config != "" {
			used = append(used, config)
		}
	}

	slices.Sort(used)

	return slices.Compact(used), nil
}

// usedConfig returns the configuration printed names, which golangci-lint
// config path --json printed in dir, or nothing when it names none.
func usedConfig(dir, printed string) (string, error) {
	var used struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(printed), &used); err != nil {
		return "", fmt.Errorf("read golangci-lint config path --json: %w", err)
	}

	if used.Path == "" {
		return "", nil
	}

	return path.Join(dir, used.Path), nil
}

// judgeConfiguration fills run with the configurations Configured examined,
// the keys of found, and a result at each for each of its messages.
func judgeConfiguration(run *sarif.Run, found map[string][]string) {
	run.Results = []*sarif.Result{}
	configs := slices.Sorted(maps.Keys(found))
	outcome.Reported(run, outcome.KindFile, configs...)

	for _, config := range configs {
		for _, message := range found[config] {
			run.Results = append(run.Results, sarif.NewRuleResult(ruleNeedsSettings).
				WithMessage(sarif.NewTextMessage(message)).
				WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
					sarif.NewPhysicalLocation().
						WithArtifactLocation(sarif.NewSimpleArtifactLocation(config)))}))
		}
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// settingsOf returns the settings contents gives each linter, read as the
// format config's extension names. JSON is read as the YAML it also is.
func settingsOf(config string, contents []byte) (map[string]map[string]any, error) {
	var parsed struct {
		Linters struct {
			Settings map[string]map[string]any `toml:"settings" yaml:"settings"`
		} `toml:"linters" yaml:"linters"`
	}

	var err error

	switch extension := path.Ext(config); extension {
	case ".yml", ".yaml", ".json":
		err = yaml.Unmarshal(contents, &parsed)
	case ".toml":
		err = toml.Unmarshal(contents, &parsed)
	default:
		err = fmt.Errorf("this check reads YAML, JSON and TOML, not %s", extension)
	}

	if err != nil {
		return nil, fmt.Errorf("read the configuration: %w", err)
	}

	return parsed.Linters.Settings, nil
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
// linters, the output of golangci-lint linters --json, has on and that
// contents, of config, the configuration it ran with, gives no settings, in
// order. It cannot judge when linters has none on, which reads nothing, or
// when needsSettings names a linter that golangci-lint does not have, a list
// measured at another version.
func unconfigured(linters []byte, config string, contents []byte) (found []string, err error) {
	var list linterList
	if err = json.Unmarshal(linters, &list); err != nil {
		return nil, fmt.Errorf("read golangci-lint linters --json: %w", err)
	}

	if len(list.Enabled) == 0 {
		return nil, errors.New(
			"golangci-lint linters --json turns on no linter: it read no configuration")
	}

	settings, err := settingsOf(config, contents)
	if err != nil {
		return nil, err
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

		if len(settings[l.Name]) > 0 {
			continue
		}

		found = append(found, fmt.Sprintf(
			"%s is on with no settings, so it reports nothing; give it %s, or turn it off",
			l.Name, need))
	}

	slices.Sort(found)

	return found, nil
}
