// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package installs

import (
	"context"
	"fmt"
	"go/format"
	"path"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	record "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/cli"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/wolfi-dev/os/pkg/wolfios"

	"dagger/generate/tools"
)

// builtFromSource heads the comment above a source pin that says why the CLI
// is built from source, which docs/gaps.md is generated from.
const builtFromSource = "Built from source: "

// commentMark begins a comment alone on its line.
const commentMark = "//"

// cliSetters returns the setters that the markers of the pins of t's CLI imply, in its
// form.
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
// pinned.go beside it pins, and that file's contents. The module is read for sdk.
func Pinned(
	ctx context.Context, t tree.Tree, sdk tools.SDK, r *record.Record, file string,
) (*tools.Tool, string, error) {
	tool, err := tools.FromRecord(r, tools.RecordProject(file), sdk)
	if err != nil {
		return nil, "", err
	}

	pinsPath := path.Join(path.Dir(file), khrespins.GoFile)

	pinned, err := t.Contents(ctx, pinsPath)
	if err != nil {
		return nil, "", fmt.Errorf("read %s: %w", pinsPath, err)
	}

	return tool, pinned, readPin(tool, pinned)
}

// cliPins returns the pins of t's CLI in pinned, a module's pinned.go, in its order. It
// fails when there is none.
func cliPins(t *tools.Tool, pinned string) ([]marker.Pin, error) {
	all, err := marker.Read(khrespins.GoFile, pinned)
	if err != nil {
		return nil, err
	}

	var (
		pins []marker.Pin
		want = cliSetters(t)
	)

	for i := range all {
		// A pin of what no setter names is not the CLI's.
		if setter, err := khrespins.SetterOf(&all[i]); err == nil && slices.Contains(want, setter) {
			pins = append(pins, all[i])
		}
	}

	if len(pins) == 0 {
		return nil, fmt.Errorf("%s pins no %s", khrespins.GoFile, want[0])
	}

	return pins, nil
}

// readPin fills in the release pinned, a module's pinned.go, pins t's CLI at: the
// tag of its source or release asset pin, with the commit of a source pin, or
// its Wolfi package's version and the release that ships.
func readPin(t *tools.Tool, pinned string) error {
	pins, err := cliPins(t, pinned)
	if err != nil {
		return err
	}

	pin := &pins[0]

	switch t.Install {
	case record.InstallWolfi:
		t.ApkVersion = pin.Version
		t.Ref, err = wolfios.ReleaseTag(t.ApkVersion)

		return err
	case record.InstallSource:
		commit, ok := pin.TagCommit()
		if !ok {
			return fmt.Errorf("%s pins %s at no commit", khrespins.GoFile, pin.Symbol)
		}

		t.Commit = commit
	}

	t.Ref = pin.Version

	return nil
}

// withPins returns pinned, a module's pinned.go, pinning now's CLI where it pinned
// was's: the lines of was's pins, and the comments right above them, give way
// to now's pins, under why for a build from source. A module that was and is
// built from source, reaching no vulnerability, keeps the comment someone
// wrote, unless it names vulnerabilities, which no longer hold. Every other
// line, such as a package the CLI runs with, stays as it was, but for how gofmt
// aligns it.
func withPins(pinned string, was, now *tools.Tool, why reason) (string, error) {
	old, err := cliPins(was, pinned)
	if err != nil {
		return "", err
	}

	// A pin's line counts from 1.
	lines := strings.Split(pinned, "\n")
	first, end := old[0].Line-1, old[len(old)-1].Line

	if end-first != len(old) {
		return "", fmt.Errorf("%s: the pins of %s are not on lines that follow each other",
			khrespins.GoFile, was.Bin)
	}

	start := first
	for start > 0 && strings.HasPrefix(strings.TrimSpace(lines[start-1]), commentMark) {
		start--
	}

	comments, pins := lines[start:first], lines[first:end]

	switch {
	case now.Install != record.InstallSource:
		comments = nil
	case was.Install != record.InstallSource || why.vulnerable || !written(comments):
		comments = strings.Split(tools.Comment(builtFromSource+why.text+"."), "\n")
	}

	if was.Install != now.Install {
		if pins, err = tools.PinLines(now); err != nil {
			return "", err
		}
	}

	out, err := format.Source([]byte(strings.Join(
		slices.Concat(lines[:start], comments, pins, lines[end:]), "\n")))
	if err != nil {
		return "", fmt.Errorf("gofmt %s: %w", khrespins.GoFile, err)
	}

	return string(out), nil
}

// written reports whether someone wrote comments, the lines above a source pin: there are
// some, and they name no vulnerability, as withPins' own reason may, on whatever line it
// wraps.
func written(comments []string) bool {
	text := strings.ReplaceAll(strings.Join(comments, " "), commentMark, " ")

	return text != "" && !strings.Contains(strings.Join(strings.Fields(text), " "), " reaches GO-")
}
