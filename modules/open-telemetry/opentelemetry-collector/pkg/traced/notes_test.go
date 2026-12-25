// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package traced

import (
	"slices"
	"strings"
	"testing"
)

// noted is a file of the spans of two checks: one whose receipt has a note, and
// one whose receipt has none.
const noted = `{"resourceSpans":[{"scopeSpans":[{"spans":[` +
	`{"spanId":"a","name":"ExpValidate.exportedApi","startTimeUnixNano":"0",` +
	`"endTimeUnixNano":"9"},` +
	`{"spanId":"b","parentSpanId":"a","name":"apidiff receipt","startTimeUnixNano":"1",` +
	`"endTimeUnixNano":"1","attributes":[{"key":"invocation.receipt","value":{"stringValue":` +
	`"{\"outcome\":\"clean\",\"notes\":[\"no-release\"],\"noteTexts\":[\"no tag at all\"]}"}}]},` +
	`{"spanId":"c","name":"Shfmt.check","startTimeUnixNano":"0","endTimeUnixNano":"9"},` +
	`{"spanId":"d","parentSpanId":"c","name":"shfmt receipt","startTimeUnixNano":"1",` +
	`"endTimeUnixNano":"1","attributes":[{"key":"invocation.receipt","value":{"stringValue":` +
	`"{\"outcome\":\"clean\"}"}}]}]}]}]}`

// A passing check's note becomes a row with its text, and a receipt without one
// gives none.
func TestNoteRows(t *testing.T) {
	spans, err := Read(strings.NewReader(noted))
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"| check (a) | ExpValidate.exportedApi | no-release | no tag at all |"}
	if got := Summarize("check (a)", spans).NoteRows; !slices.Equal(got, want) {
		t.Errorf("NoteRows = %q, want %q", got, want)
	}
}

// The notes of one check under one ID are one row, which says how many others
// say something else; the same text twice is one.
func TestNoteRowsGroups(t *testing.T) {
	spans := []Span{
		{ID: "a", Name: "Vuln.check"},
		{ID: "b", Parent: "a", Notes: []Note{{"x", "zero"}, {"y", ""}}},
		{ID: "c", Parent: "a", Notes: []Note{{"x", "a text"}}},
		{ID: "d", Parent: "a", Notes: []Note{{"x", "a text"}}},
	}

	want := []string{"| j | Vuln.check | x | a text (and 1 more) |", "| j | Vuln.check | y |  |"}
	if got := Summarize("j", spans).NoteRows; !slices.Equal(got, want) {
		t.Errorf("NoteRows = %q, want %q", got, want)
	}
}

// A receipt that does not parse is an error, not a check without notes.
func TestReadNotesInvalid(t *testing.T) {
	broken := strings.ReplaceAll(noted, `{\"outcome\"`, `\"outcome\"`)
	if _, err := Read(strings.NewReader(broken)); err == nil {
		t.Error("Read of a broken receipt succeeded")
	}
}

// A cell stays one cell of one line, whatever a note holds.
func TestCell(t *testing.T) {
	const want = "a \\| \\`b\\` &lt;c> \\[d] \\\\ &amp;"
	if got := cell("a |\n`b` <c> [d] \\ &"); got != want {
		t.Errorf("cell = %s, want %s", got, want)
	}
}
