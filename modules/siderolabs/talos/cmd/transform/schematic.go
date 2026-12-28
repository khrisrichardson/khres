// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	pathpkg "path"
	"regexp"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/crane"
	"github.com/siderolabs/image-factory/pkg/schematic"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	attributesdirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/git/attributes/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/modules/siderolabs/talos/pkg/fleet"

	"dagger/talos-transform/internal/dagger"
)

// factoryRef matches a reference to an Image Factory image up to its schematic
// ID: the host, the image or download path, and the ID.
var factoryRef = regexp.MustCompile(`factory\.talos\.dev/[a-z0-9-]+/[0-9a-f]{64}`)

// schematicSetter is the setter of a schematic ID: ${schematic.yaml}, whose
// value is derived from the nearest schematic, whatever its file is named.
const schematicSetter = fleet.Schematic

// digestSetter is the setter of the digest of the Image Factory image a value
// names by its schematic ID and tag: ${schematic.yaml@digest}.
const digestSetter = schematicSetter + "@digest"

// schematicFiles is what Schematic reads, the YAML, schematics among it, and
// .gitattributes, which says which is generated, and writes: the values of the
// setters that name a schematic. The digests it fetches are fixed by the
// schematic and the release, so only a change here changes what it writes.
var schematicFiles = declaration.Files{
	Inputs: slices.Concat(declaration.YAMLFiles, []string{declaration.AttributesFiles}),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: declaration.YAMLFiles,
		Part: khrespins.FileSetters(fleet.Schematic),
	}},
}

// Schematic writes each Image Factory schematic's ID into its images' setters.
//
// Image Factory names an image by the ID of the schematic it is built from, as
// in factory.talos.dev/metal-installer/<id>:v1.14.7, and the ID is the sha256
// of the schematic's canonical YAML. So a reference to an Image Factory image
// writes its ID with a ${schematic.yaml} setter, as in
// factory.talos.dev/metal-installer/${schematic.yaml}:${<talos>}, and Schematic
// writes it: the ID of the nearest schematic at or above the file, a YAML file
// of Image Factory's schema whatever its name, computed with Image Factory's
// own schematic package, keeping the other setters' values. A schematic is
// written down, and its ID is never copied by hand: an Image Factory reference
// whose template does not derive its ID fails, as do a setter with no
// schematic above it, a directory with two, and a schematic Image Factory
// would refuse. A reference can be pinned by digest too, as
// factory.talos.dev/metal-installer/${schematic.yaml}:${<talos>}@${schematic.yaml@digest},
// and Schematic writes the digest Image Factory serves for the reference the
// rest of the value names, so a node installs the image the workspace checked.
// Its stale check fails when an ID differs from its schematic's, or a digest
// from Image Factory's.
// +generate
// +cache="session"
func (*TalosTransform) Schematic(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, schematicFiles, &cs, &err)

	src := schematicFiles.Source(ws)

	files, err := schematicSetters(ctx, src)
	if err != nil {
		return nil, err
	}

	ids := map[string]string{}

	out := src
	for _, file := range files {
		path, err := nearestSchematic(ctx, src, pathpkg.Dir(file))
		if err != nil {
			return nil, fmt.Errorf("%s sets ${%s}: %w", file, schematicSetter, err)
		}

		id, ok := ids[path]
		if !ok {
			if id, err = readSchematicID(ctx, src, path); err != nil {
				return nil, err
			}

			ids[path] = id
		}

		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		written, err := withSchematic(contents, id)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		written, err = withDigests(written, func(ref string) (string, error) {
			return crane.Digest(ref, crane.WithContext(ctx))
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if written != contents {
			out = out.WithNewFile(file, written)
		}
	}

	return out.Changes(src), nil
}

// schematicSetters returns the authored YAML files that set ${schematic.yaml},
// failing on a reference to an Image Factory image on a line whose template
// does not derive its schematic ID. A comment may name either.
func schematicSetters(ctx context.Context, src *dagger.Directory) ([]string, error) {
	authored, err := attributesdirectory.WithoutGenerated(ctx, src)
	if err != nil {
		return nil, err
	}

	var files []string

	for _, query := range []struct {
		pattern string
		literal bool
	}{{"${" + schematicSetter + "}", true}, {factoryRef.String(), false}} {
		hits, err := authored.Search(ctx, query.pattern, dagger.DirectorySearchOpts{
			Globs: []string{"**/*.yaml"}, Literal: query.literal,
		})
		if err != nil {
			return nil, fmt.Errorf("find schematic IDs: %w", err)
		}

		for i := range hits {
			file, err := hits[i].FilePath(ctx)
			if err != nil {
				return nil, err
			}

			lines, err := hits[i].MatchedLines(ctx)
			if err != nil {
				return nil, err
			}

			for line := range strings.Lines(lines) {
				if !strings.HasPrefix(strings.TrimSpace(line), "#") && !derivesSchematic(line) {
					return nil, fmt.Errorf("%s: an Image Factory reference whose schematic ID "+
						"no ${%s} setter derives: %s", file, schematicSetter, strings.TrimSpace(line))
				}
			}

			if !slices.Contains(files, file) {
				files = append(files, file)
			}
		}
	}

	slices.Sort(files)

	return files, nil
}

// derivesSchematic reports whether line is a pin with a ${schematic.yaml} setter.
func derivesSchematic(line string) bool {
	pins, ok := khrespins.Parse(line)

	return ok && slices.ContainsFunc(pins, func(p khrespins.Pin) bool {
		return p.Setter == schematicSetter
	})
}

// readSchematicID returns the ID Image Factory gives the schematic at path in src.
func readSchematicID(ctx context.Context, src *dagger.Directory, path string) (string, error) {
	contents, err := src.File(path).Contents(ctx)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}

	id, err := schematicID(contents)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}

	return id, nil
}

