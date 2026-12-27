// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// Packages returns the packages of one kind that env, the contents of an
// env.yaml, pins, as a map of each package's name to the version its setter
// writes. A module names each package once, in its setter, so what it installs
// is read from there.
//
// keep says which package a setter pins: its name, and whether the setter
// pins a package of the kind at all; a setter it does not keep is left alone.
// An error from keep is a setter of the kind that cannot be read.
//
// It fails on a line that names a setter in a form it cannot read, on a kept
// setter that names no package or pins no version, or one with a space in it,
// and on a package pinned twice, since a pin read wrong installs the wrong
// package; and with none when env pins no package of the kind, since a module
// that installs what env pins would then install nothing. Its errors do not name
// the file, which the caller knows: InEnv names the running module's.
func Packages(
	env []byte,
	keep func(setter string) (name string, ok bool, err error),
	none error,
) (map[string]string, error) {
	pins := map[string]string{}

	for line := range strings.Lines(string(env)) {
		if !strings.Contains(line, setters.Default.Search()) {
			continue
		}

		ps, ok := Parse(line)
		if !ok {
			return nil, fmt.Errorf("a pin that cannot be read: %s", strings.TrimSpace(line))
		}

		for _, p := range ps {
			name, kept, err := keep(p.Setter)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p.Key, err)
			}

			if !kept {
				continue
			}

			if !oneWord(name) || !oneWord(p.Pinned()) {
				return nil, fmt.Errorf("%s: ${%s} pins %q: want a package name and its version, "+
					"with no space in either", p.Key, p.Setter, p.Pinned())
			}

			if _, twice := pins[name]; twice {
				return nil, fmt.Errorf("%s: %s is pinned twice", p.Key, name)
			}

			pins[name] = p.Pinned()
		}
	}

	if len(pins) == 0 {
		return nil, none
	}

	return pins, nil
}

// oneWord reports whether s is not empty and has no space in it, as a package's
// name and an exact version are.
func oneWord(s string) bool { return s != "" && !strings.ContainsFunc(s, unicode.IsSpace) }
