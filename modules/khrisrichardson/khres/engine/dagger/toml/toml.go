// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package toml reads what a workspace's dagger.toml records.
package toml

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Modules returns the workspace's own modules, by name, with each one's
// directory, as the dagger.toml text in contents records them. A module from
// elsewhere, such as one on github.com, is left out. contents may be a whole
// dagger.toml or any of its tables.
func Modules(contents string) (map[string]string, error) {
	var config struct {
		Modules map[string]struct {
			Source string `toml:"source"`
		} `toml:"modules"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	dirs := make(map[string]string, len(config.Modules))
	for name, m := range config.Modules {
		if Local(m.Source) {
			dirs[name] = path.Clean(m.Source)
		}
	}

	return dirs, nil
}

// Elsewhere returns the modules from elsewhere, by name, with each one's
// source as dagger.toml records it, such as
// github.com/owner/repo/path@commit: those Modules leaves out.
func Elsewhere(contents string) (map[string]string, error) {
	var config struct {
		Modules map[string]struct {
			Source string `toml:"source"`
		} `toml:"modules"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	sources := map[string]string{}

	for name, m := range config.Modules {
		if m.Source != "" && !Local(m.Source) {
			sources[name] = m.Source
		}
	}

	return sources, nil
}

// Local reports whether a module source names a directory of the workspace,
// not a module elsewhere: a path whose first element holds no dot, as a host
// does, or starts with one, as ./ and .dagger do.
func Local(source string) bool {
	first, _, _ := strings.Cut(source, "/")

	return !strings.Contains(first, ".") || strings.HasPrefix(first, ".")
}

// Clients returns the clients the dagger.toml text in contents records, by
// the directory of the scope that records them, each client by its directory:
// the scope of every SDK, each directory cleaned, as ./modules/a gives
// modules/a.
func Clients(contents string) (map[string][]string, error) {
	var config struct {
		SDKs map[string]struct {
			Scopes map[string]struct {
				Clients []string `toml:"clients"`
			} `toml:"scopes"`
		} `toml:"sdks"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	clients := map[string][]string{}

	for _, sdk := range config.SDKs {
		for dir, scope := range sdk.Scopes {
			dir = path.Clean(dir)
			for _, c := range scope.Clients {
				clients[dir] = append(clients[dir], path.Clean(c))
			}
		}
	}

	return clients, nil
}

// ErrNoTargetVersion is TargetVersion's error for a dagger.toml that sets none.
var ErrNoTargetVersion = errors.New("dagger.toml: the go SDK module sets no targetVersion")

// TargetVersion returns the engine release a dagger.toml's go SDK generates
// modules for: the targetVersion its go SDK module sets, or ErrNoTargetVersion.
func TargetVersion(config string) (string, error) {
	var c struct {
		Modules map[string]struct {
			Settings struct {
				TargetVersion string `toml:"targetVersion"`
			} `toml:"settings"`
		} `toml:"modules"`
		SDKs struct {
			Go struct {
				Module string `toml:"module"`
			} `toml:"go"`
		} `toml:"sdks"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(config), &c); err != nil {
		return "", fmt.Errorf("parse dagger.toml: %w", err)
	}

	v := c.Modules[c.SDKs.Go.Module].Settings.TargetVersion
	if v == "" {
		return "", ErrNoTargetVersion
	}

	return v, nil
}

// EntrypointVersion returns the engine release a module's generated entrypoint
// targets: the one the dang.toml in contents imports Dagger's API of, which the
// go SDK takes from the targetVersion TargetVersion reads.
func EntrypointVersion(contents string) (string, error) {
	var c struct {
		Imports map[string]struct {
			Dagger string `toml:"dagger"`
		} `toml:"imports"`
	}
	// Lenient: Dagger owns dang.toml's keys, and this reads only the one it needs.
	if err := toml.Unmarshal([]byte(contents), &c); err != nil {
		return "", fmt.Errorf("parse dang.toml: %w", err)
	}

	v := c.Imports["Dagger"].Dagger
	if v == "" {
		return "", errors.New("dang.toml: imports no release of Dagger")
	}

	return v, nil
}

// Settings returns what each module the dagger.toml text in contents records is set, by the
// module's name and then by the setting's.
func Settings(contents string) (map[string]map[string]any, error) {
	var config struct {
		Modules map[string]struct {
			Settings map[string]any `toml:"settings"`
		} `toml:"modules"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	settings := make(map[string]map[string]any, len(config.Modules))
	for name, m := range config.Modules {
		settings[name] = m.Settings
	}

	return settings, nil
}

// ListSetting returns the strings of the list the module named module sets
// setting to, in the dagger.toml text in contents, an empty list as it is, or
// nil when it does not set it.
func ListSetting(contents, module, setting string) ([]string, error) {
	settings, err := Settings(contents)
	if err != nil {
		return nil, err
	}

	value, ok := settings[module][setting]
	if !ok {
		return nil, nil
	}

	list, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("dagger.toml: %s's setting %s is no list", module, setting)
	}

	out := make([]string, 0, len(list))

	for _, element := range list {
		s, ok := element.(string)
		if !ok {
			return nil, fmt.Errorf("dagger.toml: %s's setting %s holds %v, which is no string",
				module, setting, element)
		}

		out = append(out, s)
	}

	return out, nil
}

// SDKModules returns the module each SDK the dagger.toml text in contents
// records is, by the SDK's name: go-sdk for [sdks.go] module = "go-sdk".
func SDKModules(contents string) (map[string]string, error) {
	var config struct {
		SDKs map[string]struct {
			Module string `toml:"module"`
		} `toml:"sdks"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	modules := make(map[string]string, len(config.SDKs))
	for sdk, s := range config.SDKs {
		if s.Module != "" {
			modules[sdk] = s.Module
		}
	}

	return modules, nil
}

// A Skip is one pattern a module's entry in dagger.toml sets for an action,
// which Dagger removes from every list of the action's artifacts it returns:
// check.skip removes checks, generate.skip generators and their stale checks,
// and up.skip services.
type Skip struct {
	// Module is the name of the module whose entry sets the pattern.
	Module string
	// Action is the action the pattern skips: check, generate or up.
	Action string
	// Pattern is what the entry sets, a function's name or a glob.
	Pattern string
}

// Skips returns the skip patterns the dagger.toml text in contents sets, by
// module, then action, then pattern.
func Skips(contents string) ([]Skip, error) {
	type skips struct {
		Skip []string `toml:"skip"`
	}

	var config struct {
		Modules map[string]struct {
			Check    skips `toml:"check"`
			Generate skips `toml:"generate"`
			Up       skips `toml:"up"`
		} `toml:"modules"`
	}
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	var out []Skip

	for module, m := range config.Modules {
		for action, patterns := range map[string][]string{
			"check": m.Check.Skip, "generate": m.Generate.Skip, "up": m.Up.Skip,
		} {
			for _, p := range patterns {
				out = append(out, Skip{Module: module, Action: action, Pattern: p})
			}
		}
	}

	slices.SortFunc(out, func(a, b Skip) int {
		return cmp.Or(
			strings.Compare(a.Module, b.Module),
			strings.Compare(a.Action, b.Action),
			strings.Compare(a.Pattern, b.Pattern),
		)
	})

	return out, nil
}

// SDKAlone returns a dagger.toml that records only the SDK named sdk, with the
// entry of the module it is as contents has it, and no directory to generate
// code in.
func SDKAlone(contents, sdk string) (string, error) {
	type recorded struct {
		Module string `toml:"module"`
	}

	var config struct {
		Modules map[string]any      `toml:"modules"`
		SDKs    map[string]recorded `toml:"sdks"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return "", fmt.Errorf("parse dagger.toml: %w", err)
	}

	of := config.SDKs[sdk]

	module, ok := config.Modules[of.Module]
	if !ok {
		return "", fmt.Errorf("dagger.toml: no module is the SDK %s", sdk)
	}

	config.Modules = map[string]any{of.Module: module}
	config.SDKs = map[string]recorded{sdk: of}

	alone, err := toml.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("write dagger.toml: %w", err)
	}

	return string(alone), nil
}

// Scopes returns the directories dagger.toml records for the SDK named sdk to
// generate code in, sorted.
func Scopes(contents, sdk string) ([]string, error) {
	var config struct {
		SDKs map[string]struct {
			Scopes map[string]any `toml:"scopes"`
		} `toml:"sdks"`
	}
	// Lenient: Dagger owns dagger.toml's keys, and this reads only the few it needs.
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	scopes := make([]string, 0, len(config.SDKs[sdk].Scopes))
	for dir := range config.SDKs[sdk].Scopes {
		scopes = append(scopes, path.Clean(dir))
	}

	slices.Sort(scopes)

	return scopes, nil
}

// WithScopes returns dagger.toml with only those of the directories it records
// for the SDK named sdk that keep has, and every other value as it was. It keeps
// no comment, so it is for Dagger to read, not to write back.
func WithScopes(contents, sdk string, keep []string) (string, error) {
	var config map[string]any
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return "", fmt.Errorf("parse dagger.toml: %w", err)
	}

	sdks, _ := config["sdks"].(map[string]any)
	recorded, _ := sdks[sdk].(map[string]any)
	scopes, _ := recorded["scopes"].(map[string]any)

	maps.DeleteFunc(scopes, func(dir string, _ any) bool {
		return !slices.Contains(keep, path.Clean(dir))
	})

	short, err := toml.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("write dagger.toml: %w", err)
	}

	return string(short), nil
}
