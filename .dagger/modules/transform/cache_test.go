// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

// A module skips the volumes of every module it does not reach through its
// clients, and keeps its own and those of the clients of its clients.
func TestSkipped(t *testing.T) {
	const config = `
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
	got, err := skipped("check", config)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"mod(cargotoolchains/cargo)"}; !slices.Equal(got, want) {
		t.Errorf("skipped = %q, want %q", got, want)
	}
	got, err = skipped("cargo", config)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"mod(checktoolchains/a/check)", "mod(golangtoolchains/golang)", "mod(wolfitoolchains/wolfi)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("skipped = %q, want %q", got, want)
	}
	if _, err := skipped("none", config); err == nil {
		t.Error("skipped a module dagger.toml does not record")
	}
}
