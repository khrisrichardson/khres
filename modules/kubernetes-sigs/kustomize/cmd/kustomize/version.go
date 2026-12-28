// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"dagger.io/dagger/core"
	packageurl "github.com/package-url/packageurl-go"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"dagger/kustomize/internal/dagger"
)

// The versions syft and Go's build info give a module built from a directory
// with no version control: the SBOM's and the CBOM's.
const (
	spdxUnknown = "UNKNOWN"
	goDevel     = "(devel)"
)

// modulePaths returns the module paths of the repository's modules the function
// is built from, read from their go.mod files.
func (f *KrmFunction) modulePaths(ctx context.Context) ([]string, error) {
	paths := make([]string, 0, len(f.Modules))
	for _, mod := range f.Modules {
		file := path.Join(mod, "go.mod")

		contents, err := f.Repo.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		p := modfile.ModulePath([]byte(contents))
		if p == "" {
			return nil, fmt.Errorf("%s names no module", file)
		}

		paths = append(paths, p)
	}

	return paths, nil
}

// checkVersion fails unless version is a Go module version, such as the
// pseudo-version Go gives a commit with no tag.
func checkVersion(version string) error {
	if err := module.Check("example.com/m", version); err != nil {
		return fmt.Errorf("version %q: want a Go module version, such as a pseudo-version: %w",
			version, err)
	}

	return nil
}

// stampSPDX returns the SPDX document doc with version in place of the unknown
// version of each package that is one of the workspace's modules, and in its
// package URL.
func stampSPDX(doc []byte, modules []string, version string) ([]byte, error) {
	d, err := decode(doc)
	if err != nil {
		return nil, fmt.Errorf("read the SPDX document: %w", err)
	}

	packages, _ := d["packages"].([]any)
	for _, p := range packages {
		pkg, ok := p.(map[string]any)
		if !ok || pkg["versionInfo"] != spdxUnknown || !ownModule(pkg["name"], modules) {
			continue
		}

		pkg["versionInfo"] = version

		refs, _ := pkg["externalRefs"].([]any)
		for _, r := range refs {
			ref, ok := r.(map[string]any)
			if !ok || ref["referenceType"] != "purl" {
				continue
			}

			locator, _ := ref["referenceLocator"].(string)

			purl, purlErr := packageurl.FromString(locator)
			if purlErr != nil {
				return nil, fmt.Errorf("package %v: %w", pkg["name"], purlErr)
			}

			purl.Version = version
			ref["referenceLocator"] = purl.ToString()
		}
	}

	encoded, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the document: %w", err)
	}

	return encoded, nil
}

// decode reads the JSON object doc, keeping its numbers as they are written.
func decode(doc []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()

	var d map[string]any
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("read the document: %w", err)
	}

	return d, nil
}

// stampCycloneDX returns the CycloneDX document doc with version in place of
// the (devel) version of each component that is one of the workspace's
// modules, or a package in one, such as the function's main package.
func stampCycloneDX(doc []byte, modules []string, version string) ([]byte, error) {
	d, err := decode(doc)
	if err != nil {
		return nil, fmt.Errorf("read the CycloneDX document: %w", err)
	}

	var stamp func(any)

	stamp = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if v["version"] == goDevel && ownPackage(v["name"], modules) {
				v["version"] = version
			}

			for _, child := range v {
				stamp(child)
			}
		case []any:
			for _, child := range v {
				stamp(child)
			}
		}
	}
	stamp(d)

	encoded, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode the document: %w", err)
	}

	return encoded, nil
}

// ownModule reports whether name is one of modules.
func ownModule(name any, modules []string) bool {
	s, _ := name.(string)

	return slices.Contains(modules, s)
}

// ownPackage reports whether name is one of modules or a package in one.
func ownPackage(name any, modules []string) bool {
	s, _ := name.(string)
	for _, m := range modules {
		if s == m || strings.HasPrefix(s, m+"/") {
			return true
		}
	}

	return false
}

// stamped returns file, a JSON document, with version given its workspace
// modules by stamp, or file itself when version is empty.
func (f *KrmFunction) stamped(
	ctx context.Context, file *dagger.File, version string,
	stamp func([]byte, []string, string) ([]byte, error),
) (*dagger.File, error) {
	if version == "" {
		return file, nil
	}

	if err := checkVersion(version); err != nil {
		return nil, err
	}

	modules, err := f.modulePaths(ctx)
	if err != nil {
		return nil, err
	}

	contents, err := file.Contents(ctx)
	if err != nil {
		return nil, err
	}

	out, err := stamp([]byte(contents), modules, version)
	if err != nil {
		return nil, err
	}

	name, err := file.Name(ctx)
	if err != nil {
		return nil, err
	}

	return core.NewDirectory().WithNewFile(name, string(out)+"\n").File(name), nil
}
