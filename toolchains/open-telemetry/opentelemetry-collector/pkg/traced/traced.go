// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package traced summarizes where a job's commands spent their time, from the
// spans an OpenTelemetry collector's file exporter wrote: one JSON object of
// resource spans per line.
package traced

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	// wholeJob is the share of a job's time from which a span name's own time
	// tells only that the job was running, so a summary leaves the name out.
	wholeJob = 0.9
)

// header is the head of the table of the summaries' rows.
const header = "**Traced:** where each job's Dagger commands spent their time. A span " +
	"name's time is the wall-clock time a span of it ran while none of its children did, " +
	"so the names that lead are where the time went. Cached is the share of the engine's " +
	"operations it took from its cache.\n\n" +
	"| Job | Traced | Cached | Most time of their own |\n" +
	"| :--- | ---: | ---: | :--- |"

// Span is what a summary reads of a span.
type Span struct {
	// ID and Parent identify the span and the span it ran under, Name is its
	// name up to its first space or parenthesis, Start and End its times in
	// nanoseconds since the epoch, and Outcome how the engine's cache answered
	// it, when it says.
	ID, Parent, Name string
	Start, End       int64
	Outcome          string
}

// otlpSpans is a line of a collector's file of spans, as much as Read reads
// of it.
type otlpSpans struct {
	ResourceSpans []struct {
		ScopeSpans []struct {
			Spans []struct {
				SpanID       string `json:"spanId"`
				ParentSpanID string `json:"parentSpanId"`
				Name         string `json:"name"`
				Start        string `json:"startTimeUnixNano"`
				End          string `json:"endTimeUnixNano"`
				Attributes   []struct {
					Key   string `json:"key"`
					Value struct {
						StringValue string `json:"stringValue"`
					} `json:"value"`
				} `json:"attributes"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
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
				for _, s := range ss.Spans {
					read := Span{ID: s.SpanID, Parent: s.ParentSpanID, Name: spanName(s.Name)}
					if read.Start, err = strconv.ParseInt(s.Start, 10, 64); err != nil {
						return nil, fmt.Errorf("span %s: start: %w", s.SpanID, err)
					}
					if read.End, err = strconv.ParseInt(s.End, 10, 64); err != nil {
						return nil, fmt.Errorf("span %s: end: %w", s.SpanID, err)
					}
					for _, a := range s.Attributes {
						if a.Key == outcomeKey {
							read.Outcome = a.Value.StringValue
						}
					}
					if old, ok := byID[read.ID]; !ok || read.End >= old.End {
						byID[read.ID] = read
					}
				}
			}
		}
	}
	spans := make([]Span, 0, len(byID))
	for _, s := range byID {
		spans = append(spans, s)
	}
	slices.SortFunc(spans, func(a, b Span) int { return cmp.Compare(a.ID, b.ID) })
	return spans, nil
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
	var total int64
	var cur interval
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
// so the names that lead are where the time went. A name whose own time is
// nearly all of the job's is left out: a process that runs as long as the job,
// waiting on calls traced under another parent, tells only that the job ran.
// Row is the job's line of a Markdown table, under Header, the same for
// every job.
type Summary struct {
	Job     string  `json:"job"`
	Seconds float64 `json:"seconds"`
	Hit     int     `json:"hit"`
	Ran     int     `json:"ran"`
	Top     []Name  `json:"top"`
	Row     string  `json:"row"`
	Header  string  `json:"header"`
}

// Summarize returns job's summary of spans.
func Summarize(job string, spans []Span) Summary {
	children := map[string][]interval{}
	for _, s := range spans {
		children[s.Parent] = append(children[s.Parent], interval{s.Start, s.End})
	}
	out := Summary{Job: job, Top: []Name{}, Header: header}
	var roots []interval
	own := map[string][]interval{}
	count := map[string]int{}
	for _, s := range spans {
		switch s.Outcome {
		case outcomeHit:
			out.Hit++
		case outcomeRan:
			out.Ran++
		}
		if s.Parent == "" {
			roots = append(roots, interval{s.Start, s.End})
		}
		own[s.Name] = append(own[s.Name], uncovered(interval{s.Start, s.End}, children[s.ID])...)
		count[s.Name]++
	}
	out.Seconds = covered(roots).Seconds()
	for name, intervals := range own {
		n := Name{name, count[name], covered(intervals).Seconds()}
		if n.Seconds < wholeJob*out.Seconds {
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
