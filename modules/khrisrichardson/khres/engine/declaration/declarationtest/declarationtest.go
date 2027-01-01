// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package declarationtest holds a kind of part of a file to the rules ownership rests
// on. declaration.RegisterPart checks only the form of its constructor. One that says
// it owns more than it writes takes a value from the generator or the person who writes
// it, and one that says less lets another write over it, and nothing says so.
//
// It is for the author of a kind, on a planted file, as testing/fstest.TestFS is for
// the author of a file system.
package declarationtest

import (
	"errors"
	"fmt"
	"iter"
	"maps"
	"reflect"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// Part fails unless part, on contents, a file that holds values it owns and text it
// doesn't, holds to each rule:
//   - it owns a value of the file, and says the same of it each time;
//   - each value has a range that says where it is, but for those fixed names, which
//     its owner may not change where they are, and each range is of a value;
//   - no letter or digit outside the ranges may change, and any inside them may;
//   - some edit inside the ranges of each value changes what it says of that value.
//
// It tries letters and digits alone, so it doesn't say whether a change of a space or
// of punctuation outside the ranges is seen.
//
// Its error names each rule broken. It judges no part that owns no values: one that
// writes a file whole, or only makes or removes one.
func Part(part model.Part, contents string, fixed ...string) error {
	if part.Normalizes() || part.Lifecycle() {
		return errors.New("the part owns no values, so there are none to judge")
	}

	was, err := part.Mask(contents)
	if err != nil {
		return fmt.Errorf("mask the file: %w", err)
	}

	if len(was.Values) == 0 {
		return errors.New("it owns nothing of the file: plant a value of its kind")
	}

	if again, err := part.Mask(contents); err != nil || !reflect.DeepEqual(was, again) {
		return errors.New("it doesn't say the same of the same file each time")
	}

	return errors.Join(slices.Concat(
		ranges(was, fixed), edits(part, contents, was), unseen(part, contents, was))...)
}

// ranges returns how the ranges of was are not those of its values but for fixed.
func ranges(was model.Masked, fixed []string) []error {
	var wrong []error

	for _, v := range was.Values {
		ranged := slices.ContainsFunc(was.Ranges, func(r model.Range) bool { return r.Name == v.Name })

		switch isFixed := slices.Contains(fixed, v.Name); {
		case !ranged && !isFixed:
			wrong = append(wrong, fmt.Errorf("the value %s has no range", v.Name))
		case ranged && isFixed:
			wrong = append(wrong, fmt.Errorf("the fixed value %s has a range", v.Name))
		}
	}

	for _, r := range was.Ranges {
		if !slices.ContainsFunc(was.Values, func(v model.Value) bool { return v.Name == r.Name }) {
			wrong = append(wrong, fmt.Errorf("the range %+v is of no value", r))
		}
	}

	return wrong
}

// edits returns each edit of one letter or digit of contents, which was is masked, that
// part may make outside every range, or may not make inside one.
func edits(part model.Part, contents string, was model.Masked) []error {
	var (
		wrong   []error
		outside bool
	)

	for at, after := range edited(contents) {
		c, _ := utf8.DecodeRuneInString(contents[at:])
		inside := slices.ContainsFunc(was.Ranges, func(r model.Range) bool {
			return r.From <= at && at < r.To
		})

		outside = outside || !inside

		is, err := part.Mask(after)
		may := err == nil && is.Text == was.Text

		if may && !inside {
			wrong = append(wrong, fmt.Errorf(
				"it may change %q at byte %d, outside its ranges:\n%s", c, at, after))
		}

		// An edit that leaves no such value, such as one of a version's v, is no
		// edit of the value.
		if !may && inside && err == nil && len(is.Values) == len(was.Values) {
			wrong = append(wrong, fmt.Errorf(
				"it may not change %q at byte %d, inside its ranges:\n%s", c, at, after))
		}
	}

	if !outside {
		wrong = append(wrong, errors.New("it owns every word of the file: plant some it doesn't own"))
	}

	return wrong
}

// unseen returns each name that has a range with a letter or digit in it, where no edit
// of one changes what part says of the value of that name.
func unseen(part model.Part, contents string, was model.Masked) []error {
	seen := map[string]bool{}

	for at, after := range edited(contents) {
		is, err := part.Mask(after)

		for _, r := range was.Ranges {
			if at < r.From || at >= r.To || seen[r.Name] {
				continue
			}

			now := valuesOf(is, r.Name)
			seen[r.Name] = err == nil && (len(now) == 0 ||
				is.Text == was.Text && !slices.Equal(now, valuesOf(was, r.Name)))
		}
	}

	var wrong []error

	for _, name := range slices.Sorted(maps.Keys(seen)) {
		if !seen[name] {
			wrong = append(wrong, fmt.Errorf(
				"no edit inside the ranges of %s changes what it says of that value", name))
		}
	}

	return wrong
}

// valuesOf returns the values of m with that name.
func valuesOf(m model.Masked, name string) []model.Value {
	return slices.DeleteFunc(slices.Clone(m.Values), func(v model.Value) bool {
		return v.Name != name
	})
}

// edited returns contents with each of its letters and digits changed alone, by where
// that one is.
func edited(contents string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for at, c := range contents {
			if !unicode.IsLetter(c) && !unicode.IsDigit(c) {
				continue
			}

			to := "8"
			if c == '8' {
				to = "7"
			}

			if !yield(at, contents[:at]+to+contents[at+len(string(c)):]) {
				return
			}
		}
	}
}
