// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package kustomization reads what a kustomization names of other files and
// directories, as kustomize reads it, so whatever follows a kustomization's
// references, a check or a transformer, finds the same ones. It registers
// References with the engine's discovery, so a Files that reads it reads what
// the workspace's kustomizations build from, and BuiltElsewhere, the
// kustomizations another tool builds, which kustomize-validate's setting in
// dagger.toml names.
//
// It rests on the engine's discovery and tree packages, and its reader of
// dagger.toml, and reads a tree.Tree, with no Dagger in it.
package kustomization

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Files are the names kustomize reads a kustomization from.
var Files = []string{"kustomization.yaml", "kustomization.yml", "Kustomization"}

// Kustomization is what a kustomization names of other files and directories:
// the resources, components and deprecated bases it builds on, and the
// generators, transformers and validators it runs.
type Kustomization struct {
	Resources    []string `yaml:"resources"`
	Bases        []string `yaml:"bases"`
	Components   []string `yaml:"components"`
	Generators   []string `yaml:"generators"`
	Transformers []string `yaml:"transformers"`
	Validators   []string `yaml:"validators"`
}

// Parse returns what the kustomization in contents names.
func Parse(contents string) (Kustomization, error) {
	var k Kustomization

	// Lenient: kustomize owns a kustomization's keys; this reads only those naming files.
	if err := yaml.Unmarshal([]byte(contents), &k); err != nil {
		return Kustomization{}, fmt.Errorf("read the kustomization: %w", err)
	}

	return k, nil
}

// Dirs returns the directories the kustomization, in dir, builds on: each
// resource, component and base that is neither a YAML file nor remote, joined
// to dir.
func (k *Kustomization) Dirs(dir string) []string {
	var dirs []string

	for _, r := range slices.Concat(k.Resources, k.Components, k.Bases) {
		if !local(r) || isYAML(r) {
			continue
		}

		dirs = append(dirs, path.Join(dir, r))
	}

	return dirs
}

// Plugins returns the files the kustomization, in dir, names as generators,
// transformers or validators, joined to dir: the configurations of the KRM
// functions it runs.
func (k *Kustomization) Plugins(dir string) []string {
	var files []string

	for _, p := range slices.Concat(k.Generators, k.Transformers, k.Validators) {
		if local(p) && isYAML(p) {
			files = append(files, path.Join(dir, p))
		}
	}

	return files
}

// Named returns every file and directory of the workspace the kustomization,
// in dir, names, joined to dir: what Dirs and Plugins return, and the YAML
// files among its resources.
func (k *Kustomization) Named(dir string) []string {
	var named []string

	for _, e := range slices.Concat(k.Resources, k.Components, k.Bases,
		k.Generators, k.Transformers, k.Validators) {
		if local(e) {
			named = append(named, path.Join(dir, e))
		}
	}

	return named
}

// local reports whether a kustomization entry names a path in the workspace,
// not a remote one in a form kustomize fetches: a URL with a scheme, an SCP-like
// git@host:, a go-getter git::, one with a ?ref= or a // before a
// subdirectory, or one whose first element is a host followed by a path, as in
// github.com/org/repo/path.
func local(entry string) bool {
	if strings.Contains(entry, "://") || strings.HasPrefix(entry, "git@") ||
		strings.HasPrefix(entry, "git::") || strings.Contains(entry, "?ref=") ||
		strings.Contains(entry, "//") {
		return false
	}

	first, _, nested := strings.Cut(entry, "/")

	return !nested || first == "." || first == ".." || !strings.Contains(first, ".")
}

// isYAML reports whether a kustomization entry names a YAML file.
func isYAML(entry string) bool {
	return strings.HasSuffix(entry, ".yaml") || strings.HasSuffix(entry, ".yml")
}
