// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package moves

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Record says why the pins of one source moved or held, as Pins prints it
// and the upgrade's pull request lists it.
type Record struct {
	// Source is the source whose setters moved or held.
	Source string `json:"source"`
	// From and To are the release the pins named before and after. To is empty for
	// pins the floor or their update policy held, or whose publisher withdrew every
	// release, and the release not moved to for pins their signature rule held, whose
	// publisher withdrew that one, or that wait for approval.
	From string `json:"from"`
	To   string `json:"to,omitempty"`
	// Reason is the engine's reason, newest, floor, vulnerability, follows,
	// held-floor, held-undated, held-policy or held-all-withdrawn, held-signature for
	// a move hold took back, held-withdrawn for a release its publisher withdrew,
	// held-approval for one that waits for approval, or held-group for one that waits for
	// the rest of its group.
	Reason string `json:"reason"`
	// Detail says more of Reason.
	Detail string `json:"detail,omitempty"`
}

// The reasons a Record gives beside the engines' own.
const (
	// reasonHeldSignature is a move hold took back, since the new release's
	// signature rule rejects it.
	reasonHeldSignature = "held-signature"
	// reasonHeldWithdrawn is a move not made, since its publisher withdrew the release.
	reasonHeldWithdrawn = "held-withdrawn"
	// reasonHeldApproval is a move not made, since the update policy wants it approved.
	reasonHeldApproval = "held-approval"
	// reasonHeldGroup is a move not made, since another pin of its group stays.
	reasonHeldGroup   = "held-group"
	reasonHeldFloor   = "held-floor"
	reasonHeldUndated = "held-undated"
	reasonHeldPolicy  = "held-policy"
	// reasonHeldAllWithdrawn is a source whose publisher withdrew every release.
	reasonHeldAllWithdrawn = "held-all-withdrawn"
	// reasonCurrent and reasonUnreadable are of pins that stay, which get no
	// record.
	reasonCurrent       = "current"
	reasonUnreadable    = "unreadable"
	reasonVulnerability = "vulnerability"
	reasonFollows       = "follows"
	reasonFloor         = "floor"
	reasonNewest        = "newest"
)

// RecordPrefix starts each line printed for a Record, after Dagger's
// prefix in a reconcile's log.
const RecordPrefix = "pin "

// recordsOf returns a record for each source whose pins moved from was to now,
// or held, as results and held say why, sorted by source. A source that moved
// with no result to say why, or whose results report no pin, gets none.
func recordsOf(results []Result, held []heldPin, was, now map[string]string) []Record {
	var out []Record

	seen := map[string]bool{}
	for _, h := range held {
		seen[h.Setter] = true
		out = append(out, Record{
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

		rec := Record{Source: r.Source, From: shown(was[setter]), Reason: r.Reason, Detail: r.Detail}
		if !slices.Contains(
			[]string{
				reasonHeldFloor, reasonHeldUndated, reasonHeldPolicy, reasonHeldAllWithdrawn,
			}, r.Reason) {
			if now[setter] == was[setter] {
				continue
			}

			rec.To = shown(now[setter])
		}

		seen[r.Source] = true

		out = append(out, rec)
	}

	slices.SortFunc(out, func(a, b Record) int { return cmp.Compare(a.Source, b.Source) })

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

// Line returns the line to print for r, which ParseRecords reads back from a log.
func (r *Record) Line() (string, error) {
	line, err := json.Marshal(r)
	if err != nil {
		return "", fmt.Errorf("write a pin's record: %w", err)
	}

	return RecordPrefix + string(line), nil
}

// recordLine matches a Record's line in a reconcile's log: the end of
// Dagger's prefix, then RecordPrefix and the record's JSON, so the log's echo of
// a file that holds the prefix is no record.
var recordLine = regexp.MustCompile(`\] \| ` + RecordPrefix + `(\{.*\})\s*$`)

// ParseRecords returns the Records the lines of log hold, once each, in
// the order they first appear.
func ParseRecords(log string) ([]Record, error) {
	var out []Record

	seen := map[Record]bool{}

	for line := range strings.Lines(log) {
		m := recordLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		var r Record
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
	{reasonHeldWithdrawn, "Held, since its publisher withdrew the new release"},
	{reasonHeldApproval, "Held, since the update policy leaves the move for someone to approve"},
	{reasonHeldGroup, "Held, since another pin of its group stays"},
	{reasonHeldAllWithdrawn, "Held, since its publisher withdrew every release"},
	{reasonHeldFloor, "Held, since every newer release is younger than the release-age floor"},
	{reasonHeldUndated, "Held, since the newest release has no known date"},
	{reasonHeldPolicy, "Held, since the newest release is outside its update policy"},
	{reasonFollows, "Moved to the release another source names"},
	{reasonFloor, "Moved to the newest release the release-age floor allows"},
	{reasonNewest, "Moved to the newest release"},
}

// RenderRecords returns records in Markdown, a table for each reason that has
// any, in the order of reasonSections, and any other reason last under its own
// name; "" when there are none.
func RenderRecords(records []Record) string {
	if len(records) == 0 {
		return ""
	}

	byReason := map[string][]Record{}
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
				whyCell(&r))
		}
	}

	return b.String()
}

// tableHead heads each reason's table of pins.
const tableHead = "| Pin | From | To | Why |\n| :--- | :--- | :--- | :--- |\n"

// whyCell returns why r's pin moved or held as a table cell. A publisher's own message
// is in a code span, so nothing in it is a link or a mention.
func whyCell(r *Record) string {
	why := strings.ReplaceAll(r.Detail, "|", `\|`)
	if r.Reason == reasonHeldAllWithdrawn {
		return "`" + strings.ReplaceAll(why, "`", "'") + "`"
	}

	return why
}

// releaseCell returns a release as a table cell: in a code span, or a dash for none.
func releaseCell(release string) string {
	if release == "" {
		return "–"
	}

	return "`" + release + "`"
}
