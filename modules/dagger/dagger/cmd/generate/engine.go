// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"go.yaml.in/yaml/v3"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	daggertoml "github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/toml"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/declaration"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/ownership/hold"
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"

	// Dagger's generated code in this package imports its own core.
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/fetch"

	"dagger/dagger-generate/internal/dagger"
)

const (
	// engineImage is the Dagger engine's image.
	engineImage = "registry.dagger.io/engine"
	// daggerAction is the workspace's GitHub Action that installs the Dagger
	// CLI.
	daggerAction = "./.github/actions/dagger"
	// versionSetter is the setter of the engine release dagger.toml targets.
	versionSetter = declaration.Config
	// digestSetter is the setter of that release's engine image digest: the
	// @digest of the image transformer's suffixes, of dagger.toml's release.
	digestSetter = "dagger.toml@digest"
	// cliSetter is the prefix of the setter of the SHA-256 of that release's
	// CLI archive for a platform, such as dagger.toml@linux/amd64.
	cliSetter = "dagger.toml@"
	// cliReleases is where Dagger publishes its CLI archives, and the
	// checksums of each release's, which its install script verifies.
	cliReleases = "https://dl.dagger.io/dagger/releases/"
	// maxChecksums bounds a release's checksums.txt, a line per archive: one
	// longer fails rather than being read in part.
	maxChecksums = 1 << 20
)

// cliPlatforms are the platforms whose CLI archive a setter can pin.
var cliPlatforms = []string{"linux/amd64", "linux/arm64"}

// actionInputs are the inputs of daggerAction that a step pins: the release,
// its linux/amd64 archive's SHA-256, and its engine image by digest.
var actionInputs = []string{"version", "sha256", "engine"}

// engineFiles is what Engine reads, dagger.toml's release and the pins, and
// writes: the values of the setters that name dagger.toml. The release's
// digests it fetches are fixed by its version, so only a change here changes
// what it writes.
var engineFiles = declaration.Files{
	Inputs: slices.Concat([]string{declaration.Config}, khrespins.Patterns),
	Outputs: []declaration.Output{{
		Kind: declaration.Shared, Paths: declaration.YAMLFiles,
		Part: khrespins.FileSetters(declaration.Config),
	}},
}

// Engine pins every Dagger CLI and engine the workspace names to one release.
//
// That is the release dagger.toml's modules are generated for.
//
// The modules target the engine release that targetVersion in dagger.toml
// names, and a CLI and engine of another release may not speak to them. A
// value says it follows that release in its setter, as
// version: v1 # kpt-set: ${dagger.toml}, or
// registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest} for the
// engine image by digest, the one immutable reference, and Engine writes every
// value whose setter names them, in any YAML file of the workspace. A setter
// can also name the SHA-256 of the release's CLI archive for a platform, as
// ${dagger.toml@linux/amd64}, so an install verifies the archive against a
// checksum committed here rather than one fetched beside it. A workflow step
// that runs .github/actions/dagger takes the release, that SHA-256 and the
// engine image as inputs, and Engine fails on such a step whose inputs lack
// those setters. An upgrade is then one edit, to targetVersion. Dagger does not
// sign the engine image or the CLI, so the digests fix them without proving who
// built them. Its stale check fails when a pin names another release.
// +generate
func (*DaggerGenerate) Engine(
	ctx context.Context, ws *dagger.Workspace,
) (cs *dagger.Changeset, err error) {
	defer hold.Changes(ctx, engineFiles, &cs, &err)

	src := engineFiles.Source(ws)

	config, err := src.File(declaration.Config).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read dagger.toml: %w", err)
	}

	version, err := daggertoml.TargetVersion(config)
	if err != nil {
		return nil, err
	}

	values, err := releaseValues(ctx, version)
	if err != nil {
		return nil, err
	}

	files, err := pinnedFiles(ctx, src)
	if err != nil {
		return nil, err
	}

	out := src
	for _, file := range files {
		contents, err := src.File(file).Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}

		pinned, err := pinEngine(contents, values)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		out = out.WithNewFile(file, pinned)
	}

	return out.Changes(src), nil
}

