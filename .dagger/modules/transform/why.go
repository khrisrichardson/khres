// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// pinRecord says why the pins of one source moved or held, as Pins prints it
// and the upgrade's pull request lists it.
type pinRecord struct {
	// Source is the source whose setters moved or held.
	Source string `json:"source"`
	// From and To are the release the pins named before and after. To is empty
	// for pins the floor held, and the rejected release for pins their signature
	// rule held.
	From string `json:"from"`
	To   string `json:"to,omitempty"`
	// Reason is the engine's reason, newest, floor, vulnerability, follows,
	// held-floor, held-undated or held-policy, or held-signature for a move hold took
	// back.
	Reason string `json:"reason"`
	// Detail says more of Reason.
	Detail string `json:"detail,omitempty"`
}

// The reasons a pinRecord gives beside the engines' own.
const (
	// reasonHeldSignature is a move hold took back, since the new release's
	// signature rule rejects it.
	reasonHeldSignature = "held-signature"
	reasonHeldFloor     = "held-floor"
	reasonHeldUndated   = "held-undated"
	reasonHeldPolicy    = "held-policy"
	// reasonCurrent and reasonUnreadable are of pins that stay, which get no
	// record.
	reasonCurrent       = "current"
	reasonUnreadable    = "unreadable"
	reasonVulnerability = "vulnerability"
	reasonFollows       = "follows"
	reasonFloor         = "floor"
	reasonNewest        = "newest"
)

// recordPrefix starts each line Pins prints for a pinRecord, after Dagger's
// prefix in a reconcile's log.
const recordPrefix = "pin "

// engineResult is what is kept of a result a pin transformer reported about the
// pins of one source.
type engineResult struct {
	Source, Reason, Detail string

	// Setter is the name the setters of those pins give, and File the file whose
	// pins moved, which a result about every pin of the source leaves empty.
	Setter, File string
	// Version is the version the pins moved to or are at, Young the newest the
	// release-age floor passed over, and Published when that was published.
	Version, Young, Published string
	// Failed is true when the transformer that reported it failed, so what it says
	// moved did not.
	Failed bool
}

// heldPin is a moved setter that hold took back, at its old value, with the
// value it was moving to and why its signature rule rejects that.
type heldPin struct {
	Setter, At, Rejected, Reason string
}

// pinRecords returns a record for each source whose pins moved from was to now,
// or held, as results and held say why, sorted by source. A source that moved
// with no result to say why, or whose results report no pin, gets none.
func pinRecords(results []engineResult, held []heldPin, was, now map[string]string) []pinRecord {
	var out []pinRecord

	seen := map[string]bool{}
	for _, h := range held {
		seen[h.Setter] = true
		out = append(out, pinRecord{
			Source: h.Setter, From: shown(h.At), To: shown(h.Rejected),
			Reason: reasonHeldSignature, Detail: h.Reason,
		})
	}

	for i := range results {
		r := &results[i]
		if slices.Contains([]string{"", reasonCurrent, reasonUnreadable}, r.Reason) ||
			seen[r.Source] {
			continue
		}

		setter := primarySetter(r.Source, was)
		if setter == "" {
			continue
		}

		rec := pinRecord{Source: r.Source, From: shown(was[setter]), Reason: r.Reason, Detail: r.Detail}
		if !slices.Contains(
			[]string{reasonHeldFloor, reasonHeldUndated, reasonHeldPolicy}, r.Reason) {
			if now[setter] == was[setter] {
				continue
			}

			rec.To = shown(now[setter])
		}

		seen[r.Source] = true

		out = append(out, rec)
	}

	slices.SortFunc(out, func(a, b pinRecord) int { return cmp.Compare(a.Source, b.Source) })

	return out
}

// primarySetter returns the setter of values that names source itself, or else
// the first, by name, that says more of it, such as its digest; "" when none
// does.
func primarySetter(source string, values map[string]string) string {
	if _, ok := values[source]; ok {
		return source
	}

	var found string
	for s := range values {
		if samePin(source, s) && (found == "" || s < found) {
			found = s
		}
	}

	return found
}

