// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package golist reads the output of go list -json: one JSON object per
// package, as the go command writes it.
//
// It tells which packages and imports are a command's own, from its main module
// and any module a replace points at a directory, and which come with its
// dependencies, and which of a module's packages depend on a given one.
package golist

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// OwnImports returns what a command's own packages import, from the output of go
// list -deps -json: one JSON object per package. Its own packages are those of
// the main module and of any module a replace directive points at a directory,
// which is a module of the same repository, where a command may keep its
// commands apart from its main package. A dependency's imports are left out,
// so a library a command uses does not make its imports the command's own.
func OwnImports(listJSON string) ([]string, error) {
	var imports []string

	err := each(listJSON, func(pkg *listedPackage) {
		if pkg.own() {
			imports = append(imports, pkg.Imports...)
		}
	})
	if err != nil {
		return nil, err
	}

	return imports, nil
}

// A Package is one of a command's own packages: its import path, and the path
// of the module that holds it.
type Package struct {
	ImportPath string
	Module     string
}

// OwnPackages returns a command's own packages, from the output of go list
// -deps -json: those of the main module and of any module a replace directive
// points at a directory, as OwnImports counts them, each once. Listed with
// -test, a test variant counts as the package it varies, and a test's
// generated main and external test package, which nothing imports, are left
// out.
func OwnPackages(listJSON string) ([]Package, error) {
	var pkgs []Package

	err := each(listJSON, func(pkg *listedPackage) {
		importPath, _, _ := strings.Cut(pkg.ImportPath, " ")

		testMain := pkg.Name == "main" && strings.HasSuffix(importPath, ".test")
		if !pkg.own() || testMain || strings.HasSuffix(pkg.Name, "_test") {
			return
		}

		p := Package{ImportPath: importPath, Module: pkg.Module.Path}
		if !slices.Contains(pkgs, p) {
			pkgs = append(pkgs, p)
		}
	})
	if err != nil {
		return nil, err
	}

	return pkgs, nil
}

// Reaches returns, for each package of the main module, by its import path as
// go list -deps -json prints it, whether the package, or a package it depends
// on, directly or not, has an import path that is one of prefixes or lies below
// one. Listed with -test, a package's test variants are answered too.
func Reaches(listJSON string, prefixes ...string) (map[string]bool, error) {
	under := func(path string) bool {
		return slices.ContainsFunc(prefixes, func(p string) bool {
			return path == p || strings.HasPrefix(path, p+"/")
		})
	}
	reaches := map[string]bool{}

	err := each(listJSON, func(pkg *listedPackage) {
		if pkg.Module != nil && pkg.Module.Main {
			reaches[pkg.ImportPath] = under(pkg.ImportPath) || slices.ContainsFunc(pkg.Deps, under)
		}
	})
	if err != nil {
		return nil, err
	}

	return reaches, nil
}

// each calls fn with each package of listJSON, the output of go list -json, in
// the order go list printed them.
func each(listJSON string, fn func(*listedPackage)) error {
	dec := json.NewDecoder(strings.NewReader(listJSON))

	for {
		var pkg listedPackage

		err := dec.Decode(&pkg)
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read go list -json: %w", err)
		}

		fn(&pkg)
	}
}

// listedPackage is the part of a package go list -json prints that OwnImports,
// OwnPackages and Reaches read.
type listedPackage struct {
	ImportPath string `json:"ImportPath"`
	// Name is the package's name, such as main, or x_test for an external
	// test package.
	Name   string `json:"Name"`
	Module *struct {
		Path string `json:"Path"`
		Main bool   `json:"Main"`
		// Replace is the module that replaces this one: a directory, with no
		// Version, or another module at a version.
		Replace *struct {
			Version string `json:"Version"`
		} `json:"Replace"`
	} `json:"Module"`
	Imports []string `json:"Imports"`
	// Deps are the packages it depends on, directly or not, which go list
	// -deps fills in.
	Deps []string `json:"Deps"`
}

// own reports whether p is a package of the main module or of a module replaced
// by a directory.
func (p *listedPackage) own() bool {
	m := p.Module

	return m != nil && (m.Main || m.Replace != nil && m.Replace.Version == "")
}
