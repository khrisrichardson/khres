// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package configuration tells which configuration golangci-lint uses, and
// whether a repository chose one.
//
// With no configuration golangci-lint runs on its defaults without a word, so a
// check that passes then held the code to almost nothing. A repository that
// means to use the defaults says so in golangci-lint's own file: one that sets
// nothing, with a comment that gives the reason.
//
// It reads the time a repository gives a run too, for what runs golangci-lint to
// stop it then.
package configuration

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// Files are what may be a golangci-lint configuration, wherever the workspace
// keeps one. golangci-lint takes the first file it finds named .golangci with an
// extension it reads, from where it runs up to the root: setupConfigFileSearch in
// its pkg/config/base_loader.go. Which one it takes is asked of golangci-lint
// itself (see Used), so no extension is listed.
const Files = "**/.golangci.*"

// Used returns the configuration printed names, which golangci-lint config path
// --json printed in dir, or nothing when it names none.
func Used(dir, printed string) (string, error) {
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

// Governing returns which of configs golangci-lint uses in the directory dir:
// the one in the nearest directory at or above it, or none.
func Governing(dir string, configs []string) string {
	for {
		for _, config := range configs {
			if path.Dir(config) == dir {
				return config
			}
		}

		if dir == "." {
			return ""
		}

		dir = path.Dir(dir)
	}
}

// Decode reads contents into v as the format config's extension names. JSON is
// read as the YAML it also is.
func Decode(config string, contents []byte, v any) error {
	var err error

	switch extension := path.Ext(config); extension {
	case ".yml", ".yaml", ".json":
		err = yaml.Unmarshal(contents, v)
	case ".toml":
		err = toml.Unmarshal(contents, v)
	default:
		err = fmt.Errorf("this module reads YAML, JSON and TOML, not %s", extension)
	}

	if err != nil {
		return fmt.Errorf("read the configuration: %w", err)
	}

	return nil
}

// Timeout returns how long contents, those of config, let a run take, their
// run.timeout, or 0 when they set no limit.
//
// golangci-lint itself reads the time only once its linters have ended, so one that
// never ends is never stopped: runner.analyze in its pkg/goanalysis/runner.go runs
// them without the limit. What runs golangci-lint has to stop it.
func Timeout(config string, contents []byte) (time.Duration, error) {
	var set struct {
		Run struct {
			Timeout string `toml:"timeout" yaml:"timeout"`
		} `toml:"run" yaml:"run"`
	}
	if err := Decode(config, contents, &set); err != nil {
		return 0, err
	}

	if set.Run.Timeout == "" {
		return 0, nil
	}

	timeout, err := time.ParseDuration(set.Run.Timeout)
	if err != nil {
		return 0, fmt.Errorf("read run.timeout: %w", err)
	}

	// golangci-lint takes any that is not above 0 as no limit.
	return max(timeout, 0), nil
}

// Missing returns the error that golangci-lint has no configuration for dirs.
func Missing(dirs ...string) error {
	return fmt.Errorf("golangci-lint has no configuration for %s, so it would run on its "+
		"defaults: add a .golangci.yml there or above; to use the defaults, one that sets only "+
		"its version and gives the reason in a comment", strings.Join(dirs, ", "))
}

// comment matches a comment that says something, in YAML or TOML. In a file that
// sets nothing no string holds a #, so each one starts a comment.
var comment = regexp.MustCompile(`(?m)(?:^|\s)#+[ \t]*[^\s#]`)

// Chosen returns an error when contents, those of config, set nothing and give no
// reason to, which is no choice of the defaults. It cannot tell whether a comment
// is a reason.
func Chosen(config string, contents []byte) error {
	var set map[string]any
	if err := Decode(config, contents, &set); err != nil {
		return err
	}

	// Which version the file is written for sets nothing of golangci-lint.
	delete(set, "version")

	switch {
	case !empty(set):
		return nil
	case path.Ext(config) == ".json":
		return errors.New("the configuration sets nothing, and JSON has no comment to give the " +
			"reason in: write it as .golangci.yml or .golangci.toml")
	case !comment.Match(contents):
		return errors.New("the configuration sets nothing, so golangci-lint runs on its defaults: " +
			"give the reason in a comment, or set what it is to check")
	default:
		return nil
	}
}

// empty reports whether v, a value of a configuration, sets nothing: whether it
// is none, or holds only such values.
func empty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case map[string]any:
		for _, held := range v {
			if !empty(held) {
				return false
			}
		}

		return true
	case []any:
		return len(v) == 0
	default:
		return false
	}
}
