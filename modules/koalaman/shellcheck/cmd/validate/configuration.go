// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"dagger.io/dagger/core"

	"dagger/shellcheck-validate/internal/dagger"
	"dagger/shellcheck-validate/internal/dagger/clients/shellcheck"
)

const (
	// configName is the name of ShellCheck's configuration file.
	configName = ".shellcheckrc"
	// configOnlyCode is the code of ShellCheck's comment that a directive is
	// one only a .shellcheckrc may hold, https://www.shellcheck.net/wiki/SC1144.
	configOnlyCode = 1144
	// probeFile is where probe's script is, in a container with nothing else.
	probeFile = "/probe.sh"
)

// configured returns an error naming each line of the configuration of script,
// the path of a file of source, that ShellCheck does not know. ShellCheck
// ignores such a line of a .shellcheckrc without a word, but comments on the
// same line as a directive in a script, so it is asked about each there: what
// it knows is its own to say, and no list of its keys is kept here.
func configured(ctx context.Context, source *dagger.Directory, script string) error {
	for _, file := range configs(script) {
		ok, err := source.Exists(ctx, file)
		if err != nil {
			return err
		}

		if !ok {
			continue
		}

		config, err := source.File(file).Contents(ctx)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}

		stdout, err := shellcheck.New().Ctr().WithNewFile(probeFile, probe(config)).WithExec(
			[]string{"--norc", "--format=json1", probeFile},
			core.ContainerWithExecOpts{UseEntrypoint: true, Expect: core.ReturnTypeAny},
		).Stdout(ctx)
		if err != nil {
			return err
		}

		// ShellCheck reads only the nearest one.
		return unknown(file, config, stdout)
	}

	return nil
}

// configs returns the paths a .shellcheckrc of the script at file may have, in
// the order ShellCheck looks: in the script's directory, then in each above it.
func configs(file string) []string {
	var out []string

	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		out = append(out, path.Join(dir, configName))

		if dir == "." || dir == "/" {
			return out
		}
	}
}

// probe returns a script that holds each line of config, a .shellcheckrc, as a
// directive before a command of its own: line n's is on line 2n+1. The first
// command comes before them all, since a directive before it would apply to the
// whole script, and one that disables every comment would silence the rest.
func probe(config string) string {
	var b strings.Builder

	b.WriteString("#!/bin/sh\n:\n")

	for line := range strings.Lines(config) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			b.WriteString(":\n:\n")

			continue
		}

		b.WriteString("# shellcheck " + line + "\n:\n")
	}

	return b.String()
}

// unknown returns an error naming each line of config, the .shellcheckrc at
// file, that ShellCheck comments on in stdout, its output for probe's script,
// or nil when there is none.
func unknown(file, config, stdout string) error {
	comments, err := parse(stdout)
	if err != nil {
		return err
	}

	lines := strings.Split(config, "\n")

	var errs []error

	for _, c := range comments {
		if c.Code == configOnlyCode {
			continue
		}

		// The script has two lines for each of the file: a comment may be on
		// the directive's or on its command's.
		n := (c.Line - 1) / 2
		if n < 1 || n > len(lines) {
			return fmt.Errorf("shellcheck's comment on line %d of %s's probe: %s", c.Line, file, c.Message)
		}

		errs = append(errs, fmt.Errorf("%s, line %d, %q: %s (SC%d)",
			file, n, strings.TrimSpace(lines[n-1]), c.Message, c.Code))
	}

	if len(errs) == 0 {
		return nil
	}

	return fmt.Errorf("shellcheck does not know the configuration: %w", errors.Join(errs...))
}
