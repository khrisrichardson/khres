// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package apply moves a workspace's marked pins to the versions a lookup found,
// as Renovate's report.json says them. It finds each pin by its marker, edits
// its version and what fixes its content together, where they stand, and leaves
// every other byte of the file.
//
// A pin is written only once what it names was looked up here: the report says
// which version is new, and never what a version is. Each pin is judged alone.
// One that is refused, or that could not be judged, is not written, and the
// others are. A pin the report has no entry for could not be judged either.
//
// It moves the pins of a Git tag and its commit, version@sha1:commit, which a
// tool built from source has, and those of an image, version@sha256:digest. An
// update of any other kind of pin could not run, and says so. A pin whose
// setter names a file of the workspace is refused: it is written from that
// file, so it moves when the file does.
package apply

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

// github starts the purl of a GitHub repository.
const github = "pkg:github/"

// The rules a pin is refused by.
const (
	RuleMissing   = "pin-version-missing"
	RuleMoved     = "pin-tag-moved"
	RuleCommit    = "pin-commit-differs"
	RuleDigest    = "pin-digest-differs"
	RuleSignature = "pin-signature-rejected"
	RuleFollows   = "pin-follows-file"
	RuleDowngrade = "pin-downgrade"
	RuleOrder     = "pin-order-unknown"
)

// floating matches a tag its publisher moves to each release: a name, as latest,
// or one or two parts of a version, as 3 and v3.20. Any other is one release's,
// or cannot be told from one, as a date can not.
var floating = regexp.MustCompile(`^(?:[A-Za-z]+(?:-[A-Za-z]+)*|v?\d{1,3}(?:\.\d{1,3})?)$`)

// Lookups ask the source of a pin what it holds now. The error of each is why
// it cannot say.
type Lookups struct {
	// Commit returns the commit that tag names in the Git repository at url, and
	// false when the repository has no such tag.
	Commit func(ctx context.Context, url, tag string) (commit string, ok bool, err error)
	// Digest returns the digest, sha256:<hex>, that tag names in an image
	// repository, the index's for an image of several platforms, and false when
	// the repository has no such tag.
	Digest func(ctx context.Context, repository, tag string) (digest string, ok bool, err error)
	// Rejects returns why the workspace's rule for who may sign image,
	// repository:tag@digest, rejects it, or nothing when it accepts it.
	Rejects func(ctx context.Context, image string) (why string, err error)
}

// A Refusal is a pin that must not move as the report says, by which rule, and
// why.
type Refusal struct {
	File, Rule, Message string
}

// Result is what one run did.
type Result struct {
	// Examined are the files whose pins the report has an entry for, sorted.
	Examined []string
	// Written are the files whose pins moved, with their new text.
	Written map[string]string
	// Refused are the pins that were judged and not written.
	Refused []Refusal
	// Unjudged says, of each pin that could not be judged, which and why.
	Unjudged []string
}

// Err returns why the run could not judge every pin, or nil when it did. It
// names the refused pins too: a receipt of a run that could not run holds no
// results, so they would be lost with them.
func (r *Result) Err() error {
	if len(r.Unjudged) == 0 {
		return nil
	}

	wrong := make([]error, 0, len(r.Unjudged)+len(r.Refused))
	for _, message := range r.Unjudged {
		wrong = append(wrong, errors.New(message))
	}

	for _, refused := range r.Refused {
		wrong = append(wrong, fmt.Errorf("refused, by %s: %s: %s", refused.Rule, refused.File,
			refused.Message))
	}

	return errors.Join(wrong...)
}

