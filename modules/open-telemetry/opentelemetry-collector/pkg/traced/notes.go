// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package traced

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// receiptKey is the attribute a check leaves its receipt in: how its tool's
// run ended, as a JSON object.
const receiptKey = "invocation.receipt"

// noteHeader is the head of the table of the notes' rows.
const noteHeader = "**Noted:** what a check says beside its result, whether it passed or " +
	"failed, such as that it had nothing to compare.\n\n" +
	"| Job | Check | Note | What it says |\n" +
	"| :--- | :--- | :--- | :--- |"

// Note is what a check noted beside its result: the note's ID, and its text
// when the receipt holds it.
type Note struct{ ID, Text string }

// readNotes returns the notes of a receipt.
func readNotes(receipt string) ([]Note, error) {
	var read struct {
		Notes     []string `json:"notes"`
		NoteTexts []string `json:"noteTexts"`
	}

	if err := json.Unmarshal([]byte(receipt), &read); err != nil {
		return nil, fmt.Errorf("read the receipt: %w", err)
	}

	var notes []Note

	for i, id := range read.Notes {
		note := Note{ID: id}
		if i < len(read.NoteTexts) {
			note.Text = read.NoteTexts[i]
		}

		notes = append(notes, note)
	}

	return notes, nil
}

// noteRows returns job's rows of the table under noteHeader: one for each check
// and ID of a note, sorted, with the first text and how many others the check
// noted under that ID, as one that runs for each of many modules does. A check
// is the call whose process left the receipt.
func noteRows(job string, spans []Span, byID map[string]*Span) []string {
	type key struct{ check, id string }

	texts := map[key][]string{}

	for i := range spans {
		for _, n := range spans[i].Notes {
			k := key{calling(byID, &spans[i]), n.ID}
			texts[k] = append(texts[k], n.Text)
		}
	}

	keys := slices.SortedFunc(maps.Keys(texts), func(a, b key) int {
		return cmp.Or(cmp.Compare(a.check, b.check), cmp.Compare(a.id, b.id))
	})
	rows := make([]string, 0, len(keys))

	for _, k := range keys {
		slices.Sort(texts[k])

		said := cell(texts[k][0])
		if more := len(slices.Compact(texts[k])) - 1; more > 0 {
			said += fmt.Sprintf(" (and %d more)", more)
		}

		rows = append(rows, fmt.Sprintf("| %s | %s | %s | %s |",
			cell(job), cell(k.check), cell(k.id), said))
	}

	return rows
}

// cell returns s as the text of one cell of a Markdown table: on one line, with
// what would end the cell or start markup escaped.
func cell(s string) string {
	return strings.NewReplacer(
		"\\", `\\`, "|", `\|`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "<", "&lt;", "&", "&amp;",
	).Replace(strings.Join(strings.Fields(s), " "))
}
