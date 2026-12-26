// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package traced summarizes where a job's commands spent their time, from the
// spans an OpenTelemetry collector's file exporter wrote: one JSON object of
// resource spans per line. It also lists what the job's checks noted.
package traced

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// names is how many span names a summary lists, and rowNames how many of
	// those its row shows.
	names    = 8
	rowNames = 4
	// outcomeKey is the attribute by which the engine says how its cache
	// answered an operation: outcomeHit from the cache, outcomeRan by running it.
	outcomeKey = "dagger.io/cache.outcome"
	outcomeHit = "hit"
	outcomeRan = "executed"
	percent    = 100
	// cpuKeys are the attributes by which the engine says how much CPU time,
	// in microseconds, the cgroup of a process it ran used: in user and in
	// system mode.
	cpuUserKey   = "wcprof.usage.exec_cgroup.cpu_user_us"
	cpuSystemKey = "wcprof.usage.exec_cgroup.cpu_system_us"
	// execPrefix starts the name a process's time is listed under, before the
	// call that ran it.
	execPrefix = "exec "
	// purposeKey is the attribute by which the engine says why a span links
	// to another: purposeWait when it waited on the other's work, from the
	// time waitStartKey says to the time waitEndKey says, in nanoseconds
	// since the epoch.
	purposeKey   = "dagger.io/link.purpose"
	purposeWait  = "wait"
	waitStartKey = "wcprof.wait.start_unix_ns"
	waitEndKey   = "wcprof.wait.end_unix_ns"
)

// callName matches the name of a span of a call to a field of a type, such as
// Importvet.run, behind the module that serves it, as in golang:Query.golang,
// and captures the call.
var callName = regexp.MustCompile(`^(?:[\w-]+:)?([A-Z]\w*\.\w+)$`)

// header is the head of the table of the summaries' rows.
const header = "**Traced:** where each job's Dagger commands spent their time. A span " +
	"name's time is the wall-clock time a span of it ran while none of its children did, " +
	"so the names that lead are where the time went; a span that waits on another's work " +
	"has none, and a process's, listed as exec and the call that ran it, is at most the " +
	"CPU time it used. Cached is the share of the engine's operations it took from its " +
	"cache: a job's engine starts with none, so only work the job repeats can be.\n\n" +
	"| Job | Traced | Cached | Most time of their own |\n" +
	"| :--- | ---: | ---: | :--- |"

// Span is what a summary reads of a span.
type Span struct {
	// ID and Parent identify the span and the span it ran under, Name is its
	// name up to its first space or parenthesis, Start and End its times in
	// nanoseconds since the epoch, End none before Start, and Outcome how the
	// engine's cache answered it, when it says. Metered says the span is of a
	// process the engine measured, and CPU is the CPU time its cgroup used, in
	// nanoseconds. Links is how many other spans it links to, and Waits the
	// times its links say it waited on the work of the span linked to. Notes
	// are those of the receipt a check left on the span.
	ID, Parent, Name string
	Start, End       int64
	Outcome          string
	Metered          bool
	CPU              int64
	Links            int
	Waits            []Wait
	Notes            []Note
}

// Wait is a time a span waited on work traced under another span, from Start
// to End in nanoseconds since the epoch, End none before Start.
type Wait struct{ Start, End int64 }

