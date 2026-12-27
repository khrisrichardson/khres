// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/krmignore"
)

// TestMarkedIn checks that a directory's pins are those of its own YAML and Go
// files, but Go's tests and what the .krmignore lists, and that a wrong marker of
// another directory does not stop it.
func TestMarkedIn(t *testing.T) {
	const goPin = "package m\n\nconst p = \"1.27.5-r0\" // pin: pkg:apk/wolfi/"

	source := tree.Files{
		envPins:          markedGit,
		markedGo:         goPin + "go-1.27\n",
		testGo:           goPin + "in-a-test\n",
		"m/below/env.go": goPin + "below\n",
		"n/env.yaml":     "G: 1 # pin: not a purl\n",
		"env.yaml":       markedGit,
		"i/env.yaml":     markedGit,
		krmignore.File:   "i/\n",
	}

	marked, err := MarkedIn(t.Context(), source, "m")
	if err != nil {
		t.Fatal(err)
	}

	got := make([]string, len(marked))
	for i := range marked {
		got[i] = marked[i].File + " " + marked[i].Purl
	}

	want := []string{markedGo + " pkg:apk/wolfi/go-1.27", envPins + " pkg:apk/wolfi/git"}
	if !slices.Equal(got, want) {
		t.Errorf("MarkedIn = %q, want %q", got, want)
	}

	ignored, err := MarkedIn(t.Context(), source, "i")
	if err != nil || len(ignored) > 0 {
		t.Errorf("MarkedIn of an ignored directory = %v, %v, want nothing", ignored, err)
	}

	_, err = MarkedIn(t.Context(), source, "n")
	if err == nil || !strings.Contains(err.Error(), "n/env.yaml") {
		t.Errorf("MarkedIn of a wrong marker = %v, want an error that names the file", err)
	}
}
