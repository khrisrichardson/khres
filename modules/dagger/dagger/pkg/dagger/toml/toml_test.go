// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toml

import (
	"maps"
	"slices"
	"testing"
)

// toolDir is the directory of the tests' tool module.
const toolDir = "modules/o/r/cmd/tool"

func TestModules(t *testing.T) {
	got, err := Modules(`
[modules.tool]
source = "modules/o/r/cmd/tool/"

[modules.mod]
source = ".dagger/modules/mod"


[modules.go-sdk]
source = "github.com/dagger/go-sdk@v1.0.0"
`)

	want := map[string]string{
		"tool": toolDir,
		"mod":  ".dagger/modules/mod",
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("Modules = %v, %v, want %v", got, err, want)
	}

	if _, err := Modules("[modules"); err == nil {
		t.Error("Modules parsed a malformed dagger.toml")
	}
}

func TestTargetVersion(t *testing.T) {
	got, err := TargetVersion(`
[modules.go-sdk]
source = "github.com/dagger/go-sdk"

[modules.go-sdk.settings]
targetVersion = "v1.0.0-beta.30"

[sdks.go]
module = "go-sdk"
`)
	if err != nil || got != "v1.0.0-beta.30" {
		t.Errorf("TargetVersion = %q, %v", got, err)
	}
}

// Clients reads every SDK scope's clients, by the scope's directory, each path
// cleaned.
func TestClients(t *testing.T) {
	got, err := Clients(`
[sdks.go]
module = "go-sdk"

[sdks.go.scopes."modules/o/r/cmd/tool"]
is-module = true
name = "tool"
clients = ["./modules/p/q/cmd/a", "./modules/p/q/cmd/b"]

[sdks.go.scopes.".dagger/modules/mod/"]
is-module = true
name = "mod"
`)

	want := map[string][]string{
		toolDir: {
			"modules/p/q/cmd/a", "modules/p/q/cmd/b",
		},
	}
	if err != nil || !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Clients = %v, %v, want %v", got, err, want)
	}

	if _, err := Clients("[sdks"); err == nil {
		t.Error("Clients parsed a malformed dagger.toml")
	}
}

// SDKModules reads the module of each SDK.
func TestSDKModules(t *testing.T) {
	got, err := SDKModules(`
[modules.go-sdk]
source = "github.com/dagger/go-sdk"

[sdks.go]
module = "go-sdk"

[sdks.go.scopes."modules/o/r/cmd/tool"]
name = "tool"
`)

	want := map[string]string{"go": "go-sdk"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("SDKModules = %v, %v, want %v", got, err, want)
	}

	if _, err := SDKModules("[sdks"); err == nil {
		t.Error("SDKModules parsed a malformed dagger.toml")
	}
}

// A source in the workspace is a path; one elsewhere starts with a host.
func TestLocal(t *testing.T) {
	for source, want := range map[string]bool{
		toolDir:                    true,
		".dagger/modules/mod":      true,
		"./m":                      true,
		"../m":                     true,
		"github.com/dagger/go-sdk": false,
	} {
		if got := local(source); got != want {
			t.Errorf("local(%q) = %v, want %v", source, got, want)
		}
	}
}
