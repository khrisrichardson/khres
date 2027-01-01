// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"reflect"
	"slices"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// A file of data that names no function of its module states nothing, which would otherwise
// show only as a check that runs for every change.
func TestDataFiles(t *testing.T) {
	const own = "functions:\n  lint:\n    inputs: [a]\n  docs-page:\n    inputs: [a]\n" +
		"  tests:\n    inputs: [a]\n"

	source := python(own)
	source[model.Config] += "\n[modules.again]\nsource = \"" + pyDir + "\"\n" +
		"\n[modules.remote]\nsource = \"" + remoteRef + "\"\n"
	source[model.DataFile] = "functions:\n  remote/gone:\n    inputs: [a]\n" +
		"  other/lint:\n    inputs: [a]\n  remote/bind:\n    inputs: [a]\n" +
		"  py/test:\n    inputs: [a]\n"

	for name, tc := range map[string]struct {
		names []string
		want  []Misnamed
	}{
		"some not there": {
			[]string{"again/lint", "py/docsPage", "py/test", "remote/bind/check"},
			[]Misnamed{
				{Name: "tests", File: pyFile, Line: 6},
				{Name: "remote/gone", File: model.DataFile, Line: 2},
				{Name: "other/lint", File: model.DataFile, Line: 4},
			},
		},
		"all there": {
			[]string{pyLint, pyDocs, pyTest, "py/tests", remoteBind, "remote/gone", "other/lint"},
			nil,
		},
	} {
		files, got, err := DataFiles(t.Context(), source, tc.names)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		slices.SortStableFunc(got, func(a, b Misnamed) int { return len(b.File) - len(a.File) })

		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: DataFiles = %+v\nwant %+v", name, got, tc.want)
		}

		if !slices.Equal(files, []string{model.DataFile, pyFile}) {
			t.Errorf("%s: it read %q", name, files)
		}
	}

	files, got, err := DataFiles(t.Context(), python(""), []string{pyLint})
	if files != nil || got != nil || err != nil {
		t.Errorf("without a file: DataFiles = %v, %v, %v", files, got, err)
	}

	if _, _, err := DataFiles(t.Context(), python("functions: 1\n"), nil); err == nil {
		t.Error("DataFiles passed a file it can't read")
	}
}
