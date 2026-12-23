// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"go.yaml.in/yaml/v3"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	daggertoml "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership/hold"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	modulesources "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/sources"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"

	"dagger/generate/internal/dagger"
)

const (
	// engineImage is the Dagger engine's image.
	engineImage = "registry.dagger.io/engine"
	// engineTemplate is the setter template of that image, by the release and
	// the digest.
	engineTemplate = engineImage + ":${" + versionSetter + "}@${" + digestSetter + "}"
	// daggerAction is the workspace's GitHub Action that installs the Dagger
	// CLI.
	daggerAction = "./.github/actions/dagger"
	// versionSetter is the setter of the engine release dagger.toml targets.
	versionSetter = declaration.Config
	// digestSetter is the setter of that release's engine image digest: the
	// @digest of the image transformer's suffixes, of dagger.toml's release.
	digestSetter = "dagger.toml@digest"
	// cliSetter is the prefix of the setter of the digest, sha256:<hex>, of that
	// release's CLI archive for a platform, such as dagger.toml@linux/amd64.
	cliSetter = "dagger.toml@"
	// cliReleases is where Dagger publishes its CLI archives, and the
	// checksums of each release's, which its install script verifies.
	cliReleases = "https://dl.dagger.io/dagger/releases/"
	// maxChecksums bounds a release's checksums.txt, a line per archive: one
	// longer fails rather than being read in part.
	maxChecksums = 1 << 20
	// runnerPlatform is the platform of the runners daggerAction installs on.
	runnerPlatform = "linux/amd64"
)

// cliPlatforms are the platforms whose CLI archive a setter can pin.
var cliPlatforms = []string{runnerPlatform, "linux/arm64"}

// actionInputs are the inputs of daggerAction that a step pins, and the setter
// template of each: the release's CLI archive for the runners' platform and its
// engine image, both by digest.
var actionInputs = map[string]string{
	"cli": cliTemplate(runnerPlatform), "engine": engineTemplate,
}

// cliTemplate returns the setter template of the CLI archive for platform, by
// the release and the digest.
func cliTemplate(platform string) string {
	return "${" + versionSetter + "}@${" + cliSetter + platform + "}"
}

// cliArchive returns the name of the CLI archive of version for platform.
func cliArchive(version, platform string) string {
	return "dagger_" + version + "_" + strings.ReplaceAll(platform, "/", "_") + ".tar.gz"
}

// enginePurls returns the purl of what each value Engine writes pins, by the
// value's setter template: the engine's image, and the file of Dagger's GitHub
// release that each platform's CLI archive is, whose checksums are those of
// cliReleases. It is the one place that says so, and markEngine holds every
// value to it.
func enginePurls() map[string]string {
	purls := map[string]string{engineTemplate: "pkg:oci/engine?repository_url=" + engineImage}
	for _, platform := range cliPlatforms {
		purls[cliTemplate(platform)] = modulesources.GitHub("dagger", "dagger") +
			"?file_name=" + cliArchive("v*", platform)
	}

	return purls
}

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
// registry.dagger.io/engine:${dagger.toml}@${dagger.toml@digest} for the
// engine image, or ${dagger.toml}@${dagger.toml@linux/amd64} for the CLI
// archive of a platform, and Engine writes every such value, in any YAML file
// of the workspace. Each names its release and its digest, the one immutable
// reference, so an install verifies the archive against a checksum committed
// here rather than one fetched beside it. Engine fails on a value whose setter
// names dagger.toml in another form, and on one whose marker, # pin: <purl>,
// names another package than the one it writes, such as another platform's
// archive. A workflow step that runs .github/actions/dagger takes the CLI
// archive and the engine image as inputs, and Engine fails on such a step whose
// inputs lack those setters. An upgrade is then one edit, to targetVersion. Dagger does not
// sign the engine image or the CLI, so the digests fix them without proving who
// built them. Its stale check fails when a pin names another release.
// +generate
func (*Generate) Engine(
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

		pinned, err := pinEngine(file, contents, values)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		out = out.WithNewFile(file, pinned)
	}

	return out.Changes(src), nil
}

// releaseValues returns the value of every setter that names the Dagger
// release version: the version, its engine image's digest, as the registry
// reports it, and its CLI archive's for each platform, as the release's
// checksums list them.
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

		values[cliSetter+platform] = "sha256:" + sum
	}

	return values, nil
}

// cliChecksum returns the SHA-256 that checksums, a release's checksums.txt,
// lists for the CLI archive of version for platform.
func cliChecksum(checksums, version, platform string) (string, error) {
	archive := cliArchive(version, platform)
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

// pinEngine returns contents, the YAML file named file, with every value whose
// setter names dagger.toml written from values. In a workflow, every step that
// runs the Dagger action must set its inputs that way: a value Engine keeps
// that no setter shows is derived would read as one written by hand. Only those
// values change, in place: the rest of the file stays as written.
func pinEngine(file, contents string, values map[string]string) (string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(contents), &doc); err != nil {
		return "", err
	}

	if err := markEngine(file, contents); err != nil {
		return "", err
	}

	out, _, err := setters.Default.Write(contents, values)
	if err != nil {
		return "", err
	}

	if len(doc.Content) == 0 {
		return out, nil
	}

	return out, daggerInputs(doc.Content[0])
}

// markEngine fails when a value of contents, the YAML file named file, whose
// setter names dagger.toml is in a form Engine does not write, or has a marker
// that is not the purl enginePurls gives that form.
func markEngine(file, contents string) error {
	marked, err := marker.Read(file, contents)
	if err != nil {
		return err
	}

	purls := map[int]string{}
	for i := range marked {
		purls[marked[i].Line] = marked[i].Purl
	}

	line := 0

	for text := range strings.Lines(contents) {
		line++

		set, ok := khrespins.Parse(text)
		if !ok || !slices.ContainsFunc(set, func(p khrespins.Pin) bool {
			return strings.HasPrefix(p.Setter, versionSetter)
		}) {
			continue
		}

		want, ok := enginePurls()[set[0].Template]
		if !ok {
			return fmt.Errorf("line %d: no value of dagger.toml's release is written as %s: want one of %q",
				line, set[0].Template, slices.Sorted(maps.Keys(enginePurls())))
		}

		canonical, err := marker.Canonical(want)
		if err != nil {
			return err
		}

		if purls[line] != canonical {
			return fmt.Errorf("line %d: the marker of %s names %q: want %s",
				line, set[0].Template, purls[line], marker.Key.Comment(want))
		}
	}

	return nil
}

// daggerInputs fails for a step under node that runs the Dagger action and
// leaves out one of actionInputs, or gives it without its setter template.
func daggerInputs(node *yaml.Node) error {
	rn := kyaml.NewRNode(node)
	if uses := rn.Field("uses"); uses != nil && uses.Value.YNode().Value == daggerAction {
		for _, input := range slices.Sorted(maps.Keys(actionInputs)) {
			v, err := rn.Pipe(kyaml.Lookup("with", input))
			if err != nil || v == nil {
				return fmt.Errorf("line %d: %s needs with.%s",
					uses.Value.YNode().Line, daggerAction, input)
			}

			template, _ := setters.Default.Template(v.YNode().LineComment)
			if want := actionInputs[input]; template != want {
				return fmt.Errorf("line %d: with.%s has the setter %q, not the one that shows it "+
					"is derived: want %s", v.YNode().Line, input, template, setters.Default.Comment(want))
			}
		}
	}

	for _, child := range node.Content {
		if err := daggerInputs(child); err != nil {
			return err
		}
	}

	return nil
}
