// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requirements

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

// Versions are what Go lists of a module.
type Versions struct {
	// Listed are its versions, but for the ones its authors withdrew and, once it is a
	// module, the ones from before.
	Listed []string
	// Err is why Go could not list them, or nil.
	Err error
}

// NewerThan returns the versions of v newer than version, in order.
func (v *Versions) NewerThan(version string) []string {
	return slices.DeleteFunc(slices.Clone(v.Listed), func(listed string) bool {
		return semver.Compare(listed, version) <= 0
	})
}

// Has reports whether version is one of v.
func (v *Versions) Has(version string) bool {
	return slices.Contains(v.Listed, version)
}

// ReadVersions returns what listed, the output of go list -m -e -versions -json, says of
// each module, by its path.
func ReadVersions(listed string) (map[string]*Versions, error) {
	of := map[string]*Versions{}

	for from := json.NewDecoder(strings.NewReader(listed)); ; {
		var module struct {
			Path     string   `json:"Path"`
			Versions []string `json:"Versions"`
			Error    *struct {
				Err string `json:"Err"`
			} `json:"Error"`
		}

		err := from.Decode(&module)
		if errors.Is(err, io.EOF) {
			return of, nil
		}

		if err != nil {
			return nil, fmt.Errorf("read what go list says of the modules: %w", err)
		}

		versions := &Versions{Listed: module.Versions}
		if module.Error != nil {
			versions.Err = errors.New(module.Error.Err)
		}

		of[module.Path] = versions
	}
}
