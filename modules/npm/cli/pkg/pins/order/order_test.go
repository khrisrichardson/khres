// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package order_test

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/pins/order"
)

// Importing this package registers the order of npm packages of the public registry,
// which are what Package names, and of no other pin.
func TestPackage(t *testing.T) {
	for purl, want := range map[string]string{
		"pkg:npm/prettier":   "prettier",
		"pkg:npm/@team/tool": "@team/tool",
		"pkg:npm/tool?repository_url=https://npm.example.com": "",
		"pkg:cargo/tool": "",
	} {
		pin := &marker.Pin{Purl: purl}
		if got, ok := order.Package(pin); got != want || ok != (want != "") {
			t.Errorf("Package(%s) = %q, %t; want %q", purl, got, ok, want)
		}

		compare, ok := pins.OrderOfPin(pin)
		if ok != (want != "") {
			t.Errorf("%s has an order: %t", purl, ok)
		}

		if !ok {
			continue
		}

		if got, err := compare("1.9.0", "1.10.0"); err != nil || got >= 0 {
			t.Errorf("1.9.0 against 1.10.0 of %s = %d, %v; want it below", purl, got, err)
		}

		if got, err := compare("1.9", "1.10.0"); err == nil {
			t.Errorf("1.9, a range, against 1.10.0 of %s = %d; want an error", purl, got)
		}
	}
}
