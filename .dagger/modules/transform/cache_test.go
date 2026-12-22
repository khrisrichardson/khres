// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"slices"
	"testing"
)

// testConfig records a check module, the tools it reaches and one it does
// not.
const testConfig = `
[modules.check]
source = "modules/a/check"

[modules.golang]
source = "modules/golang"

[modules.wolfi]
source = "modules/wolfi"

[modules.cargo]
source = "modules/cargo"

[modules.go-sdk]
source = "github.com/example/go-sdk@abc"

[sdks.go.scopes."modules/a/check"]
clients = ["./modules/golang"]

[sdks.go.scopes."modules/golang"]
clients = ["./modules/wolfi"]
`

// A module skips the volumes of every module it does not reach through its
// clients, and restores its own and those of the clients of its clients.
func TestSkipped(t *testing.T) {
	got, err := skipped("check", testConfig)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"mod(cargomodules/cargo)"}; !slices.Equal(got, want) {
		t.Errorf("skipped = %q, want %q", got, want)
	}

	got, err = skipped("cargo", testConfig)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"mod(checkmodules/a/check)", "mod(golangmodules/golang)", "mod(wolfimodules/wolfi)",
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

	want := []string{"mod(checkmodules/a/check)", "mod(golangmodules/golang)"}
	if !slices.Equal(got, want) {
		t.Errorf("kept = %q, want %q", got, want)
	}

	if _, err := kept("none", testConfig); err == nil {
		t.Error("kept a module dagger.toml does not record")
	}
}

// Caches adds each module's skip and keep to the plan, and keeps the rest of
// each module as the plan has it.
func TestWithCaches(t *testing.T) {
	plan := `[{"daggerModule":"check","checks":["check/lint"],"collections":[]}]`

	got, err := withCaches(plan, testConfig)
	if err != nil {
		t.Fatal(err)
	}

	var modules []struct {
		Module string   `json:"daggerModule"`
		Checks []string `json:"checks"`
		Skip   []string `json:"skip"`
		Keep   []string `json:"keep"`
	}
	if err := json.Unmarshal([]byte(got), &modules); err != nil {
		t.Fatal(err)
	}

	wantSkip, _ := skipped("check", testConfig)
	wantKeep, _ := kept("check", testConfig)

	if len(modules) != 1 || modules[0].Module != "check" ||
		!slices.Equal(modules[0].Checks, []string{"check/lint"}) ||
		!slices.Equal(modules[0].Skip, wantSkip) || !slices.Equal(modules[0].Keep, wantKeep) {
		t.Errorf("withCaches = %s", got)
	}

	if _, err := withCaches(`[{"daggerModule":"absent"}]`, testConfig); err == nil {
		t.Error("withCaches of a module dagger.toml does not record: want an error")
	}
}
