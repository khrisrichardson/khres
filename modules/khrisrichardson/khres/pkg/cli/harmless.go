// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// HarmlessLine is a line a CLI that is silent when clean prints on standard error
// though it examined all it was given and found nothing. Any other line there may say
// that it left something out, which its exit status 0 does not tell.
type HarmlessLine struct {
	// Prefix is how the line starts, such as "Ignoring internal package ".
	Prefix string `yaml:"prefix"`
	// Argument is the argument the CLI must run with for the line to be harmless;
	// empty when it always is.
	Argument string `yaml:"argument,omitempty"`
	// Reason says why nothing is left out.
	Reason string `yaml:"reason"`
}

// valid fails unless l says how its line starts and why it is harmless.
func (l *HarmlessLine) valid() error {
	switch {
	case strings.TrimSpace(l.Prefix) == "":
		return errors.New("a harmless line has no prefix, so it is every line")
	case strings.TrimSpace(l.Reason) == "":
		return fmt.Errorf("harmless line %q: want the reason it leaves nothing out", l.Prefix)
	}

	return nil
}

// Unlisted returns the lines of stderr, what a CLI run with args printed on standard
// error, that are not blank and that none of harmless lists.
func Unlisted(harmless []HarmlessLine, args []string, stderr string) string {
	var unlisted []string

	for line := range strings.Lines(stderr) {
		line = strings.TrimRight(line, "\r\n")

		listed := slices.ContainsFunc(harmless, func(l HarmlessLine) bool {
			return strings.HasPrefix(line, l.Prefix) &&
				(l.Argument == "" || slices.Contains(args, l.Argument))
		})
		if !listed && strings.TrimSpace(line) != "" {
			unlisted = append(unlisted, line)
		}
	}

	return strings.Join(unlisted, "\n")
}