// Run returns source's marked pins moved to what text, Renovate's report.json,
// offers each, as ask confirms it. It fails, having written nothing, when the
// report cannot be trusted: when readReport refuses it, or it has an entry no
// pin matches, so it is not of this source.
func Run(ctx context.Context, source tree.Tree, text string, ask *Lookups) (*Result, error) {
	entries, err := readReport(text)
	if err != nil {
		return nil, err
	}

	marked, err := pins.Marked(ctx, source)
	if err != nil {
		return nil, err
	}

	byKey := map[key][]marker.Pin{}

	for i := range marked {
		k := keyOf(&marked[i])
		byKey[k] = append(byKey[k], marked[i])
	}

	var stale []error

	for i := range entries {
		if len(byKey[entries[i].key]) == 0 {
			stale = append(stale, fmt.Errorf("no pin is %s, so the report is of another tree",
				entries[i].key))
		}
	}

	if len(stale) > 0 {
		return nil, errors.Join(stale...)
	}

	r := &Result{Written: map[string]string{}}
	moved := map[string][]marker.Pin{}

	for i := range entries {
		of := byKey[entries[i].key]
		for k := range of {
			r.Examined = append(r.Examined, of[k].File)
		}

		moves, err := r.judge(ctx, source, &entries[i], of, ask)
		if err != nil {
			return nil, err
		}

		if moves {
			for _, p := range of {
				p.Version, p.Digest = entries[i].offered.NewValue, entries[i].offered.NewDigest
				moved[p.File] = append(moved[p.File], p)
			}
		}
	}

	r.unlisted(marked, entries)

	slices.Sort(r.Examined)
	r.Examined = slices.Compact(r.Examined)

	if err := r.write(ctx, source, moved); err != nil {
		return nil, err
	}

	return r, nil
}

// unlisted records each package of marked that entries say nothing of. A
// lookup that drops one would leave its pins to go stale with nothing said.
func (r *Result) unlisted(marked []marker.Pin, entries []entry) {
	listed := make(map[key]bool, len(entries))
	for i := range entries {
		listed[entries[i].key] = true
	}

	for i := range marked {
		k := keyOf(&marked[i])
		if listed[k] {
			continue
		}

		listed[k] = true

		r.unjudged(k, "the report has no entry for it, so whether it is current is unknown")
	}
}

// keyOf returns what p shares with the entry that is about it.
func keyOf(p *marker.Pin) key {
	return key{purl: p.Purl, version: p.Version, digest: p.Digest}
}

// write fills r with the files of moved, pins of source by file, as they move.
func (r *Result) write(
	ctx context.Context, source tree.Tree, moved map[string][]marker.Pin,
) error {
	for _, file := range slices.Sorted(maps.Keys(moved)) {
		contents, err := source.Contents(ctx, file)
		if err != nil {
			return err
		}

		if r.Written[file], err = marker.Write(file, contents, moved[file]); err != nil {
			return err
		}
	}

	return nil
}

// judge reports whether of, the pins of source e is about, move to what e
// offers, and records in r why they do not when that is not what e says.
func (r *Result) judge(
	ctx context.Context, source tree.Tree, e *entry, of []marker.Pin, ask *Lookups,
) (bool, error) {
	if e.failed != "" {
		r.unjudged(e.key, e.failed)

		return false, nil
	}

	if e.offered == nil || *e.offered == (update{NewValue: e.version, NewDigest: e.digest}) {
		return false, nil
	}

	if file, err := followed(ctx, source, of); err != nil {
		return false, err
	} else if file != "" {
		r.refuse(of, RuleFollows, fmt.Sprintf("the report offers %s, and the pin is written from %s: "+
			"change the version there, and the pin follows", e.offered.NewValue, file))

		return false, nil
	}

	image, isImage := of[0].Image()
	repository, onGitHub := strings.CutPrefix(e.purl, github)
	_, isTag := of[0].TagCommit()

	if !isImage && (!onGitHub || !isTag) {
		r.unjudged(e.key, fmt.Sprintf("the report offers %s, and apply does not move %s yet",
			e.offered.NewValue, kind(&of[0])))

		return false, nil
	}

	if rule, message := misordered(e, isImage); rule != "" {
		r.refuse(of, rule, message)

		return false, nil
	}

	var (
		rule, message string
		err           error
	)

	if isImage {
		rule, message, err = ask.image(ctx, e, image)
	} else {
		rule, message, err = ask.tag(ctx, e, "https://github.com/"+repository)
	}

	switch {
	case err != nil:
		r.unjudged(e.key, err.Error())
	case rule != "":
		r.refuse(of, rule, message)
	default:
		return true, nil
	}

	return false, nil
}

// followed returns the file of the workspace that one of these pins is written
// from, or nothing when none is.
func followed(ctx context.Context, source tree.Tree, of []marker.Pin) (string, error) {
	for i := range of {
		contents, err := source.Contents(ctx, of[i].File)
		if err != nil {
			return "", err
		}

		if file, ok := pins.Followed(contents, of[i].Line); ok {
			return file, nil
		}
	}

	return "", nil
}

