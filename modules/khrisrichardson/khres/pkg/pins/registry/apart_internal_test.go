// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"strings"
	"testing"
)

// A kind that a registered one has the packages of is refused, whichever of the two states
// no namespace, and one of another namespace is not.
func TestApart(t *testing.T) {
	const registered, one = "registered already", "first"

	for name, c := range map[string]struct{ namespace, other, says string }{
		"one namespace":     {one, one, registered},
		"every one of it":   {"", one, registered},
		"one of every one":  {one, "", registered},
		"no namespace":      {"", "", registered},
		"another namespace": {one, "second", ""},
	} {
		k := planted(func(p *Kind) { p.Namespace = c.namespace })
		others := []Kind{{
			Type: k.Type, Namespace: c.other, Hosts: []string{"b.example"}, Datasource: "other",
		}}

		err := apart(&k, others)
		if c.says == "" && err != nil ||
			c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("%s: %v; want %q", name, err, c.says)
		}
	}
}

// A host is its name in lower case alone.
func TestIsNoHost(t *testing.T) {
	for host, want := range map[string]bool{
		"a.example": false, "a.example:8443": false,
		"": true, "A.example": true, "a.example/x": true, "a@b.example": true,
	} {
		if got := isNoHost(host); got != want {
			t.Errorf("isNoHost(%q) = %t; want %t", host, got, want)
		}
	}
}
