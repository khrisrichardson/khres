// Package main is a Dagger module that writes bindings for a kingpin CLI: one
// method per command, read from the tree kingpin prints with --help-long inside
// the tool's own pinned image. Rendering is shared with spf13/cobra/cmd/generate.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"strings"

	"dagger/kingpin-generate/internal/dagger"
	cobragenerate "dagger/kingpin-generate/internal/dagger/clients/cobra-generate"
)

// kingpinGenerator is the generator Commands names in the generated file's
// header, as module/function, as a check names it.
const kingpinGenerator = "kingpin-generate/commands"

// KingpinGenerate walks kingpin CLIs and renders their Dagger command bindings.
type KingpinGenerate struct{}

// Commands reads a kingpin CLI's command tree and returns commands.gen.go.
//
// Example:
//
//	dagger call commands --ctr=ghcr.io/trufflesecurity/trufflehog:v3.100.1 \
//	  --bin=trufflehog --type-name=Trufflehog export --path=commands.gen.go
func (*KingpinGenerate) Commands(
	ctx context.Context,
	// Container with the CLI on its PATH, usually the tool's pinned image.
	ctr *dagger.Container,
	// The CLI binary, e.g. "trufflehog".
	bin string,
	// Go type of the module, e.g. "Trufflehog".
	typeName string,
) (*dagger.File, error) {
	help, err := ctr.WithExec([]string{bin, "--help-long"}).Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s --help-long: %w", bin, err)
	}

	commands := parse(help)
	if len(commands) == 0 {
		// An empty tree is a failed walk, not a CLI without commands.
		return nil, fmt.Errorf("%s --help-long: no commands found", bin)
	}

	return cobragenerate.New().Render(bin, typeName, commands, cobragenerate.CobraGenerateRenderOpts{
		Generator: kingpinGenerator,
	}), nil
}

// parse reads the "Commands:" section of kingpin's --help-long output, where
// each command is a line at column zero ("git [<flags>] <uri>") followed by an
// indented one-line description. It returns "verbs<TAB>description" entries.
func parse(help string) []string {
	_, section, found := strings.Cut(help, "\nCommands:\n")
	if !found {
		return nil
	}

	var commands []string

	lines := strings.Split(section, "\n")
	for i, line := range lines {
		if line == "" || line[0] == ' ' {
			continue
		}

		verbs := commandVerbs(line)
		if len(verbs) == 0 || verbs[0] == "help" {
			continue
		}

		description := ""
		if i+1 < len(lines) {
			description = strings.TrimSpace(lines[i+1])
		}

		commands = append(commands, strings.Join(verbs, " ")+"\t"+description)
	}

	return commands
}

// commandVerbs returns the command words of a header line, stopping at the
// first flag or argument placeholder: "git [<flags>] <uri>" gives ["git"].
func commandVerbs(line string) []string {
	var verbs []string

	for word := range strings.FieldsSeq(line) {
		if strings.ContainsAny(word[:1], "[<-") {
			break
		}

		verbs = append(verbs, word)
	}

	return verbs
}
