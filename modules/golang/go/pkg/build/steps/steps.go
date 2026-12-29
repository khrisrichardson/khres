// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package steps says which go commands build a Go command from source, for
// whatever runs them. What runs them in different places from one definition
// builds the same binary.
package steps

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Build is a build of one Go command.
type Build struct {
	// Package is the main package, relative to the directory of its go.mod.
	Package string
	// Floors is the version to raise a Go module the build uses to, by module
	// path. go get sets each version as given, so one below what the build uses
	// lowers it.
	Floors map[string]string
	// Variables is the value to give a string variable of the command, by its
	// import path and name, such as example.com/widget/version.Number, as a
	// project's own build sets its version.
	Variables map[string]string
	// Symbols keeps the binary's symbol table and debug information, which the
	// build otherwise drops.
	Symbols bool
}

// Commands returns what builds b in its module's directory and writes the
// binary to output: one go get of every floor, so that go settles them
// together, when it has any, then go build. That go get names the package too.
// Of the floors alone, it would leave out of go.sum the sum of the go.mod of a
// module that a raised one newly needs, which go build then fails on.
//
// The build trims the paths of the source, the module cache and the toolchain,
// so the binary does not depend on where it was built.
func (b *Build) Commands(output string) [][]string {
	build := []string{"go", "build", "-trimpath", "-o", output}
	if flags := b.linker(); len(flags) > 0 {
		build = append(build, "-ldflags="+strings.Join(flags, " "))
	}

	build = append(build, b.Package)
	if len(b.Floors) == 0 {
		return [][]string{build}
	}

	get := []string{"go", "get"}
	for _, module := range slices.Sorted(maps.Keys(b.Floors)) {
		get = append(get, module+"@"+b.Floors[module])
	}

	return [][]string{append(get, b.Package), build}
}

// linker returns the flags b gives Go's linker.
func (b *Build) linker() []string {
	var flags []string
	if !b.Symbols {
		flags = append(flags, "-s")
	}

	for _, name := range slices.Sorted(maps.Keys(b.Variables)) {
		flags = append(flags, "-X", quoted(name+"="+b.Variables[name]))
	}

	return flags
}

// quoted returns flag as go build reads it from -ldflags, which splits them at
// spaces that no quotes hold, and has no escape. It leaves a flag with both
// quotes for go build to refuse.
func quoted(flag string) string {
	switch {
	case !strings.ContainsAny(flag, " \t\r\n'\""):
		return flag
	case strings.Contains(flag, "'"):
		return `"` + flag + `"`
	}

	return "'" + flag + "'"
}

// errFlags marks linker flags that go build could not have been given.
var errFlags = errors.New("not the linker flags of a build")

// Variables returns the string variables that ldflags, the -ldflags a build was
// given, sets, by their import path and name, as Build's Variables. A binary
// built without -trimpath records them.
func Variables(ldflags string) (map[string]string, error) {
	flags, err := split(ldflags)
	if err != nil {
		return nil, err
	}

	variables := map[string]string{}

	for len(flags) > 0 {
		// The linker takes a flag with one dash or two, and its value after an equals
		// sign or as the next argument.
		flag, value, joined := strings.Cut(strings.TrimPrefix(flags[0], "-"), "=")
		flags = flags[1:]

		if strings.TrimPrefix(flag, "-") != "X" {
			continue
		}

		if !joined {
			if len(flags) == 0 {
				return nil, fmt.Errorf("%w: %q ends with -X", errFlags, ldflags)
			}

			value, flags = flags[0], flags[1:]
		}

		name, value, ok := strings.Cut(value, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("%w: -X %s sets no variable", errFlags, name)
		}

		variables[name] = value
	}

	return variables, nil
}

// split returns the arguments of flags as go build splits them: at spaces, but for
// those of an argument that begins with a quote, which ends at the next one.
func split(flags string) ([]string, error) {
	const spaces = " \t\r\n"

	var arguments []string

	for rest := strings.TrimLeft(flags, spaces); rest != ""; rest = strings.TrimLeft(rest, spaces) {
		if quote := rest[:1]; quote == "'" || quote == `"` {
			argument, after, ok := strings.Cut(rest[1:], quote)
			if !ok {
				return nil, fmt.Errorf("%w: %q leaves a quote open", errFlags, flags)
			}

			arguments, rest = append(arguments, argument), after

			continue
		}

		end := strings.IndexAny(rest, spaces)
		if end < 0 {
			end = len(rest)
		}

		arguments, rest = append(arguments, rest[:end]), rest[end:]
	}

	return arguments, nil
}
