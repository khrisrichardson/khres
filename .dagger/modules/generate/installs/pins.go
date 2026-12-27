// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package installs

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/generate/tools"
)

// EnvFile is a tool module's pins, beside its record.
const EnvFile = "env.yaml"

// builtFromSource heads the comment above a source pin that says why the CLI
// is built from source, which docs/gaps.md is generated from.
const builtFromSource = "# Built from source: "

// cliSetters returns the setters env.yaml pins t's CLI by, in its form.
func cliSetters(t *tools.Tool) []string {
	switch t.Install {
	case record.InstallWolfi:
		return []string{wolfios.Setter(t.Apk)}
	case record.InstallRelease:
		var setters []string
		for _, platform := range slices.Concat(tools.ContainerPlatforms, tools.HostPlatforms) {
			setters = append(setters, record.AssetSetter(t.Release, t.Bin+"-"+platform))
		}

		return setters
	}

	return []string{record.SourceSetter(t.Repo)}
}

// Pinned returns the tool r, the record at file in t, describes, at the release the
// env.yaml beside it pins, and that file's contents. The module is read for sdk.
func Pinned(
	ctx context.Context, t tree.Tree, sdk tools.SDK, r *record.Record, file string,
) (*tools.Tool, string, error) {
	tool, err := tools.FromRecord(r, tools.RecordProject(file), sdk)
	if err != nil {
		return nil, "", err
	}

	envPath := path.Join(path.Dir(file), EnvFile)

	env, err := t.Contents(ctx, envPath)
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", envPath, err)
	}

	return tool, env, readPin(tool, env)
}

// readPin fills in the release env, a module's env.yaml, pins t's CLI at: the
// tag of its source or release asset pin, with the commit of a source pin, or
// its Wolfi package's version and the release that ships.
func readPin(t *tools.Tool, env string) error {
	setters := cliSetters(t)

	if t.Install == record.InstallSource {
		var err error

		t.Ref, t.Commit, err = khrespins.PinnedCommit([]byte(env), setters[0])

		return err
	}

	for line := range strings.SplitSeq(env, "\n") {
		pins, ok := khrespins.Parse(line)
		if !ok {
			continue
		}

		for i := range pins {
			if pins[i].Setter != setters[0] {
				continue
			}

			if t.Install != record.InstallWolfi {
				t.Ref = pins[i].Tag()

				return nil
			}

			t.ApkVersion = pins[i].Pinned()

			var err error

			t.Ref, err = wolfios.ReleaseTag(t.ApkVersion)

			return err
		}
	}

	return fmt.Errorf("%s pins no %s", EnvFile, setters[0])
}

// withPins returns env, a module's env.yaml, pinning now's CLI where it pinned
// was's: the lines of was's pins, and the comments right above them, give way
// to now's pins, under why for a build from source. A module that was and is
// built from source, reaching no vulnerability, keeps the comment someone
// wrote, unless it names vulnerabilities, which no longer hold. Every other
// line, such as a package the CLI runs with, stays as it was.
func withPins(env string, was, now *tools.Tool, why reason) (string, error) {
	lines := strings.Split(strings.TrimSuffix(env, "\n"), "\n")
	old := cliSetters(was)
	isPin := func(line string) bool {
		pins, ok := khrespins.Parse(line)

		return ok && slices.ContainsFunc(pins, func(p khrespins.Pin) bool {
			return slices.Contains(old, p.Setter)
		})
	}

	first := slices.IndexFunc(lines, isPin)
	if first < 0 {
		return "", fmt.Errorf("%s pins no %s", EnvFile, old[0])
	}

	start := first
	for start > 0 && strings.HasPrefix(lines[start-1], "#") {
		start--
	}

	comments := lines[start:first]

	end := first
	for end < len(lines) && isPin(lines[end]) {
		end++
	}

	written := len(comments) > 0 && !slices.ContainsFunc(comments, func(c string) bool {
		return strings.Contains(c, " reaches GO-")
	})

	var head []string

	switch {
	case now.Install != record.InstallSource:
	case was.Install == record.InstallSource && !why.vulnerable && written:
		head = comments
	default:
		head = []string{builtFromSource + why.text + "."}
	}

	pinned := lines[first:end]

	if was.Install != now.Install {
		r := *now
		r.Runtime = nil

		rendered, err := tools.Render("env.yaml.tmpl", &r)
		if err != nil {
			return "", err
		}

		pinned = strings.Split(strings.TrimSuffix(rendered, "\n"), "\n")
	}

	out := slices.Concat(lines[:start], head, pinned, lines[end:])

	return strings.Join(out, "\n") + "\n", nil
}
