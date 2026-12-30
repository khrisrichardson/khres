// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg/inplace"
)

// errPlace is why a pin whose value is not where it was read is not written.
var errPlace = errors.New("the pin's value is not where it was read, or does not fit on its line")

// Write returns contents, the text of file, with each of moved, a pin Read
// returned of it with another Version and Digest, written where it stands. It
// replaces the version and what fixes its content, and nothing else: a name
// before them, the quotes, the purl and every comment stay as written. So does the branch
// that a marker names, so a pin of one moves to another commit of it alone.
//
// It reads the result again, and fails unless the pins of moved, and they
// alone, are what changed.
func Write(file, contents string, moved []Pin) (string, error) {
	found, err := readHeld(file, contents)
	if err != nil {
		return "", err
	}

	want := pinsOf(found)
	out := contents

	for i := range moved {
		at := slices.IndexFunc(found, func(h held) bool { return h.Line == moved[i].Line })
		if at < 0 {
			return "", fmt.Errorf("%s: line %d: no pin to write", file, moved[i].Line)
		}

		if out, err = found[at].write(out, &moved[i]); err != nil {
			return "", fmt.Errorf("%s: line %d: %w", file, moved[i].Line, err)
		}

		was := want[at]

		want[at] = moved[i]
		if moved[i].Purl == Public(was.Purl, func(string, []string) bool { return true }) {
			// It names a mirror, and was read as the public package.
			want[at].Purl = was.Purl
		}
	}

	got, err := Read(file, out)
	if err != nil {
		return "", fmt.Errorf("what was written does not read back: %w", err)
	}

	if !slices.Equal(got, want) {
		return "", fmt.Errorf("%s: what was written reads back as other pins", file)
	}

	return out, nil
}

// held returns what of p its value holds: all that Value returns, but for a branch, which
// its marker names.
func (p *Pin) held() string {
	if p.Branch {
		return p.Digest
	}

	return p.Value()
}

// write returns contents with the string of h holding the value of pin.
func (h *held) write(contents string, pin *Pin) (string, error) {
	name, ok := strings.CutSuffix(h.value, h.held())
	if !ok {
		return "", errPlace
	}

	token := h.token

	if token.New, ok = h.written(name + pin.held()); !ok || token.Old == "" {
		return "", errPlace
	}

	out, ok := inplace.Replace(contents, []inplace.Replacement{token})
	if !ok {
		return "", errPlace
	}

	return out, nil
}
