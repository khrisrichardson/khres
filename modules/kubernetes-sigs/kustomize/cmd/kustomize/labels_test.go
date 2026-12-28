// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

const npmRoot = "modules/npm/cli"

// npmMain is the start of a function's main package, as labelsOf reads it.
const npmMain = `// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Command transform is the KRM function that keeps npm package pins current. With a
// directory argument it updates that package in place.
package main
`

// An image's labels come from its module's path, its main package's SPDX
// line and the first sentence of that package's doc.
func TestLabelsOf(t *testing.T) {
	mod := "module github.com/khrisrichardson/khres/" + npmRoot + "\n\ngo 1.27.4\n"

	got, err := labelsOf(npmRoot, "khres-npm-cli", mod, "main.go", npmMain)
	if err != nil {
		t.Fatal(err)
	}

	dir := "https://github.com/khrisrichardson/khres/tree/HEAD/" + npmRoot

	want := []label{
		{labelDescription, "Command transform is the KRM function that keeps npm package pins current."},
		{labelDocumentation, dir},
		{labelLicenses, "Apache-2.0"},
		{labelSource, "https://github.com/khrisrichardson/khres"},
		{labelTitle, "khres-npm-cli"},
		{labelURL, dir},
	}
	if !slices.Equal(got, want) {
		t.Errorf("labelsOf =\n%v\nwant\n%v", got, want)
	}
}

// A module whose path does not end in its directory, a main package with no
// SPDX line or no doc, gives no labels, rather than wrong ones.
func TestLabelsOfRefuses(t *testing.T) {
	mod := "module github.com/khrisrichardson/khres/" + npmRoot + "\n"

	cases := map[string]struct{ root, mod, main string }{
		"elsewhere":  {gitRoot, mod, npmMain},
		"no license": {npmRoot, mod, "// Command transform does.\npackage main\n"},
		// REUSE-IgnoreStart
		"no doc": {npmRoot, mod, "// SPDX-License-Identifier: Apache-2.0\n\npackage main\n"},
		// REUSE-IgnoreEnd
	}
	for name, c := range cases {
		if _, err := labelsOf(c.root, "t", c.mod, "main.go", c.main); err == nil {
			t.Errorf("%s: labelsOf gave labels, want an error", name)
		}
	}
}
