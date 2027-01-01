// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarationtest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/declarationtest"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// The planted file: one line the parts below own the value of, and one they don't.
const (
	key     = "owned"
	planted = key + ": abc\nother: def\n"
)

// mask returns contents with the value of its line key replaced, as a kind that holds
// to every rule says it.
func mask(contents string) model.Masked {
	at := strings.Index(contents, key+": ")
	if at < 0 {
		return model.Masked{Text: contents}
	}

	from := at + len(key+": ")
	to := from + strings.Index(contents[from:], "\n")

	return model.Masked{
		Text:   contents[:from] + model.Owned + contents[to:],
		Values: []model.Value{{Name: key, Content: contents[from:to]}},
		Ranges: []model.Range{{Name: key, From: from, To: to}},
	}
}

// part returns a part of a kind that says what change makes of what mask says of a file
// that holds the value.
func part(change func(m *model.Masked, contents string)) model.Part {
	kind := &model.PartKind{Name: "Planted", Owns: "a value", Mask: func(
		contents string, _ []string,
	) (model.Masked, error) {
		m := mask(contents)
		if len(m.Values) > 0 {
			change(&m, contents)
		}

		return m, nil
	}}

	return kind.Part()
}

// A part that holds to every rule passes, and one that breaks a rule fails by it.
func TestPart(t *testing.T) {
	sound := part(func(*model.Masked, string) {})
	unranged := part(func(m *model.Masked, _ string) { m.Ranges = nil })
	times := 0

	for name, c := range map[string]struct {
		part     model.Part
		contents string
		fixed    []string
		says     string
	}{
		"holds to all":       {part: sound, contents: planted},
		"owns nothing here":  {part: sound, contents: "other: def\n", says: "owns nothing"},
		"owns all there is":  {part: part(ownAll), contents: planted, says: "owns every word"},
		"a kind of no value": {part: model.Layout(), contents: planted, says: "no values"},
		"a value with no range": {
			part: unranged, contents: planted, says: "the value owned has no range",
		},
		"a fixed value with a range": {
			part: sound, contents: planted, fixed: []string{key}, says: "fixed value owned has a range",
		},
		"a range of no value": {
			part: part(func(m *model.Masked, _ string) {
				m.Ranges = append(m.Ranges, model.Range{Name: "gone", From: 1, To: 1})
			}),
			contents: planted, says: "is of no value",
		},
		"a range too short": {
			part:     part(func(m *model.Masked, _ string) { m.Ranges[0].From++ }),
			contents: planted, says: `may change 'a' at byte 7, outside`,
		},
		"a range too long": {
			part:     part(func(m *model.Masked, _ string) { m.Ranges[0].To += len("\nother") }),
			contents: planted, says: `may not change 'o' at byte 11, inside`,
		},
		"another answer each time": {
			part: part(func(m *model.Masked, _ string) {
				times++
				m.Values[0].Content = strings.Repeat("x", times)
			}),
			contents: planted, says: "the same of the same file",
		},
		"a value that isn't what its range holds": {
			part:     part(func(m *model.Masked, _ string) { m.Values[0].Content = "fixed" }),
			contents: planted, says: "no edit inside the ranges of owned",
		},
		"ranges with each other's names": {
			part: part(swap), contents: planted, says: "no edit inside the ranges of other",
		},
		"another file refused": {
			part: refusing(), contents: planted, says: "no edit inside the ranges of owned",
		},
	} {
		err := declarationtest.Part(c.part, c.contents, c.fixed...)

		switch {
		case c.says == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
			t.Errorf("%s: %v, want an error that says %q", name, err, c.says)
		}
	}
}

// ownAll makes m own the whole file.
func ownAll(m *model.Masked, contents string) {
	m.Text = model.Owned
	m.Values = []model.Value{{Name: key, Content: contents}}
	m.Ranges = []model.Range{{Name: key, To: len(contents)}}
}

// swap makes m own the other line's value too, and gives the two ranges each other's
// names.
func swap(m *model.Masked, contents string) {
	const other = "other"

	at := strings.Index(contents, other+": ") + len(other+": ")
	if at > len(contents) || at < m.Ranges[0].To {
		return
	}

	to := len(contents)
	m.Text = strings.Replace(m.Text, contents[at:to], model.Owned, 1)
	m.Values = append(m.Values, model.Value{Name: other, Content: contents[at:to]})
	m.Ranges = []model.Range{
		{Name: other, From: m.Ranges[0].From, To: m.Ranges[0].To},
		{Name: key, From: at, To: to},
	}
}

// refusing returns a part that reads planted and no other file.
func refusing() model.Part {
	kind := &model.PartKind{Name: "Refusing", Owns: "a value", Mask: func(
		contents string, _ []string,
	) (model.Masked, error) {
		if contents != planted {
			return model.Masked{}, errors.New("another file")
		}

		return mask(contents), nil
	}}

	return kind.Part()
}