// otlpSpans is a line of a collector's file of spans, as much as Read reads
// of it.
type otlpSpans struct {
	ResourceSpans []struct {
		ScopeSpans []struct {
			Spans []otlpSpan `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

// otlpSpan is a span of a collector's file, as much as Read reads of it.
type otlpSpan struct {
	SpanID       string          `json:"spanId"`
	ParentSpanID string          `json:"parentSpanId"`
	Name         string          `json:"name"`
	Start        string          `json:"startTimeUnixNano"`
	End          string          `json:"endTimeUnixNano"`
	Attributes   []otlpAttribute `json:"attributes"`
	Links        []struct {
		Attributes []otlpAttribute `json:"attributes"`
	} `json:"links"`
}

// otlpAttribute is an attribute of a span or a link, as much as Read reads of
// it.
type otlpAttribute struct {
	Key   string `json:"key"`
	Value struct {
		StringValue string `json:"stringValue"`
		// IntValue is a number, or, as OTLP's JSON spells one of 64 bits, a
		// string.
		IntValue json.RawMessage `json:"intValue"`
	} `json:"value"`
}

// Read reads a collector's file of spans. A client can send a span again as
// it changes, so of the spans with one ID it keeps the one that ended last.
func Read(r io.Reader) ([]Span, error) {
	byID := map[string]Span{}
	dec := json.NewDecoder(r)

	for {
		var line otlpSpans

		err := dec.Decode(&line)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, fmt.Errorf("read the spans: %w", err)
		}

		for _, rs := range line.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				for i := range ss.Spans {
					read, err := readSpan(&ss.Spans[i])
					if err != nil {
						return nil, err
					}

					if old, ok := byID[read.ID]; !ok || read.End >= old.End {
						byID[read.ID] = read
					}
				}
			}
		}
	}

	spans := slices.Collect(maps.Values(byID))
	slices.SortFunc(spans, func(a, b Span) int { return cmp.Compare(a.ID, b.ID) })

	return spans, nil
}

// readSpan returns what a summary reads of s.
func readSpan(s *otlpSpan) (Span, error) {
	read := Span{
		ID: s.SpanID, Parent: s.ParentSpanID, Name: spanName(s.Name), Links: len(s.Links),
	}

	var err error
	if read.Start, read.End, err = times(s.Start, s.End); err != nil {
		return Span{}, fmt.Errorf("span %s: %w", s.SpanID, err)
	}

	for _, a := range s.Attributes {
		switch a.Key {
		case outcomeKey:
			read.Outcome = a.Value.StringValue
		case receiptKey:
			notes, err := readNotes(a.Value.StringValue)
			if err != nil {
				return Span{}, fmt.Errorf("span %s: %s: %w", s.SpanID, a.Key, err)
			}

			read.Notes = notes
		case cpuUserKey, cpuSystemKey:
			us, err := strconv.ParseInt(strings.Trim(string(a.Value.IntValue), `"`), 10, 64)
			if err != nil {
				return Span{}, fmt.Errorf("span %s: %s: %w", s.SpanID, a.Key, err)
			}

			read.Metered = true
			read.CPU += us * int64(time.Microsecond)
		}
	}

	for _, l := range s.Links {
		w, ok, err := wait(l.Attributes)
		if err != nil {
			return Span{}, fmt.Errorf("span %s: link: %w", s.SpanID, err)
		}

		if ok {
			read.Waits = append(read.Waits, w)
		}
	}

	return read, nil
}

// wait returns the time a link of the given attributes says its span waited
// on the work of the span linked to, or false for a link of another purpose
// or one that does not say when.
func wait(attributes []otlpAttribute) (Wait, bool, error) {
	var (
		purpose    string
		start, end string
	)

	for _, a := range attributes {
		switch a.Key {
		case purposeKey:
			purpose = a.Value.StringValue
		case waitStartKey:
			start = a.Value.StringValue
		case waitEndKey:
			end = a.Value.StringValue
		}
	}

	if purpose != purposeWait || start == "" || end == "" {
		return Wait{}, false, nil
	}

	var (
		w   Wait
		err error
	)

	if w.Start, w.End, err = times(start, end); err != nil {
		return Wait{}, false, fmt.Errorf("wait: %w", err)
	}

	return w, true, nil
}

// times reads when something started and ended, in nanoseconds since the
// epoch. What ends before it starts, as a clock set back while it ran makes
// it, took no time: it ends when it starts.
func times(start, end string) (from, to int64, err error) {
	if from, err = nanoseconds(start); err != nil {
		return 0, 0, fmt.Errorf("start: %w", err)
	}

	if to, err = nanoseconds(end); err != nil {
		return 0, 0, fmt.Errorf("end: %w", err)
	}

	return from, max(from, to), nil
}

// nanoseconds reads a time in nanoseconds since the epoch, none before it, so
// that no two are too far apart to subtract.
func nanoseconds(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, err
	}

	if n < 0 {
		return 0, fmt.Errorf("%s is before the epoch", s)
	}

	return n, nil
}

// spanName is a span's name up to its first space or parenthesis: the call or
// step, without its arguments, which can hold paths and values.
func spanName(name string) string {
	if i := strings.IndexAny(name, " ("); i >= 0 {
		return name[:i]
	}

	return name
}

// interval is a span of time, in nanoseconds since the epoch.
type interval struct{ start, end int64 }

// covered returns the time the intervals cover, each instant once.
func covered(intervals []interval) time.Duration {
	sorted := slices.Clone(intervals)
	slices.SortFunc(sorted, func(a, b interval) int { return cmp.Compare(a.start, b.start) })

	var (
		total int64
		cur   interval
	)

	open := false

	for _, iv := range sorted {
		switch {
		case !open:
			cur, open = iv, true
		case iv.start > cur.end:
			total += cur.end - cur.start
			cur = iv
		default:
			cur.end = max(cur.end, iv.end)
		}
	}

	if open {
		total += cur.end - cur.start
	}

	return time.Duration(total)
}

