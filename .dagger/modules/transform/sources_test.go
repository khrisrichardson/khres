// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

const commit = "494aebd61a97f37ecc89458445b1a659d9d23633"

func TestSourcesIn(t *testing.T) {
	contents := "# Built from source: its releases carry checksum files\n" +
		"# alone, unsigned.\n" +
		"GITHUB_COM_X_X_GIT: v1.2.3@sha1:" + commit + " # kpt-set: ${x}@sha1:${y}\n" +
		"# A package, not built here.\n" +
		"X_APK: x=1.2.3-r0 # kpt-set: ${x}\n"

	got, err := sourcesIn("toolchains/x/x/cmd/x/env.yaml", contents)
	if err != nil {
		t.Fatal(err)
	}

	want := builtFromSource{
		dir:    "toolchains/x/x/cmd/x",
		reason: "its releases carry checksum files alone, unsigned",
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("sourcesIn = %+v, want [%+v]", got, want)
	}
}

func TestSourcesInWantsAReason(t *testing.T) {
	for name, contents := range map[string]string{
		"no comment":       "X_GIT: v1@sha1:" + commit + "\n",
		"another comment":  "# Pinned for a fix.\nX_GIT: v1@sha1:" + commit + "\n",
		"empty reason":     "# Built from source: .\nX_GIT: v1@sha1:" + commit + "\n",
		"comment too high": "# Built from source: a reason.\n\nX_GIT: v1@sha1:" + commit + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := sourcesIn("a/env.yaml", contents)
			if err == nil || !strings.Contains(err.Error(), "a/env.yaml pins X_GIT") {
				t.Errorf("sourcesIn error = %v, want one naming the pin", err)
			}
		})
	}
}

func TestSourcesInSkipsOtherPins(t *testing.T) {
	got, err := sourcesIn("a/env.yaml", "X_IMAGE: x:v1@sha256:"+commit+commit[:24]+"\n")
	if err != nil || len(got) != 0 {
		t.Errorf("sourcesIn = %+v, %v; want none", got, err)
	}
}
