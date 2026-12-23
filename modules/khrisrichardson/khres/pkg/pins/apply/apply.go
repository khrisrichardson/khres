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
// tool built from source has. An update of any other kind of pin could not
// run, and says so.
package apply

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
	RuleDowngrade = "pin-downgrade"
	RuleOrder     = "pin-order-unknown"
)

// Tags returns the commit that tag names in the Git repository at url, and
// false when the repository has no such tag. Its error is why it cannot say.
type Tags func(ctx context.Context, url, tag string) (commit string, ok bool, err error)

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
// offers each, as tags confirms it. It fails, having written nothing, when the
// report cannot be trusted: when readReport refuses it, or it has an entry no
// pin matches, so it is not of this source.
func Run(ctx context.Context, source tree.Tree, text string, tags Tags) (*Result, error) {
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

		if r.judge(ctx, &entries[i], of, tags) {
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

// judge reports whether of, the pins e is about, move to what e offers, and
// records in r why they do not when that is not what e says.
func (r *Result) judge(ctx context.Context, e *entry, of []marker.Pin, tags Tags) bool {
	if e.failed != "" {
		r.unjudged(e.key, e.failed)

		return false
	}

	if e.offered == nil || *e.offered == (update{NewValue: e.version, NewDigest: e.digest}) {
		return false
	}

	repository, ok := strings.CutPrefix(e.purl, github)
	if _, isTag := of[0].TagCommit(); !ok || !isTag {
		r.unjudged(e.key, fmt.Sprintf("the report offers %s, and apply does not move %s yet",
			e.offered.NewValue, kind(&of[0])))

		return false
	}

	if rule, message := misordered(e); rule != "" {
		r.refuse(of, rule, message)

		return false
	}

	commit, ok, err := tags(ctx, "https://github.com/"+repository, e.offered.NewValue)

	switch {
	case err != nil:
		r.unjudged(e.key, fmt.Sprintf("look up tag %s: %v", e.offered.NewValue, err))
	case !ok:
		r.refuse(of, RuleMissing, fmt.Sprintf("%s has no tag %s, which the report offers",
			e.purl, e.offered.NewValue))
	case commit != e.offered.NewDigest:
		r.refuse(of, RuleCommit, fmt.Sprintf("tag %s of %s names commit %s, and the report "+
			"says %q", e.offered.NewValue, e.purl, commit, e.offered.NewDigest))
	default:
		return true
	}

	return false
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
// come after its version, and nothing when it does.
func misordered(e *entry) (rule, message string) {
	if e.offered.NewValue == e.version {
		return RuleMoved, fmt.Sprintf("tag %s of %s named commit %s and the report says %q: a "+
			"release's tag does not move, so find out why before moving the pin by hand",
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
