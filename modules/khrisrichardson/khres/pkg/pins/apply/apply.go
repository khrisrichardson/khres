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
// others are. A pin the report has no entry for could not be judged either. A
// version the report holds back, as one released too recently, moves no pin, and
// Result.Held names it. Of several versions the report offers, a pin moves to the newest
// that its update policy allows, and waits for each newer one. An image
// built too recently moves none either, whatever the report says of it, since a lookup
// may not know when a registry's images were published.
//
// An entry of the report is about every pin of its package at its version, or, when
// it has a depType, about those of the file that names.
//
// It moves the pins of a Git tag and its commit, version@sha1:commit, which a
// tool built from source has, and those of an image or of a file of a GitHub
// release, version@sha256:digest. A file is read and hashed here, and the value
// that holds its name at that version moves with it. So is an archive that a host
// outside GitHub serves, when a package registers how that host is read.
//
// It moves the commit of a GitHub Action or a Dagger module, which has no version beside
// it, to one that a tag of a newer version names and that still has what the pin uses at
// its path, and the commit pinned of a Git branch, which has the
// branch's name in place of a tag, to a later one on that branch. A tag that names
// another commit than it did is never taken for a branch.
//
// It moves a version alone too: a package's, once its source has the version and
// its publisher has not withdrawn it, and a Git tag's that the repository has. Such
// a pin holds nothing that fixes its content, whatever its source publishes, so
// that it moved says that the version is published and nothing of what is in it.
//
// Pins of one group move together or not at all. Those that are to be at one version end
// at one. In any other group, a pin that has a newer version it can't move to keeps the
// others where they are, and one that has none doesn't. A version that the update policy
// leaves out is no newer one here, and a pin that something else moves has none.
//
// An update of any other kind of pin could not run, and says so. A pin whose
// setter names a file of the workspace is refused: it is written from that file,
// so it moves when the file does.
package apply

import (
	"cmp"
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
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
)

// The rules a pin is refused by.
const (
	RuleMissing   = "pin-version-missing"
	RuleWithdrawn = "pin-version-withdrawn"
	RuleMoved     = "pin-tag-moved"
	RuleCommit    = "pin-commit-differs"
	RuleDigest    = "pin-digest-differs"
	RuleChecksum  = "pin-checksum-differs"
	RuleSignature = "pin-signature-rejected"
	RuleFollows   = "pin-follows-file"
	RuleDowngrade = "pin-downgrade"
	RuleOrder     = "pin-order-unknown"
	RuleStrayed   = "requirement-strayed"
	RulePath      = "pin-path-missing"
	RuleApart     = "pin-group-apart"

	// RuleTooNew, RulePolicy, RuleApproval, RuleReport and RuleGroup are those of a pin that
	// is held, and not refused: by its image's age, by the versions the update policy allows,
	// until someone approves it, by the report, and by another pin of its group.
	RuleTooNew   = "pin-release-too-new"
	RulePolicy   = "pin-outside-policy"
	RuleApproval = "pin-awaits-approval"
	RuleReport   = "pin-held-by-report"
	RuleGroup    = "pin-held-by-group"
)

// floating matches a tag its publisher moves to each release: a name, as latest,
// or one or two parts of a version, as 3 and v3.20. Any other is one release's,
// or cannot be told from one, as a date can not.
var floating = regexp.MustCompile(`^(?:[A-Za-z]+(?:-[A-Za-z]+)*|v?\d{1,3}(?:\.\d{1,3})?)$`)

