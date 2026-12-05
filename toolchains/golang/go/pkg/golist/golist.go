// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package golist reads the output of go list -json: one JSON object per
// package, as the go command writes it.
package golist

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// OwnImports returns what a command's own packages import, from the output of go
// list -deps -json: one JSON object per package. Its own packages are those of
// the main module and of any module a replace directive points at a directory,
// which is a module of the same repository, where a command may keep its
// commands apart from its main package. A dependency's imports are left out,
// so a library a command uses does not make its imports the command's own.
func OwnImports(listJSON string) ([]string, error) {
	dec := json.NewDecoder(strings.NewReader(listJSON))
	var imports []string
	for {
		var pkg listedPackage
		err := dec.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			return imports, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read go list -json: %w", err)
		}
		if pkg.own() {
			imports = append(imports, pkg.Imports...)
		}
	}
}

// listedPackage is the part of a package go list -json prints that OwnImports
// reads.
type listedPackage struct {
	Module *struct {
		Main bool `json:"Main"`
		// Replace is the module that replaces this one: a directory, with no
		// Version, or another module at a version.
		Replace *struct {
			Version string `json:"Version"`
		} `json:"Replace"`
	} `json:"Module"`
	Imports []string `json:"Imports"`
}

// own reports whether p is a package of the main module or of a module replaced
// by a directory.
func (p *listedPackage) own() bool {
	m := p.Module
	return m != nil && (m.Main || m.Replace != nil && m.Replace.Version == "")
}