// uncovered returns the parts of within that none of the intervals covers.
func uncovered(within interval, intervals []interval) []interval {
	sorted := slices.Clone(intervals)
	slices.SortFunc(sorted, func(a, b interval) int { return cmp.Compare(a.start, b.start) })

	var gaps []interval

	at := within.start
	for _, iv := range sorted {
		if iv.end <= at {
			continue
		}

		if iv.start > at {
			gaps = append(gaps, interval{at, min(iv.start, within.end)})
		}

		at = iv.end
		if at >= within.end {
			return gaps
		}
	}

	return append(gaps, interval{at, within.end})
}

// Name is a span name, how many spans had it, and the seconds they ran on
// their own.
type Name struct {
	Name    string  `json:"name"`
	Count   int     `json:"count"`
	Seconds float64 `json:"seconds"`
}

// Summary is where a job's commands spent their time: the seconds they took;
// how many operations the engine took from its cache and how many it ran; and
// the span names with the most time of their own: the wall-clock time a span
// of that name ran while none of its children did, each instant counted once
// however many of its spans overlap. Spans that only wrap others have little,
// so the names that lead are where the time went. A span's time is its
// children's too while its links say it waited on another span's work, as a
// request waits on a call that another request already started. Three kinds
// of span wait rather than work, so they have none of their own:
//
//   - A span with no children that links to others, as one waiting on a
//     result another computes does.
//   - A span with no children that a span of the same name and parent covers,
//     one with children: the engine's mark of how its cache answered the
//     call, as for Check.__run, alongside the span of the call itself.
//   - A process the engine ran, beyond the CPU time its cgroup used. A module
//     function's process waits on calls traced under another parent, and uses
//     next to none. A process's time is listed under exec and the call that
//     ran it, such as exec Importvet.run, the process's name alone telling
//     nothing of what it ran.
//
// Row is the job's line of a Markdown table, under Header, the same for every
// job, and NoteRows are its lines of another, under NoteHeader: what its checks
// noted, a line for each note of a check, none when they noted nothing.
type Summary struct {
	Job     string  `json:"job"`
	Seconds float64 `json:"seconds"`
	Hit     int     `json:"hit"`
	Ran     int     `json:"ran"`
	Top     []Name  `json:"top"`
	Row     string  `json:"row"`
	Header  string  `json:"header"`

	NoteRows   []string `json:"noteRows"`
	NoteHeader string   `json:"noteHeader"`
}

// Summarize returns job's summary of spans.
func Summarize(job string, spans []Span) Summary {
	byID := make(map[string]*Span, len(spans))
	children := map[string][]interval{}

	for i := range spans {
		s := &spans[i]
		byID[s.ID] = s
		children[s.Parent] = append(children[s.Parent], interval{s.Start, s.End})
	}

	marks := marks(spans, children)

	out := Summary{
		Job: job, Top: []Name{}, Header: header,
		NoteRows: noteRows(job, spans, byID), NoteHeader: noteHeader,
	}

	var roots []interval

	own := map[string][]interval{}
	count := map[string]int{}
	// processes are the own time of the spans of each metered process, by its
	// span's ID, to be cut to its CPU time.
	processes := map[string][]interval{}

	for i := range spans {
		s := &spans[i]
		switch s.Outcome {
		case outcomeHit:
			out.Hit++
		case outcomeRan:
			out.Ran++
		}

		if s.Parent == "" {
			roots = append(roots, interval{s.Start, s.End})
		}

		gaps := uncovered(interval{s.Start, s.End}, covering(children[s.ID], s.Waits))
		if p := process(byID, s); p != nil {
			processes[p.ID] = append(processes[p.ID], gaps...)

			continue
		}

		if s.Links > 0 && len(children[s.ID]) == 0 || marks[s.ID] {
			continue
		}

		own[s.Name] = append(own[s.Name], gaps...)
		count[s.Name]++
	}

	for id, gaps := range processes {
		p := byID[id]
		name := execPrefix + caller(byID, p)
		own[name] = append(own[name], atMost(gaps, p.CPU)...)
		count[name]++
	}

	out.Seconds = covered(roots).Seconds()
	for name, intervals := range own {
		// A name with no time of its own says nothing of where the time went.
		if n := (Name{name, count[name], covered(intervals).Seconds()}); n.Seconds > 0 {
			out.Top = append(out.Top, n)
		}
	}

	slices.SortFunc(out.Top, func(a, b Name) int {
		return cmp.Or(cmp.Compare(b.Seconds, a.Seconds), cmp.Compare(a.Name, b.Name))
	})
	out.Top = out.Top[:min(len(out.Top), names)]
	out.Row = out.row()

	return out
}

