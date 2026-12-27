// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/kustomize"
	vulnvalidate "dagger/validate/internal/dagger/clients/vuln-validate"
)

// What a scan of a release's images calls for.
const (
	// actionNone is nothing: they reach no vulnerability a tagged release fixes.
	actionNone = "none"
	// actionRelease is a release, since the images the workspace builds no longer
	// reach some that the release's do.
	actionRelease = "release"
	// actionUpgrade is an upgrade, since the images the workspace builds reach all
	// that the release's do, so a release would ship them again.
	actionUpgrade = "upgrade"
)

var (
	// errNoFunctions is why the images the workspace builds could not be scanned.
	errNoFunctions = errors.New("the workspace has no KRM function to build an image of")
	// errAdds is why a release of the workspace should wait.
	errAdds = errors.New("a release would add a known vulnerability")
)

// releasedVerdict is what a release's images reach, and what that calls for.
type releasedVerdict struct {
	// Release is the tag of the release whose images were scanned.
	Release string `json:"release"`
	// Action is none, release or upgrade.
	Action string `json:"action"`
	// Summary says why, naming each image scanned and each vulnerability found, in
	// Markdown.
	Summary string `json:"summary"`
}

// Released scans the images of a published release, and says what to do about them, as
// JSON: the release's tag as release, one of the actions below as action, and why, in
// Markdown, as summary.
//
// The checks scan the images the workspace builds, so they say nothing of a release
// that shipped without a fix the workspace has taken since. This reads the release's
// own images, as vuln-validate's released-images does, and compares what they reach
// with what the KRM functions' images built here do, by vulnerability and module:
//
//   - none: the release's images reach no vulnerability a tagged release fixes. The
//     summary still lists those that none fixes yet.
//   - release: the workspace's images no longer reach some of what the release's do,
//     so a new release clears those.
//   - upgrade: the workspace's images still reach all of it, so it needs the fix first.
//
// It fails when either could not be scanned. It is no check, since no change here
// clears what it finds: only a release does.
//
// It runs once a session, since the release and the vulnerability database change with
// no change here.
// +cache="session"
func (*Validate) Released(
	ctx context.Context,
	ws *dagger.Workspace,
	// The GitHub repository that publishes the release, as owner/name.
	repository string,
	// The release's tag, or the latest release when it is empty.
	// +optional
	tag string,
	// A GitHub token to read the release with.
	// +optional
	token *dagger.Secret,
	// The Go vulnerability database to scan both the release's images and the
	// workspace's with, as vuln-validate takes one. Without one both ask vuln.go.dev.
	// One with an advisory that every image reaches shows that both are scanned: it
	// answers upgrade.
	// +optional
	database *dagger.Directory,
) (string, error) {
	scanner := vulnvalidate.New(vulnvalidate.VulnValidateOpts{Database: database})
	released := scanner.ReleasedImages(repository,
		vulnvalidate.VulnValidateReleasedImagesOpts{Tag: tag, Token: token})

	release, err := released.Release(ctx)
	if err != nil {
		return "", err
	}

	images, err := released.Images(ctx)
	if err != nil {
		return "", err
	}

	shipped, unfixed, err := reachedBy(ctx, released)
	if err != nil {
		return "", err
	}

	// What the workspace builds matters only when the release has something to clear.
	var built []fix
	if len(shipped) > 0 {
		if built, err = builtFixes(ctx, scanner, ws); err != nil {
			return "", fmt.Errorf("scan the images the workspace builds: %w", err)
		}
	}

	out, err := json.Marshal(judgeReleased(release, images, shipped, unfixed, built))
	if err != nil {
		return "", fmt.Errorf("write the verdict: %w", err)
	}

	return string(out), nil
}

// ReleaseAdds fails when the images the workspace builds reach a vulnerability that a
// tagged release fixes and that the images of the release before don't reach, so that
// a release of the workspace would add it.
//
// The images are the KRM functions', scanned as released scans them. One that both
// reach does not fail it, since holding the release back would leave its users with
// it all the same, and without whatever else the release fixes. Nor does one no
// tagged release fixes, which nothing here can clear. It returns what it scanned and
// what both reach, in Markdown.
//
// It fails too when either could not be scanned. It is no check, since the answer
// changes with what was released last: a release asks it before it publishes.
//
// It runs once a session, as released does.
// +cache="session"
func (*Validate) ReleaseAdds(
	ctx context.Context,
	ws *dagger.Workspace,
	// The GitHub repository that publishes the releases, as owner/name.
	repository string,
	// The tag of the release before, or empty when there is none, which leaves
	// nothing to have shipped a vulnerability already.
	// +optional
	previous string,
	// A GitHub token to read the release before with.
	// +optional
	token *dagger.Secret,
	// The Go vulnerability database to scan with, as released takes one.
	// +optional
	database *dagger.Directory,
) (string, error) {
	scanner := vulnvalidate.New(vulnvalidate.VulnValidateOpts{Database: database})

	built, err := builtFixes(ctx, scanner, ws)
	if err != nil {
		return "", fmt.Errorf("scan the images the workspace builds: %w", err)
	}

	// What the release before reaches matters only when these reach something.
	var shipped []shippedFix

	if len(built) > 0 && previous != "" {
		released := scanner.ReleasedImages(repository,
			vulnvalidate.VulnValidateReleasedImagesOpts{Tag: previous, Token: token})

		if shipped, _, err = reachedBy(ctx, released); err != nil {
			return "", fmt.Errorf("scan the images of %s: %w", previous, err)
		}
	}

	return judgeAdds(built, shipped)
}

