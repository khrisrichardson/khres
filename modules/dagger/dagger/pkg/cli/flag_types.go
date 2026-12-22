// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The Dagger types a flag's argument may be set to.
const (
	TypeString    = "String"
	TypeFile      = "File"
	TypeDirectory = "Directory"
	TypeSecret    = "Secret"
)

// types are the Dagger types a flag's argument may be set to.
var types = []string{TypeString, TypeFile, TypeDirectory, TypeSecret}

// FlagType sets the Dagger type of one flag's argument, where what the CLI
// declares of it does not say, or says wrong: a private key the CLI reads from
// a file is a Secret, not a File, since a File's contents sit in the engine's
// cache, and a flag named like a secret that takes none is a String.
type FlagType struct {
	// Command is the subcommand, its verbs separated by spaces, such as "sign"
	// or "image cache-serve"; empty for every subcommand with the flag.
	Command string `yaml:"command,omitempty"`
	// Name is the flag's name, without its dashes, such as "key".
	Name string `yaml:"name"`
	// Type is the argument's Dagger type: String, File, Directory or Secret.
	Type string `yaml:"type"`
	// Env is the environment variable a Secret is set in, which the CLI reads
	// it from; a Secret with none is mounted as a file, whose path the flag
	// takes.
	Env string `yaml:"env,omitempty"`
}

// variable matches the name of an environment variable.
var variable = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// flagName matches a flag's name without its dashes.
var flagName = regexp.MustCompile(`^\w[\w.-]*$`)

// Valid fails unless f names a flag, by a name with no dashes before it, in a
// command of verbs separated by single spaces, typed as one of the Dagger
// types, with an environment variable only for a Secret.
func (f *FlagType) Valid() error {
	switch {
	case !flagName.MatchString(f.Name):
		return fmt.Errorf("flag %q: want its name without dashes", f.Name)
	case f.Command != strings.Join(strings.Fields(f.Command), " "):
		return fmt.Errorf("flag %s: command %q: want verbs separated by single spaces", f.Name, f.Command)
	case !slices.Contains(types, f.Type):
		return fmt.Errorf("flag %s: type %q: want one of %s", f.Name, f.Type, strings.Join(types, ", "))
	case f.Env != "" && f.Type != TypeSecret:
		return fmt.Errorf("flag %s: only a Secret is set in an environment variable", f.Name)
	case f.Env != "" && !variable.MatchString(f.Env):
		return fmt.Errorf("flag %s: env %q: want an environment variable's name", f.Name, f.Env)
	}

	return nil
}

// Binding returns f as a generator of bindings takes it, the command's verbs,
// then --name=Type, and :Env for a Secret set in a variable, such as "sign
// --key=Secret" or "--token=Secret:GITHUB_TOKEN".
func (f FlagType) Binding() string {
	b := "--" + f.Name + "=" + f.Type
	if f.Env != "" {
		b += ":" + f.Env
	}

	if f.Command == "" {
		return b
	}

	return f.Command + " " + b
}

// binding matches a flag type as Binding writes it: the command's verbs, if
// any, then --name=Type, and :Env.
var binding = regexp.MustCompile(`^(?:(\S+(?: \S+)*) )?--(\S+?)=([A-Za-z]+)(?::(\S+))?$`)

// ParseFlagTypes returns the flag types bindings write as Binding does, such as
// "sign --key=Secret", and fails unless they are valid together.
func ParseFlagTypes(bindings []string) ([]FlagType, error) {
	out := make([]FlagType, 0, len(bindings))

	for _, b := range bindings {
		m := binding.FindStringSubmatch(b)
		if m == nil {
			return nil, fmt.Errorf("flag type %q: want [verbs ]--flag=Type[:ENV]", b)
		}

		out = append(out, FlagType{Command: m[1], Name: m[2], Type: m[3], Env: m[4]})
	}

	return out, ValidFlagTypes(out)
}

// ValidFlagTypes fails unless each of flags is valid and sets a flag of a command
// no other sets.
func ValidFlagTypes(flags []FlagType) error {
	seen := map[string]bool{}

	var errs []error

	for i := range flags {
		f := &flags[i]
		if err := f.Valid(); err != nil {
			errs = append(errs, err)

			continue
		}

		key := f.Command + " --" + f.Name
		if seen[key] {
			errs = append(errs, fmt.Errorf("flag %s of %q: set twice", f.Name, f.Command))
		}

		seen[key] = true
	}

	return errors.Join(errs...)
}