// commitID matches a whole Git object ID, which shown shortens.
var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

// shown returns the release a setter's value names: without the digest or
// commit after @, and without an image's name before its tag, as v1.2.3 for
// ghcr.io/org/image:v1.2.3@sha256:...; a commit ID alone is shortened.
func shown(value string) string {
	if commitID.MatchString(value) {
		return value[:7]
	}

	head, _, _ := strings.Cut(value, "@")

	slash := strings.LastIndex(head, "/")
	if i := strings.LastIndex(head, ":"); slash >= 0 && i > slash {
		return head[i+1:]
	}

	return head
}

// recordLine matches a pinRecord's line in a reconcile's log: the end of
// Dagger's prefix, then recordPrefix and the record's JSON, so the log's echo of
// a file that holds the prefix is no record.
var recordLine = regexp.MustCompile(`\] \| ` + recordPrefix + `(\{.*\})\s*$`)

// parseRecords returns the pinRecords the lines of log hold, once each, in
// the order they first appear.
func parseRecords(log string) ([]pinRecord, error) {
	var out []pinRecord

	seen := map[pinRecord]bool{}

	for line := range strings.Lines(log) {
		m := recordLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		var r pinRecord
		if err := json.Unmarshal([]byte(m[1]), &r); err != nil {
			return nil, fmt.Errorf("read a pin's record %q: %w", m[1], err)
		}

		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}

	return out, nil
}

// reasonSections are the reasons a pull request lists, in its order, each
// with its heading: the moves past the floor and the pins that held first,
// since they ask the most of a reviewer.
var reasonSections = []struct{ reason, heading string }{
	{reasonVulnerability, "Moved past the release-age floor, to fix a known vulnerability"},
	{reasonHeldSignature, "Held, since the new release's signature rule rejects it"},
	{reasonHeldFloor, "Held, since every newer release is younger than the release-age floor"},
	{reasonHeldUndated, "Held, since the newest release has no known date"},
	{reasonHeldPolicy, "Held, since the newest release is outside its update policy"},
	{reasonFollows, "Moved to the release another source names"},
	{reasonFloor, "Moved to the newest release the release-age floor allows"},
	{reasonNewest, "Moved to the newest release"},
}

// renderRecords returns records in Markdown, a table for each reason that has
// any, in the order of reasonSections, and any other reason last under its own
// name; "" when there are none.
func renderRecords(records []pinRecord) string {
	if len(records) == 0 {
		return ""
	}

	byReason := map[string][]pinRecord{}
	for _, r := range records {
		byReason[r.Reason] = append(byReason[r.Reason], r)
	}

	sections := slices.Clone(reasonSections)
	for _, reason := range slices.Sorted(func(yield func(string) bool) {
		for r := range byReason {
			if !slices.ContainsFunc(reasonSections, func(s struct{ reason, heading string }) bool {
				return s.reason == r
			}) && !yield(r) {
				return
			}
		}
	}) {
		sections = append(sections, struct{ reason, heading string }{reason, reason})
	}

	var b strings.Builder
	b.WriteString("Why each pin moved or held:\n")

	for _, s := range sections {
		in := byReason[s.reason]
		if len(in) == 0 {
			continue
		}

		fmt.Fprintf(&b, "\n**%s**\n\n%s", s.heading, tableHead)

		for _, r := range in {
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n", r.Source, releaseCell(r.From), releaseCell(r.To),
				strings.ReplaceAll(r.Detail, "|", `\|`))
		}
	}

	return b.String()
}

// tableHead heads each reason's table of pins.
const tableHead = "| Pin | From | To | Why |\n| :--- | :--- | :--- | :--- |\n"

// releaseCell returns a release as a table cell: in a code span, or a dash for none.
func releaseCell(release string) string {
	if release == "" {
		return "–"
	}

	return "`" + release + "`"
}