// judgeAdds returns which of built, what the workspace's images reach, is in shipped,
// what those of the release before reach. It fails naming the others.
func judgeAdds(built []fix, shipped []shippedFix) (string, error) {
	var added, kept []string

	for _, b := range built {
		line := fmt.Sprintf("%s in %#q, which %s fixes", b.id, b.module, b.version)

		if slices.ContainsFunc(shipped, func(s shippedFix) bool { return s.same(b) }) {
			kept = append(kept, line)
		} else {
			added = append(added, line)
		}
	}

	// Two images often reach one vulnerability, and what fixes it is the same.
	slices.Sort(added)
	slices.Sort(kept)
	added, kept = slices.Compact(added), slices.Compact(kept)

	if len(added) > 0 {
		return "", fmt.Errorf("%w:\n\n%s", errAdds,
			section("Vulnerabilities the release before doesn't reach", added))
	}

	return section("Vulnerabilities the images reach, as the release before does", kept), nil
}

// shippedFix is a vulnerability a release's image reaches, and what fixes it.
type shippedFix struct {
	fix

	image string
}

// same reports whether f is the same vulnerability in the same module as b. The
// versions that fix it may differ, as a later one is named once it is out.
func (f *fix) same(b fix) bool {
	return f.id == b.id && f.module == b.module
}

// reachedBy returns what vuln-validate finds released's images reaching: what a tagged
// release fixes, and what none does.
func reachedBy(
	ctx context.Context, released *vulnvalidate.VulnValidateReleasedImages,
) (shipped, unfixed []shippedFix, err error) {
	found, err := released.Reached(ctx)
	if err != nil {
		return nil, nil, err
	}

	for i := range found {
		var s shippedFix
		if s.image, err = found[i].Image(ctx); err != nil {
			return nil, nil, err
		}

		if s.id, err = found[i].Vulnerability(ctx); err != nil {
			return nil, nil, err
		}

		if s.module, err = found[i].Module(ctx); err != nil {
			return nil, nil, err
		}

		if s.version, err = found[i].Version(ctx); err != nil {
			return nil, nil, err
		}

		if s.version == "" {
			unfixed = append(unfixed, s)
		} else {
			shipped = append(shipped, s)
		}
	}

	return shipped, unfixed, nil
}

// builtFixes returns what scanner finds the binary of each of ws's KRM functions,
// all its image runs, reaching that a tagged release fixes.
func builtFixes(
	ctx context.Context, scanner *vulnvalidate.VulnValidate, ws *dagger.Workspace,
) ([]fix, error) {
	functions, err := kustomize.New().Functions(ctx, declaration.Sources(ws))
	if err != nil {
		return nil, err
	}

	if len(functions) == 0 {
		return nil, errNoFunctions
	}

	var built []fix

	for i := range functions {
		fixes, err := fixesOf(ctx, scanner, functions[i].Binary())
		if err != nil {
			return nil, err
		}

		built = append(built, fixes...)
	}

	return built, nil
}

// judgeReleased returns what to do about release, whose images reach shipped, which tagged
// releases fix, and unfixed, which none does, when those the workspace builds reach
// built. Some cleared is reason enough for a release: what is left is then all the next
// one reaches, and calls for an upgrade.
func judgeReleased(
	release string, images []string, shipped, unfixed []shippedFix, built []fix,
) releasedVerdict {
	var cleared, left []string

	for i := range shipped {
		s := &shipped[i]
		line := fmt.Sprintf("%s in %#q, which %s fixes: %#q", s.id, s.module, s.version, s.image)

		if slices.ContainsFunc(built, s.same) {
			left = append(left, line)
		} else {
			cleared = append(cleared, line)
		}
	}

	waiting := make([]string, len(unfixed))
	for i := range unfixed {
		waiting[i] = fmt.Sprintf("%s: %#q", unfixed[i].id, unfixed[i].image)
	}

	v := releasedVerdict{Release: release, Action: actionNone}

	switch {
	case len(cleared) > 0:
		v.Action = actionRelease
	case len(left) > 0:
		v.Action = actionUpgrade
	}

	scanned := make([]string, len(images))
	for i, image := range images {
		scanned[i] = "`" + image + "`"
	}

	v.Summary = strings.Join([]string{
		section("Images of "+release+" scanned", scanned),
		section("Vulnerabilities a new release clears", cleared),
		section("Vulnerabilities the workspace needs the fix for first", left),
		section("Vulnerabilities no tagged release fixes yet", waiting),
	}, "\n")

	return v
}

// section returns title, how many lines there are, and the lines as a list, in Markdown.
func section(title string, lines []string) string {
	s := fmt.Sprintf("%s: %d\n", title, len(lines))
	if len(lines) > 0 {
		s += "\n- " + strings.Join(lines, "\n- ") + "\n"
	}

	return s
}
