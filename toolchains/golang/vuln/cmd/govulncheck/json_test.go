// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"testing"
)

func TestUpgrades(t *testing.T) {
	finding := func(osv, fixed, module, function string) string {
		return `{"finding":{"osv":"` + osv + `","fixed_version":"` + fixed +
			`","trace":[{"module":"` + module + `","function":"` + function + `"}]}}` + "\n"
	}
	report := `{"config":{"protocol_version":"v1.0.0"}}` + "\n" +
		finding("GO-1", "v0.36.0", "golang.org/x/net", "Parse") +
		finding("GO-2", "v0.38.0", "golang.org/x/net", "Get") +
		finding("GO-3", "v0.37.0", "golang.org/x/net", "Do") +
		finding("GO-4", "v1.2.0", "example.com/imported", "") +
		finding("GO-5", "v1.27.5", "stdlib", "Read") +
		finding("GO-6", "v1.27.5", "toolchain", "Run") +
		finding("GO-7", "", "example.com/unfixed", "F") +
		finding("GO-8", "v2.0.1", "example.com/a", "F")
	got, err := upgrades(report)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"example.com/a@v2.0.1", "golang.org/x/net@v0.38.0"}
	if !slices.Equal(got, want) {
		t.Errorf("upgrades = %v, want %v", got, want)
	}
	if _, err := upgrades("{not json"); err == nil {
		t.Error("upgrades read a report that is not JSON")
	}
}
