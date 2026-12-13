// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// testConfig records a check module, the tools it reaches and one it does
// not.
const testConfig = `
[modules.check]
source = "toolchains/a/check"

[modules.golang]
source = "toolchains/golang"

[modules.wolfi]
source = "toolchains/wolfi"

[modules.cargo]
source = "toolchains/cargo"

[modules.go-sdk]
source = "github.com/example/go-sdk@abc"

[sdks.go.scopes."toolchains/a/check"]
clients = ["./toolchains/golang"]

[sdks.go.scopes."toolchains/golang"]
clients = ["./toolchains/wolfi"]
`

// A module skips the volumes of every module it does not reach through its
// clients, and restores its own and those of the clients of its clients.
func TestSkipped(t *testing.T) {
	got, err := skipped("check", testConfig)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"mod(cargotoolchains/cargo)"}; !slices.Equal(got, want) {
		t.Errorf("skipped = %q, want %q", got, want)
	}

	got, err = skipped("cargo", testConfig)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"mod(checktoolchains/a/check)", "mod(golangtoolchains/golang)", "mod(wolfitoolchains/wolfi)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("skipped = %q, want %q", got, want)
	}

	if _, err := skipped("none", testConfig); err == nil {
		t.Error("skipped a module dagger.toml does not record")
	}
}

// A check job keeps the volumes of its module and its own clients, but not
// those of the clients of its clients.
func TestKept(t *testing.T) {
	got, err := kept("check", testConfig)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"mod(checktoolchains/a/check)", "mod(golangtoolchains/golang)"}
	if !slices.Equal(got, want) {
		t.Errorf("kept = %q, want %q", got, want)
	}

	if _, err := kept("none", testConfig); err == nil {
		t.Error("kept a module dagger.toml does not record")
	}
}