// markCover is the share of a span a span of the same name and parent must
// cover for the span to be a mark of the same call.
const markCover = 0.99

// marks returns, by ID, the spans that mark another's call rather than do
// work: those with no children of which a span of the same name and parent,
// one with children, covers at least markCover.
func marks(spans []Span, children map[string][]interval) map[string]bool {
	type key struct{ parent, name string }

	calls := map[key][]interval{}

	for i := range spans {
		s := &spans[i]
		if len(children[s.ID]) > 0 {
			k := key{s.Parent, s.Name}
			calls[k] = append(calls[k], interval{s.Start, s.End})
		}
	}

	out := map[string]bool{}

	for i := range spans {
		s := &spans[i]
		if len(children[s.ID]) > 0 || s.End <= s.Start {
			continue
		}

		for _, c := range calls[key{s.Parent, s.Name}] {
			shared := min(s.End, c.end) - max(s.Start, c.start)
			if float64(shared) >= markCover*float64(s.End-s.Start) {
				out[s.ID] = true

				break
			}
		}
	}

	return out
}

// covering returns the intervals that cover part of a span: its children's and
// the times it waited on another span's work.
func covering(children []interval, waits []Wait) []interval {
	if len(waits) == 0 {
		return children
	}

	all := slices.Clone(children)
	for _, w := range waits {
		all = append(all, interval{w.Start, w.End})
	}

	return all
}

// process returns the span of the metered process s is of: s itself, or its
// parent, as the engine's span of a process's run holds the measure and its
// child the process; nil for a span of none.
func process(byID map[string]*Span, s *Span) *Span {
	if s.Metered {
		return s
	}

	if p := byID[s.Parent]; p != nil && p.Metered {
		return p
	}

	return nil
}

// caller returns the call that ran the process p: the nearest call to a
// field of a type above the call that made p, such as Importvet.run above
// Container.withExec, or, for a module function's own process, the function.
func caller(byID map[string]*Span, p *Span) string {
	made := byID[p.Parent]
	if made == nil {
		return ""
	}

	return calling(byID, made)
}

// calling returns the nearest call to a field of a type above s, or "" for none. A span
// whose parents lead back to it, as a file may say, has nothing above them.
func calling(byID map[string]*Span, s *Span) string {
	seen := map[string]bool{}

	for s = byID[s.Parent]; s != nil && !seen[s.ID]; s = byID[s.Parent] {
		seen[s.ID] = true

		if m := callName.FindStringSubmatch(s.Name); m != nil {
			return m[1]
		}
	}

	return ""
}

// atMost returns gaps cut to at most limit nanoseconds in all, each shortened
// by the same share.
func atMost(gaps []interval, limit int64) []interval {
	var total int64
	for _, g := range gaps {
		total += g.end - g.start
	}

	if total <= limit {
		return gaps
	}
	// A share, as a product of two times in nanoseconds can overflow.
	share := float64(limit) / float64(total)

	cut := make([]interval, 0, len(gaps))
	for _, g := range gaps {
		cut = append(cut, interval{g.start, g.start + int64(float64(g.end-g.start)*share)})
	}

	return cut
}

// row returns the summary's row of the table under Header.
func (t *Summary) row() string {
	cached := "-"
	if t.Hit+t.Ran > 0 {
		cached = fmt.Sprintf("%d%%", t.Hit*percent/(t.Hit+t.Ran))
	}

	names := make([]string, 0, rowNames)
	for _, n := range t.Top[:min(len(t.Top), rowNames)] {
		names = append(names, fmt.Sprintf("%#q %s", n.Name, seconds(n.Seconds)))
	}

	return fmt.Sprintf("| %#q | %s | %s | %s |", t.Job, seconds(t.Seconds), cached,
		strings.Join(names, ", "))
}

// seconds spells a time such as 45s or 3m5s.
func seconds(s float64) string {
	d := time.Duration(s * float64(time.Second)).Truncate(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}

	return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%int(time.Minute.Seconds()))
}
