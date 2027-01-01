// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"path"
	"slices"
	"strings"
)

// format is a kind of file that a pin is read in.
type format struct {
	// files match the names of its files, or a directory's name and a file's where one has a
	// slash, and but those of them that are of another kind.
	files, but []string
	// pins reads the pins of a file, and values the strings that may be one without a marker.
	pins   func(contents string) ([]held, error)
	values func(contents string) ([]Value, error)
	// above is whether a marker has a line of its own, above its value.
	above bool
}

// formats are the kinds of file that are read, no two of which have a file in common.
var formats = []format{
	{files: []string{"*.yaml", "*.yml"}, pins: readYAML, values: yamlValues},
	{files: []string{"*.go"}, pins: readGo, values: goStrings},
	{files: []string{"*.toml"}, pins: readTOML, values: tomlStrings},
	{files: []string{"*.sh", "*.bash"}, pins: readShell, values: shellStrings},
	{
		files: []string{
			"Dockerfile", "Dockerfile.*", "*.Dockerfile", "*.dockerfile",
			"Containerfile", "Containerfile.*",
		},
		// What a build leaves out is listed in a file whose name starts with its own.
		but:  []string{"*.dockerignore"},
		pins: readDockerfile, values: dockerfileStrings, above: true,
	},
	// HCL's own, and those of Terraform and OpenTofu.
	{
		files: []string{"*.hcl", "*.tf", "*.tofu", "*.tfvars"},
		pins:  readHCL, values: hclStrings,
	},
	// A unit of systemd: a service, what Podman makes services of, and what is added to either.
	{
		files: []string{
			"*.service", "*.container", "*.image", "*.build", "*.volume", "*.network", "*.pod",
			"*.kube", "*.service.d/*.conf", "*.container.d/*.conf",
		},
		pins: readUnit, values: unitStrings, above: true,
	},
}

// formatOf returns the kind that file is of, by its name, and false for one that no pin is
// read in.
func formatOf(file string) (format, bool) {
	at := slices.IndexFunc(formats, func(f format) bool {
		return named(file, f.files) && !named(file, f.but)
	})
	if at < 0 {
		return format{}, false
	}

	return formats[at], true
}

// named reports whether one of patterns matches the name of file, or that of its directory
// and its own.
func named(file string, patterns []string) bool {
	name := path.Base(file)
	within := path.Join(path.Base(path.Dir(file)), name)

	return slices.ContainsFunc(patterns, func(pattern string) bool {
		of := name
		if strings.Contains(pattern, "/") {
			of = within
		}

		matched, err := path.Match(pattern, of)

		return err == nil && matched
	})
}

// Reads reports whether file is of a kind that Read reads, by its name.
func Reads(file string) bool {
	_, ok := formatOf(file)

	return ok
}

// Patterns returns the patterns of the files that Read reads, wherever they are.
func Patterns() []string {
	var out []string

	for i := range formats {
		for _, pattern := range formats[i].files {
			out = append(out, "**/"+pattern)
		}
	}

	return out
}
