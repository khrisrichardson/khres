// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package daggertoml

import (
	"maps"
	"slices"
	"testing"
)

func TestModules(t *testing.T) {
	got, err := Modules(`
[modules.tool]
source = "toolchains/o/r/cmd/tool/"

[modules.mod]
source = ".dagger/modules/mod"


[modules.go-sdk]
source = "github.com/dagger/go-sdk@v1.0.0"
`)

	want := map[string]string{
		"tool": "toolchains/o/r/cmd/tool",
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

[sdks.go.scopes."toolchains/o/r/cmd/tool"]
is-module = true
name = "tool"
clients = ["./toolchains/p/q/cmd/a", "./toolchains/p/q/cmd/b"]

[sdks.go.scopes.".dagger/modules/mod/"]
is-module = true
name = "mod"
`)

	want := map[string][]string{
		"toolchains/o/r/cmd/tool": {
			"toolchains/p/q/cmd/a", "toolchains/p/q/cmd/b",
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

[sdks.go.scopes."toolchains/o/r/cmd/tool"]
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
