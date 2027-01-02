// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package floors_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"

	"dagger/pins/floors"
)

// The files of the test's source of advisories, whose pins are lines of a version, and
// what its section of record says: v1 is affected, and v2 is not.
const (
	pinned   = "**/pins.txt"
	below    = "a/pins.txt"
	above    = "b/pins.txt"
	affected = "v1\n"
	fixed    = "v2\n"
	added    = "added"
	// stays is a version that its source holds.
	stays  = "v3"
	record = `{"test": {"v1": "v2"}, "asked": {"test": ["tool"]}}`
)

// TestMain registers the source of advisories the tests raise pins by.
func TestMain(m *testing.M) {
	advisories.Register(&advisories.Source{
		Name:    "test",
		Files:   []string{pinned, "a/*.txt"},
		Outputs: []declaration.Output{{Kind: declaration.Shared, Paths: []string{pinned}}},
		Pinned: func(ctx context.Context, source tree.Tree) (map[string][]string, error) {
			packages := map[string][]string{"tool": nil}
			if ok, err := source.Exists(ctx, added); err != nil || ok {
				packages["added"] = nil

				return packages, err
			}

			return packages, nil
		},
		Fetch: func(
			context.Context, *http.Client, map[string][]string,
		) (json.RawMessage, error) {
			return nil, errors.New("not read")
		},
		RaiseWithin: func(
			_ context.Context, section json.RawMessage, file *advisories.File, _ advisories.Keeps,
		) (string, []advisories.Held, error) {
			fixes := map[string]string{}
			if err := json.Unmarshal(section, &fixes); err != nil {
				return "", nil, fmt.Errorf("read the section: %w", err)
			}

			contents := file.Contents
			for from, to := range fixes {
				contents = strings.ReplaceAll(contents, from, to)
			}

			// The last line first, as a source may hold its pins in any order.
			var held []advisories.Held

			for i, line := range slices.Backward(strings.Split(contents, "\n")) {
				if line == stays {
					pin := advisories.Pin{File: file.Name, Line: i + 1, Name: "tool", Version: line}
					held = append(held, advisories.Held{
						Pin: pin, Fix: "v4", Vulnerabilities: []string{"1"}, Kept: pin, Why: "a rule",
					})
				}
			}

			return contents, held, nil
		},
	})

	os.Exit(m.Run())
}

// A pin below its floor is raised, once though two patterns find its file; one past it,
// and a file no source raises, stay as they are. Both files with pins
// were judged, and the update policy, which holds none, was not.
func TestOf(t *testing.T) {
	source := tree.Files{
		below: affected, above: fixed, "b/other.txt": affected, floors.File: record,
		policy.File: "minimumReleaseAge: 1 days\n",
	}

	got, err := floors.Of(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}

	want := &floors.Floored{
		Edits: tree.Edits{tree.Write(below, fixed)}, Files: []string{below, above}, Judged: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Of = %+v, want %+v", got, want)
	}
}

// With nothing below a floor there is nothing to edit.
func TestOfNone(t *testing.T) {
	got, err := floors.Of(t.Context(), tree.Files{below: fixed, floors.File: record})
	if err != nil || len(got.Edits) != 0 || len(got.Held) != 0 {
		t.Errorf("Of = %+v, %v; want no edit", got, err)
	}
}

// A record it cannot read is an error, never a tree with nothing to raise.
func TestOfUnread(t *testing.T) {
	source := tree.Files{below: affected, floors.File: "{"}
	if got, err := floors.Of(t.Context(), source); err == nil {
		t.Errorf("Of = %+v; want an error", got)
	}
}

// Without a record nothing is known, which is an error that says how to write one.
func TestOfUnrecorded(t *testing.T) {
	_, err := floors.Of(t.Context(), tree.Files{below: affected})
	if err == nil || !strings.Contains(err.Error(), "advisories generator") {
		t.Errorf("Of: %v; want an error that names the generator", err)
	}
}

// A package the record was not asked about is named, and the pins of others still move.
func TestOfUnasked(t *testing.T) {
	got, err := floors.Of(t.Context(), tree.Files{below: affected, added: "", floors.File: record})
	if err != nil || len(got.Edits) != 1 {
		t.Fatalf("Of = %+v, %v; want one edit", got, err)
	}

	err = got.Unjudged()
	if err == nil || !strings.Contains(err.Error(), "asked about: test added;") {
		t.Errorf("Unjudged: %v; want it to name test added alone", err)
	}
}

// The pins that are held are in the order of their lines, whatever the order of their source.
func TestOfHeld(t *testing.T) {
	got, err := floors.Of(t.Context(), tree.Files{
		below: affected + stays + "\n" + affected + stays + "\n", floors.File: record,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Held) != 2 || got.Held[0].Line != 2 || got.Held[1].Line != 4 {
		t.Errorf("held = %+v; want those of lines 2 and 4", got.Held)
	}
}