// releaseValues returns the value of every setter that names the Dagger
// release version: the version, its engine image's digest, as the registry
// reports it, and its CLI archive's SHA-256 for each platform, as the
// release's checksums list them.
func releaseValues(ctx context.Context, version string) (map[string]string, error) {
	ref, err := name.ParseReference(engineImage + ":" + version)
	if err != nil {
		return nil, err
	}

	desc, err := remote.Head(ref, remote.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", ref, err)
	}

	values := map[string]string{versionSetter: version, digestSetter: desc.Digest.String()}
	url := cliReleases + strings.TrimPrefix(version, "v") + "/checksums.txt"

	checksums, _, err := fetch.Get(ctx, nil, url, nil, maxChecksums)
	if err != nil {
		return nil, err
	}

	for _, platform := range cliPlatforms {
		sum, err := cliChecksum(string(checksums), version, platform)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", url, err)
		}

		values[cliSetter+platform] = sum
	}

	return values, nil
}

// cliChecksum returns the SHA-256 that checksums, a release's checksums.txt,
// lists for the CLI archive of version for platform.
func cliChecksum(checksums, version, platform string) (string, error) {
	archive := "dagger_" + version + "_" + strings.ReplaceAll(platform, "/", "_") + ".tar.gz"
	for line := range strings.Lines(checksums) {
		if sum, file, ok := strings.Cut(strings.TrimSpace(line), "  "); ok && file == archive {
			if len(sum) != sha256.Size*2 {
				return "", fmt.Errorf("%s has no SHA-256: %q", archive, sum)
			}

			return sum, nil
		}
	}

	return "", fmt.Errorf("lists no %s", archive)
}

// pinnedFiles returns the workspace's YAML files with a value whose setter
// names dagger.toml, and every workflow, since a workflow that runs the Dagger
// action must pin it so.
func pinnedFiles(ctx context.Context, src *dagger.Directory) ([]string, error) {
	pins, err := khrespins.Read(ctx, directory.Tree{Directory: src})
	if err != nil {
		return nil, err
	}

	var files []string
	for i := range pins {
		if strings.HasPrefix(pins[i].Setter, versionSetter) && !slices.Contains(files, pins[i].File) {
			files = append(files, pins[i].File)
		}
	}
	// GitHub runs the workflows with these two extensions, and no others.
	for _, pattern := range []string{".github/workflows/*.yaml", ".github/workflows/*.yml"} {
		found, err := src.Glob(ctx, pattern)
		if err != nil {
			return nil, err
		}

		for _, f := range found {
			if !slices.Contains(files, f) {
				files = append(files, f)
			}
		}
	}

	slices.Sort(files)

	return files, nil
}

// pinEngine returns a YAML file with every value whose setter names dagger.toml
// written from values. In a workflow, every step that runs the Dagger action
// must set its inputs that way: a value Engine keeps that no setter shows is
// derived would read as one written by hand. Only those values
// change, in place: the rest of the file stays as written.
func pinEngine(file string, values map[string]string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(file), &doc); err != nil {
		return "", err
	}

	out, written, err := setters.Default.Write(file, values)
	if err != nil {
		return "", err
	}

	if len(doc.Content) == 0 {
		return out, nil
	}

	inputs, err := daggerInputs(doc.Content[0])
	if err != nil || len(inputs) == 0 {
		return out, err
	}

	for _, n := range inputs {
		if !slices.Contains(written, n.Line) {
			return "", fmt.Errorf("line %d: %q has no ${%s} setter, so nothing shows it is derived",
				n.Line, n.Value, versionSetter)
		}
	}

	return out, nil
}

// daggerInputs returns the scalar of each of actionInputs of every step under
// node that runs the Dagger action, and fails for a step that leaves one out.
func daggerInputs(node *yaml.Node) ([]*yaml.Node, error) {
	var out []*yaml.Node

	rn := kyaml.NewRNode(node)
	if uses := rn.Field("uses"); uses != nil && uses.Value.YNode().Value == daggerAction {
		for _, input := range actionInputs {
			v, err := rn.Pipe(kyaml.Lookup("with", input))
			if err != nil || v == nil {
				return nil, fmt.Errorf("line %d: %s needs with.%s",
					uses.Value.YNode().Line, daggerAction, input)
			}

			out = append(out, v.YNode())
		}
	}

	for _, child := range node.Content {
		in, err := daggerInputs(child)
		if err != nil {
			return nil, err
		}

		out = append(out, in...)
	}

	return out, nil
}
