// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package daggertoml reads what a workspace's dagger.toml records.
package daggertoml

import (
	"errors"
	"fmt"
	"path"

	"github.com/pelletier/go-toml/v2"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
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
	if err := toml.Unmarshal([]byte(contents), &config); err != nil {
		return nil, fmt.Errorf("parse dagger.toml: %w", err)
	}

	dirs := make(map[string]string, len(config.Modules))
	for name, m := range config.Modules {
		if workspace.LocalModule(m.Source) {
			dirs[name] = path.Clean(m.Source)
		}
	}

	return dirs, nil
}

// Clients returns the clients the dagger.toml text in contents records, by
// the directory of the scope that records them, each client by its directory:
// the scope of every SDK, each directory cleaned, as ./toolchains/a gives
// toolchains/a.
func Clients(contents string) (map[string][]string, error) {
	var config struct {
		SDKs map[string]struct {
			Scopes map[string]struct {
				Clients []string `toml:"clients"`
			} `toml:"scopes"`
		} `toml:"sdks"`
	}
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

// TargetVersion returns the engine release a dagger.toml's go SDK generates
// modules for: the targetVersion its go SDK module sets.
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
	if err := toml.Unmarshal([]byte(config), &c); err != nil {
		return "", fmt.Errorf("parse dagger.toml: %w", err)
	}

	v := c.Modules[c.SDKs.Go.Module].Settings.TargetVersion
	if v == "" {
		return "", errors.New("dagger.toml: the go SDK module sets no targetVersion")
	}

	return v, nil
}

// SDKModules returns the module each SDK the dagger.toml text in contents
// records is, by the SDK's name: go-sdk for [sdks.go] module = "go-sdk".
func SDKModules(contents string) (map[string]string, error) {
	var config struct {
		SDKs map[string]struct {
			Module string `toml:"module"`
		} `toml:"sdks"`
	}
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