// A Refusal is a pin that must not move as the report says, by which rule, and
// why.
type Refusal struct {
	File    string `json:"file"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
	// Line is the pin's line in File, from 1.
	Line int `json:"line"`
}

// Result is what one run did. Its JSON leaves out Written, which the files say.
type Result struct {
	// Examined are the files whose pins the report has an entry for, sorted.
	Examined []string `json:"examined"`
	// Written are the files whose pins moved, with their new text.
	Written map[string]string `json:"-"`
	// Refused are the pins that were judged and not written.
	Refused []Refusal `json:"refused"`
	// Held are the pins that wait to move to a version, each with the version and why:
	// it is too new, the update policy does not allow it or wants it approved, the report
	// holds it back, or its group does not move. That is no fault. A pin that moved is among
	// them too when there is a newer version it waits for.
	Held []Refusal `json:"held"`
	// Unjudged says, of each pin that could not be judged, which and why, and
	// what the report says went wrong, which may be of any pin.
	Unjudged []string `json:"unjudged"`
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
	entries, problems, err := readReport(text)
	if err != nil {
		return nil, err
	}

	marked, err := pins.Marked(ctx, source)
	if err != nil {
		return nil, err
	}

	names, err := namesOf(ctx, source, marked, entries)
	if err != nil {
		return nil, err
	}

	r := &Result{Written: map[string]string{}, Unjudged: problems}

	now, err := r.judgeAll(ctx, source, marked, entries, names, ask)
	if err != nil {
		return nil, err
	}

	moved := map[string][]marker.Pin{}
	for i := range now {
		moved[now[i].File] = append(moved[now[i].File], now[i])
	}

	if err := r.write(ctx, source, moved, names); err != nil {
		return nil, err
	}

	return r, nil
}

// judgeAll records in r what becomes of all, the pins of source that entries are about,
// and returns the ones that move, each as it is then. It fails when an entry is about none
// of them.
func (r *Result) judgeAll(
	ctx context.Context, source tree.Tree, all []marker.Pin, entries []entry, names *fileNames,
	ask *Lookups,
) ([]marker.Pin, error) {
	about := make([][]marker.Pin, len(entries))

	var stale []error

	for i := range entries {
		for k := range all {
			if entries[i].covers(&all[k]) {
				about[i] = append(about[i], all[k])
			}
		}

		if len(about[i]) == 0 {
			stale = append(stale, fmt.Errorf("no pin is %s, so the report is of another tree",
				&entries[i]))
		}
	}

	if len(stale) > 0 {
		return nil, errors.Join(stale...)
	}

	for i := range entries {
		r.skip(&entries[i], about[i], ask)
	}

	together := groupsOf(all, entries, about, ask)
	together.narrow()

	for i := range entries {
		r.examine(&entries[i], about[i])

		var err error

		together.moves[i], err = r.judge(ctx, source, &entries[i], about[i], names, ask)
		if err != nil {
			return nil, err
		}

		if !together.moves[i] {
			together.keep(i, r)
		}
	}

	together.hold(r)
	together.apart(r)

	if err := together.wait(ctx, source, r); err != nil {
		return nil, err
	}

	var moved []marker.Pin

	for i := range entries {
		if !together.moves[i] {
			continue
		}

		for k := range about[i] {
			p := about[i][k]
			p.Version, p.Digest = entries[i].offered.NewValue, entries[i].offered.NewDigest

			names.move(&about[i][k], &p, entries[i].file)

			moved = append(moved, p)
		}
	}

	r.unlisted(all, entries)

	slices.Sort(r.Examined)
	r.Examined = slices.Compact(r.Examined)

	return moved, nil
}

// skip leaves the pins of, which e is about, where they are when something else moves them,
// and records the versions that e has for them. That e could not look one up is no fault
// then, unless e is about a pin too that nothing else moves.
func (r *Result) skip(e *entry, of []marker.Pin, ask *Lookups) {
	if ask.Skipped == nil {
		return
	}

	all := true

	for i := range of {
		why := ask.Skipped(&of[i])
		e.skipped, all = cmp.Or(e.skipped, why), all && why != ""
	}

	if e.skipped == "" {
		return
	}

	offers := e.others(of)
	for _, h := range e.held {
		offers = append(offers, update{NewValue: h.version})
	}

	r.leave(e, offers, of, RulePolicy, e.skipped)

	e.offers, e.held = nil, nil
	if all {
		e.failed = ""
	}
}

// leave records that the pins of, which e is about, do not move to any of offers, by rule
// and why.
func (r *Result) leave(e *entry, offers []update, of []marker.Pin, rule, why string) {
	for i := range offers {
		to := offers[i].NewValue
		if to == e.version && offers[i].NewDigest != "" {
			// A branch, or a tag that moves, stays, and what it names does not.
			to += " at " + offers[i].NewDigest
		}

		r.Held = append(r.Held, refusals(of, rule, to+" waits: "+why)...)
	}
}

// examine records the files of the pins of, which e is about, and the versions they wait
// for since the report holds them back.
func (r *Result) examine(e *entry, of []marker.Pin) {
	for i := range of {
		r.Examined = append(r.Examined, of[i].File)
	}

	for _, h := range e.held {
		r.Held = append(r.Held, refusals(of, RuleReport, h.version+" waits: "+h.why)...)
	}
}

// unlisted records each package of marked that entries say nothing of. A
// lookup that drops one would leave its pins to go stale with nothing said.
func (r *Result) unlisted(marked []marker.Pin, entries []entry) {
	listed := map[key][]string{}
	for i := range entries {
		listed[entries[i].key] = append(listed[entries[i].key], entries[i].file)
	}

	for i := range marked {
		missing := entry{key: keyOf(&marked[i])}
		if files := listed[missing.key]; len(files) > 0 {
			if slices.Contains(files, "") || slices.Contains(files, marked[i].File) {
				continue
			}

			missing.file = marked[i].File
		}

		listed[missing.key] = append(listed[missing.key], missing.file)

		r.unjudged(&missing, "the report has no entry for it, so whether it is current is unknown")
	}
}

// keyOf returns what p shares with the entry that is about it. Its purl is the
// one pins.json has, with a file's real name.
func keyOf(p *marker.Pin) key {
	return key{purl: p.Named(), version: p.Version, digest: p.Digest}
}

// write fills r with the files of moved, pins of source by file, as they move,
// and those that hold the name of a moved file, as names has it.
func (r *Result) write(
	ctx context.Context, source tree.Tree, moved map[string][]marker.Pin, names *fileNames,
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

	for file, values := range names.values() {
		contents, written := r.Written[file]
		if !written {
			var err error
			if contents, err = source.Contents(ctx, file); err != nil {
				return err
			}
		}

		var err error
		if r.Written[file], _, err = setters.Default.Write(contents, values); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}

	return nil
}

// judge reports whether of, the pins of source e is about, move to what e
// offers, and records in r why they do not when that is not what e says.
func (r *Result) judge(
	ctx context.Context, source tree.Tree, e *entry, of []marker.Pin, names *fileNames,
	ask *Lookups,
) (bool, error) {
	if e.failed != "" {
		r.unjudged(e, e.failed)

		return false, nil
	}

	offers := e.others(of)
	if len(offers) == 0 {
		return false, nil
	}

	// What moves such a pin may write it from a file too, so this is asked first.
	if ask.Approval != nil {
		if why := ask.Approval(of); why != "" {
			r.leave(e, offers, of, RuleApproval, why)

			return false, nil
		}
	}

	if file, err := followed(ctx, source, of); err != nil {
		return false, err
	} else if file != "" {
		r.refuse(of, RuleFollows, fmt.Sprintf("the report offers %s, and the pin is written from %s: "+
			"change the version there, and the pin follows", named(offers), file))

		return false, nil
	}

	if why := names.wrong[of[0].Purl]; why != "" {
		r.unjudged(e, why)

		return false, nil
	}

	return r.choose(ctx, source, e, offers, of, ask)
}

// lookUp reports whether the source of of, the pins of source e is about, has what e
// offers, newer than they are at, and records in r why they do not move when it has not.
// waits is true when that is only that they wait for it.
func (r *Result) lookUp(
	ctx context.Context, source tree.Tree, e *entry, of []marker.Pin, ask *Lookups,
) (moves, waits bool, err error) {
	look, orders := ask.of(of, e)
	if look == nil {
		r.unjudged(e, fmt.Sprintf("the report offers %s, and apply does not move %s",
			e.offered.NewValue, kind(&of[0])))

		return false, false, nil
	}

	if !orders {
		compare, orderErr := orderOf(ctx, source, of)
		if orderErr != nil {
			return false, false, orderErr
		}

		if rule, message := misordered(e, &of[0], compare); rule != "" {
			r.refuse(of, rule, message)

			return false, false, nil
		}
	}

	rule, message, err := look(ctx, e)

	switch {
	case err != nil:
		r.unjudged(e, err.Error())
	case rule == RuleTooNew || rule == RulePolicy:
		r.Held = append(r.Held, refusals(of, rule, message)...)

		return false, true, nil
	case rule != "":
		r.refuse(of, rule, message)
	default:
		return true, false, nil
	}

	return false, false, nil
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

// unjudged records that the pins e is about could not be judged, and why.
func (r *Result) unjudged(e *entry, why string) {
	r.Unjudged = append(r.Unjudged, fmt.Sprintf("%s: %s", e, why))
}

// refuse records that none of the pins of may move, by rule and why.
func (r *Result) refuse(of []marker.Pin, rule, message string) {
	r.Refused = append(r.Refused, refusals(of, rule, message)...)
}

// refusals returns one for each of the pins of, by rule and why.
func refusals(of []marker.Pin, rule, message string) []Refusal {
	out := make([]Refusal, len(of))
	for i := range of {
		out[i] = Refusal{
			File: of[i].File, Rule: rule, Message: of[i].Symbol + ": " + message, Line: of[i].Line,
		}
	}

	return out
}

// compareVersions orders two versions as cmp.Compare does. Its error is why they
// have no order.
type compareVersions func(a, b string) (int, error)

// orderOf returns the order of the versions of these pins of one package: the one
// registered for a setter of theirs, or for the one their marker implies, as a Wolfi
// package's is, and that of semantic versions for any other. An apk version may read as
// a semantic one and order differently, 1.0-r10 below 1.0-r9, so without a registered
// order it has none.
func orderOf(ctx context.Context, source tree.Tree, of []marker.Pin) (compareVersions, error) {
	for i := range of {
		contents, err := source.Contents(ctx, of[i].File)
		if err != nil {
			return nil, err
		}

		if compare, ok := pins.OrderOn(contents, of[i].Line); ok {
			return compare, nil
		}
	}

	// A pin with a marker alone, as a Go constant, has the order of its source.
	if compare, ok := pins.OrderOfPin(&of[0]); ok {
		return compare, nil
	}

	if strings.HasPrefix(of[0].Purl, "pkg:apk/") {
		return func(string, string) (int, error) {
			return 0, errors.New("no order is registered for its setter")
		}, nil
	}

	return semantic, nil
}

// misordered returns the rule and the reason by which what e offers p does not
// come after its version by compare, and nothing when it does. An image's
// floating tag may name another digest at each release, and has no order but that.
func misordered(e *entry, p *marker.Pin, compare compareVersions) (rule, message string) {
	if e.offered.NewValue == e.version {
		if _, isImage := p.Image(); isImage && floating.MatchString(e.version) {
			return "", ""
		}

		return movedTag(e)
	}

	order, err := compare(e.version, e.offered.NewValue)
	if err != nil {
		return RuleOrder, fmt.Sprintf("whether %s is newer than %s of %s is unknown: %v: move the "+
			"pin by hand", e.offered.NewValue, e.version, e.purl, err)
	}

	if order >= 0 {
		return RuleDowngrade, fmt.Sprintf("the report offers %s, which is not newer than %s of "+
			"%s: to downgrade, edit the pin by hand", e.offered.NewValue, e.version, e.purl)
	}

	return "", ""
}

// movedTag refuses what e offers, another commit or digest of the tag it is at.
func movedTag(e *entry) (rule, message string) {
	return RuleMoved, fmt.Sprintf("tag %s of %s named %s and the report says %q: a "+
		"release's tag does not move, so find out why, then write what it names now in the "+
		"pin by hand",
		e.version, e.purl, e.digest, e.offered.NewDigest)
}

// semantic orders two tags of one name by their semantic versions, as cmp.Compare
// does.
func semantic(a, b string) (int, error) {
	of, before := versionOf(a)
	nowOf, after := versionOf(b)

	if before == "" || after == "" || of != nowOf {
		return 0, errors.New("they are not semantic versions of one name")
	}

	return semver.Compare(before, after), nil
}

// numbered matches a tag with a version in it, after the name of what it is a
// version of, if it has one, as codeql-bundle-v2.27.7 does.
var numbered = regexp.MustCompile(`^(\D*?)v?(\d.*)$`)

// versionOf returns the name before the version of tag, and that version as Go's
// semver package reads it, with the v some projects leave out, or no version when
// tag holds no semantic one.
func versionOf(tag string) (name, version string) {
	m := numbered.FindStringSubmatch(tag)
	if len(m) == 0 {
		return "", ""
	}

	name, version = m[1], "v"+m[2]
	if !semver.IsValid(version) {
		return "", ""
	}

	return name, version
}

// kind names the kind of pin p is, for one apply does not move.
func kind(p *marker.Pin) string {
	scheme, _, _ := strings.Cut(p.Purl, "/")

	switch scheme {
	case "pkg:github":
		return "the pins of a GitHub release's file without its digest"
	case "pkg:oci":
		return "the pins of an image without its digest: write it after the tag, as @sha256:<digest>"
	}

	return scheme + " pins, since no package registers what confirms a version " +
		"of theirs at its source"
}
