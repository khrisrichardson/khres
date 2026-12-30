// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

// A pin that names a mirror moves by what the report says of the public package, confirmed
// at the public registry, and its marker stays as it is.
func TestRunMirrored(t *testing.T) {
	at := func(version string) string {
		return "a: " + version + " # pin: " + scoped +
			"?repository_url=https://npm.example.com/remote\n"
	}

	source := tree.Files{
		goodFile:    at(npmOld),
		policy.File: "registryAliases: {npm.example.com/remote: registry.npmjs.org}\n",
	}

	got, err := Run(t.Context(), source,
		reportOf(dep(t, scoped, npmOld, "", offer{npmNew, ""})), versionsOf(t, scopedName, false))
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Written) != 1 || got.Written[goodFile] != at(npmNew) {
		t.Errorf("Written = %v; want %s at %s", got.Written, goodFile, npmNew)
	}

	ended(t, got, true, "", "")
}