// schematicID returns the ID Image Factory gives the schematic in contents,
// failing on a schematic it would refuse.
func schematicID(contents string) (string, error) {
	s, err := schematic.Unmarshal([]byte(contents))
	if err != nil {
		return "", fmt.Errorf("read the schematic: %w", err)
	}

	if invalid := s.Validate(false); invalid != nil {
		return "", fmt.Errorf("check the schematic: %w", invalid)
	}

	id, err := s.ID()
	if err != nil {
		return "", fmt.Errorf("take the schematic's ID: %w", err)
	}

	return id, nil
}

// withSchematic returns a YAML file with every value whose template sets
// ${schematic.yaml} written with id there, the other setters keeping their
// values, in place, in the scalar's own style.
func withSchematic(contents, id string) (string, error) {
	out, _, err := setters.Default.Write(contents, map[string]string{schematicSetter: id})

	return out, err
}

// withDigests returns a YAML file with every value whose template sets
// ${schematic.yaml@digest} written with the digest resolve returns for the
// reference the rest of the value names, its tag included, in place.
func withDigests(contents string, resolve func(ref string) (string, error)) (string, error) {
	var out strings.Builder

	for line := range strings.Lines(contents) {
		pins, ok := khrespins.Parse(line)
		if !ok || !slices.ContainsFunc(pins, func(p khrespins.Pin) bool {
			return p.Setter == digestSetter
		}) {
			out.WriteString(line)

			continue
		}

		value := pins[0].Value
		ref, _, _ := strings.Cut(value, "@")

		digest, err := resolve(ref)
		if err != nil {
			return "", fmt.Errorf("the digest of %s: %w", ref, err)
		}

		values, ok := setters.Values(pins[0].Template, value)
		if !ok {
			return "", fmt.Errorf("%q is not what %s writes", value, pins[0].Template)
		}

		values[digestSetter] = digest
		written, _ := setters.Render(pins[0].Template, values)
		out.WriteString(strings.Replace(line, value, written, 1))
	}

	return out.String(), nil
}

// nearestSchematic returns the Image Factory schematic nearest dir: the one
// file of the first directory at or above dir that holds one, as
// fleet.IsSchematic tells it by its schema, whatever it is named. It fails
// when none is, and when that directory holds two.
func nearestSchematic(ctx context.Context, src *dagger.Directory, dir string) (string, error) {
	for {
		var found []string

		for _, pattern := range []string{"*.yaml", "*.yml"} {
			files, err := src.Directory(dir).Glob(ctx, pattern)
			if err != nil {
				return "", err
			}

			for _, file := range files {
				file = pathpkg.Join(dir, file)

				contents, err := src.File(file).Contents(ctx)
				if err != nil {
					return "", fmt.Errorf("read %s: %w", file, err)
				}

				if fleet.IsSchematic(contents) {
					found = append(found, file)
				}
			}
		}

		switch len(found) {
		case 0:
		case 1:
			return found[0], nil
		default:
			return "", fmt.Errorf("%s holds the schematics %s; keep one to a directory",
				dir, strings.Join(found, ", "))
		}

		if dir == "." || dir == "/" {
			return "", errors.New("no Image Factory schematic is at or above it")
		}

		dir = pathpkg.Dir(dir)
	}
}
