// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// engineSetter is the setter of the engine in engineWorkflow.
const engineSetter = " # kpt-set: registry.dagger.io/engine:" +
	"${dagger.toml}@${dagger.toml@digest}"

const engineWorkflow = `name: check
jobs:
  check:
    steps:
    - uses: actions/checkout@abc # kpt-set: x
      with:
        version: keep-me
    - uses: ./.github/actions/dagger
      with:
        # The CLI matches the engine.
        version: v0.1.0 # kpt-set: ${dagger.toml}
        sha256: 00 # kpt-set: ${dagger.toml@linux/amd64}
        engine: registry.dagger.io/engine:v0.1.0@sha256:00` + engineSetter + `
    - run: dagger check
`

func TestPinEngine(t *testing.T) {
	values := map[string]string{
		versionSetter: "v1.0.0-beta.30", digestSetter: "sha256:e2", cliSetter + "linux/amd64": "e3",
	}

	got, err := pinEngine(engineWorkflow, values)
	if err != nil {
		t.Fatal(err)
	}

	want := strings.NewReplacer(
		"engine:v0.1.0@sha256:00 #", "engine:v1.0.0-beta.30@sha256:e2 #",
		"version: v0.1.0 #", "version: v1.0.0-beta.30 #",
		"sha256: 00 #", "sha256: e3 #",
	).Replace(engineWorkflow)
	if got != want {
		t.Errorf("pinEngine =\n%s\nwant\n%s", got, want)
	}

	for name, bad := range map[string]string{
		"no engine": strings.Replace(engineWorkflow,
			"        engine: registry.dagger.io/engine:v0.1.0@sha256:00"+engineSetter+"\n", "", 1),
		"a version with no setter": strings.Replace(engineWorkflow,
			"version: v0.1.0 # kpt-set: ${dagger.toml}", "version: v0.1.0", 1),
		"an engine with no setter": strings.Replace(engineWorkflow, engineSetter, "", 1),
		"a checksum with no setter": strings.Replace(engineWorkflow,
			" # kpt-set: ${dagger.toml@linux/amd64}", "", 1),
		"no checksum": strings.Replace(engineWorkflow,
			"        sha256: 00 # kpt-set: ${dagger.toml@linux/amd64}\n", "", 1),
		"a value its setter does not match": strings.Replace(engineWorkflow,
			"engine: registry.dagger.io", "engine: elsewhere.example", 1),
	} {
		if _, err := pinEngine(bad, values); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	const other = "name: other\njobs: {}\n"
	if got, err := pinEngine(other, values); err != nil || got != other {
		t.Errorf("a workflow without the action changed: %q, %v", got, err)
	}
}

// A release's checksums list each platform's CLI archive; only a SHA-256 of
// the archive for the version and platform asked for will do.
func TestCLIChecksum(t *testing.T) {
	amd := strings.Repeat("a", 64)

	checksums := strings.Repeat("c", 64) + "  dagger_v1.0.0_darwin_amd64.tar.gz\n" +
		amd + "  dagger_v1.0.0_linux_amd64.tar.gz\n" +
		"abc  dagger_v1.0.0_linux_arm64.tar.gz\n"
	if got, err := cliChecksum(checksums, "v1.0.0", "linux/amd64"); err != nil || got != amd {
		t.Errorf("cliChecksum(linux/amd64) = %q, %v, want %q", got, err, amd)
	}

	if _, err := cliChecksum(checksums, "v1.0.0", "linux/arm64"); err == nil {
		t.Error("cliChecksum accepted a checksum that is no SHA-256")
	}

	if _, err := cliChecksum(checksums, "v2.0.0", "linux/amd64"); err == nil {
		t.Error("cliChecksum found an archive of another version")
	}
}
