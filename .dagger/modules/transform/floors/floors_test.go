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
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"

	"dagger/transform/floors"
)

// The files of the test's source of advisories, whose pins are lines of a version, and
// what its section of record says: v1 is affected, and v2 is not.
const (
	pinned   = "**/pins.txt"
	below    = "a/pins.txt"
	affected = "v1\n"
	fixed    = "v2\n"
	record   = `{"test": {"v1": "v2"}}`
)

// TestMain registers the source of advisories the tests raise pins by.
func TestMain(m *testing.M) {
	advisories.Register(&advisories.Source{
		Name:    "test",
		Files:   []string{pinned, "a/*.txt"},
		Outputs: []declaration.Output{{Kind: declaration.Shared, Paths: []string{pinned}}},
		Pinned: func(context.Context, tree.Tree) (map[string][]string, error) {
			return nil, errors.New("not read")
		},
		Fetch: func(
			context.Context, *http.Client, map[string][]string,
		) (json.RawMessage, error) {
			return nil, errors.New("not read")
		},
		Raise: func(section json.RawMessage, _, contents string) (string, error) {
			fixes := map[string]string{}
			if err := json.Unmarshal(section, &fixes); err != nil {
				return "", fmt.Errorf("read the section: %w", err)
			}

			for from, to := range fixes {
				contents = strings.ReplaceAll(contents, from, to)
			}

			return contents, nil
		},
	})

	os.Exit(m.Run())
}

// A pin below its floor is raised, once though two patterns find its file; one past it,
// and a file no source raises, stay as they are.
func TestEdits(t *testing.T) {
	source := tree.Files{below: affected, "b/pins.txt": fixed, "b/other.txt": affected}

	got, err := floors.Edits(t.Context(), source, []byte(record))
	if err != nil {
		t.Fatal(err)
	}

	if want := (tree.Edits{tree.Write(below, fixed)}); !reflect.DeepEqual(got, want) {
		t.Errorf("Edits = %v, want %v", got, want)
	}
}

// With nothing below a floor there is nothing to edit.
func TestEditsNone(t *testing.T) {
	got, err := floors.Edits(t.Context(), tree.Files{below: fixed}, []byte(record))
	if err != nil || len(got) != 0 {
		t.Errorf("Edits = %v, %v; want none", got, err)
	}
}

// A record it cannot read is an error, never a tree with nothing to raise.
func TestEditsUnread(t *testing.T) {
	if got, err := floors.Edits(t.Context(), tree.Files{below: affected}, []byte("{")); err == nil {
		t.Errorf("Edits = %v; want an error", got)
	}
}