// tag returns the rule and the reason by which the tag e offers of the Git
// repository at url is not what e says, and nothing when it is.
func (ask *Lookups) tag(
	ctx context.Context, e *entry, url string,
) (rule, message string, err error) {
	commit, ok, err := ask.Commit(ctx, url, e.offered.NewValue)

	switch {
	case err != nil:
		return "", "", fmt.Errorf("look up tag %s: %w", e.offered.NewValue, err)
	case !ok:
		return RuleMissing, noTag(e), nil
	case commit != e.offered.NewDigest:
		return RuleCommit, fmt.Sprintf("tag %s of %s names commit %s, and the report says %q",
			e.offered.NewValue, e.purl, commit, e.offered.NewDigest), nil
	}

	return "", "", nil
}

// image returns the rule and the reason by which the image e offers of
// repository is not what e says, or is signed by no one its rule accepts, and
// nothing when neither is so.
func (ask *Lookups) image(
	ctx context.Context, e *entry, repository string,
) (rule, message string, err error) {
	digest, ok, err := ask.Digest(ctx, repository, e.offered.NewValue)

	switch {
	case err != nil:
		return "", "", fmt.Errorf("look up tag %s: %w", e.offered.NewValue, err)
	case !ok:
		return RuleMissing, noTag(e), nil
	case digest != "sha256:"+e.offered.NewDigest:
		return RuleDigest, fmt.Sprintf("tag %s of %s names digest %s, and the report says %q",
			e.offered.NewValue, e.purl, digest, e.offered.NewDigest), nil
	}

	why, err := ask.Rejects(ctx, repository+":"+e.offered.NewValue+"@"+digest)

	switch {
	case err != nil:
		return "", "", fmt.Errorf("verify the signature of %s: %w", e.offered.NewValue, err)
	case why != "":
		return RuleSignature, why, nil
	}

	return "", "", nil
}

// noTag says that the source of e has no tag of the version it offers.
func noTag(e *entry) string {
	return fmt.Sprintf("%s has no tag %s, which the report offers", e.purl, e.offered.NewValue)
}

// unjudged records that the pins of k could not be judged, and why.
func (r *Result) unjudged(k key, why string) {
	r.Unjudged = append(r.Unjudged, fmt.Sprintf("%s: %s", k, why))
}

// refuse records that none of the pins of may move, by rule and why.
func (r *Result) refuse(of []marker.Pin, rule, message string) {
	for i := range of {
		r.Refused = append(r.Refused, Refusal{
			File: of[i].File, Rule: rule, Message: of[i].Symbol + ": " + message,
		})
	}
}

// misordered returns the rule and the reason by which what e offers does not
// come after its version, and nothing when it does. An image's floating tag may
// name another digest at each release, and has no order but that.
func misordered(e *entry, isImage bool) (rule, message string) {
	if e.offered.NewValue == e.version {
		if isImage && floating.MatchString(e.version) {
			return "", ""
		}

		return RuleMoved, fmt.Sprintf("tag %s of %s named %s and the report says %q: a "+
			"release's tag does not move, so find out why, then write what it names now in the "+
			"pin by hand",
			e.version, e.purl, e.digest, e.offered.NewDigest)
	}

	was, now := semverOf(e.version), semverOf(e.offered.NewValue)
	if was == "" || now == "" {
		return RuleOrder, fmt.Sprintf("whether %s is newer than %s of %s is unknown, since they "+
			"are not both semantic versions: move the pin by hand", e.offered.NewValue, e.version,
			e.purl)
	}

	if semver.Compare(was, now) >= 0 {
		return RuleDowngrade, fmt.Sprintf("the report offers %s, which is not newer than %s of "+
			"%s: to downgrade, edit the pin by hand", e.offered.NewValue, e.version, e.purl)
	}

	return "", ""
}

// semverOf returns tag as Go's semver package reads it, with the v some
// projects leave out, or empty when it is no semantic version.
func semverOf(tag string) string {
	v := "v" + strings.TrimPrefix(tag, "v")
	if !semver.IsValid(v) {
		return ""
	}

	return v
}

// kind names the kind of pin p is, for one apply does not move.
func kind(p *marker.Pin) string {
	scheme, _, _ := strings.Cut(p.Purl, "/")

	switch {
	case scheme != strings.TrimSuffix(github, "/"):
		return scheme + " pins"
	case p.Algorithm == "sha1":
		return "the pins of GitHub Actions"
	default:
		return "the pins of GitHub release files"
	}
}
