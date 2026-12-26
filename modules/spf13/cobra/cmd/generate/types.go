// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// typeBinding matches a type the tool's record sets for a flag: the command's
// verbs, if any, then --name=Type, and :ENV for a Secret set in a variable,
// such as "sign --key=Secret" or "--token=Secret:GITHUB_TOKEN". None is no type:
// the bindings leave the flag out.
var typeBinding = regexp.MustCompile(
	`^(?:(\S+(?: \S+)*) )?--(\w[\w.-]*)=(String|File|Directory|Secret|None)(?::(\w+))?$`)

// The types a tool's record sets for a flag, by their Dagger names.
const (
	typeString    = "String"
	typeFile      = "File"
	typeDirectory = "Directory"
	typeSecretSet = "Secret"
	typeNone      = "None"
)

// A typeSet is a type the tool's record sets for the flag Name of the command
// Command, or of every command with it when Command is "".
type typeSet struct {
	Command, Name, Type, Env string
}

// parseTypes returns the types the tool's record sets, from their bindings.
func parseTypes(bindings []string) ([]typeSet, error) {
	out := make([]typeSet, 0, len(bindings))

	for _, b := range bindings {
		m := typeBinding.FindStringSubmatch(b)
		if m == nil {
			return nil, fmt.Errorf("type %q: want [verbs ]--flag=String|File|Directory|Secret|None[:ENV]", b)
		}

		if m[4] != "" && m[3] != typeSecretSet {
			return nil, fmt.Errorf("type %q: only a Secret is set in a variable", b)
		}

		out = append(out, typeSet{Command: m[1], Name: m[2], Type: m[3], Env: m[4]})
	}

	return out, nil
}

// applyTypes sets on the flags of cmds the types the tool's record sets, which
// win over what the tool's help and completion say, and fails for a type of a
// flag no command of bin has, which the record names wrong or the tool dropped.
func applyTypes(bin string, cmds []command, sets []typeSet) error {
	var errs []error

	for _, s := range sets {
		found := false

		for i := range cmds {
			c := &cmds[i]
			if s.Command != "" && strings.Join(c.Path, " ") != s.Command {
				continue
			}

			for j := range c.Flags {
				f := &c.Flags[j]
				if f.Name != s.Name {
					continue
				}

				found = true

				if err := setType(f, s); err != nil {
					errs = append(errs, fmt.Errorf("%s %s: %w", bin, c.Path, err))
				}
			}
		}

		if !found {
			errs = append(errs, fmt.Errorf("the record types --%s of %q, which %s has not",
				s.Name, s.Command, bin))
		}
	}

	return errors.Join(errs...)
}

// setType sets f to the type s sets: text, a File, a Directory, a Secret set in
// a variable or, with none, mounted as a file whose path the flag takes, or
// None, which leaves the flag out. A list of secrets is refused, since one variable holds one.
func setType(f *flag, s typeSet) error {
	f.LeftOut, f.Env = false, ""

	switch s.Type {
	case typeNone:
		f.LeftOut = true
	case typeString:
		if f.Kind != kindString && f.Kind != kindStrings {
			f.Default, f.Values = "", nil
		}

		f.Kind = kindString
		if f.Many {
			f.Kind = kindStrings
		}
	case typeFile:
		f.Kind, f.Default, f.Values = kindFile, "", nil
	case typeDirectory:
		f.Kind, f.Default, f.Values = kindDirectory, "", nil
	default:
		if f.Many {
			return fmt.Errorf("--%s takes a list, and a Secret holds one value", f.Name)
		}

		f.Kind, f.Env, f.Default, f.Values = kindSecret, s.Env, "", nil
	}

	return nil
}
