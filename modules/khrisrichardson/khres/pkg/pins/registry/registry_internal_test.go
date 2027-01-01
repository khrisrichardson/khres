// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"strings"
	"testing"
)

// planted returns a registry that can be registered, as change leaves it.
func planted(change func(p *Kind)) Kind {
	p := Kind{
		Type: "gem", Hosts: []string{"gems.example.com"}, Datasource: "rubygems",
		Example: "https://gems.example.com/mirror",
	}
	change(&p)

	return p
}

// Each registry here holds to the rules that one registered elsewhere does.
func TestKnown(t *testing.T) {
	all := known()
	for i := range all {
		if err := check(&all[i], all[:i]); err != nil {
			t.Errorf("pkg:%s: %v", all[i].Type, err)
		}
	}
}

// A registry that breaks a rule is refused by it.
func TestCheck(t *testing.T) {
	const notOwn = "not one by https"

	for name, c := range map[string]struct {
		change func(p *Kind)
		says   string
	}{
		"holds to all":   {change: func(*Kind) {}},
		"another of apk": {change: func(p *Kind) { p.Type, p.Namespace = "apk", "alpine" }},
		"with an address": {change: func(p *Kind) {
			p.Before, p.Address, p.Example = "a+", "a+https://gems.example.com/x", "a+https://b.example"
		}},
		"no type":       {func(p *Kind) { p.Type = "" }, "no type of purl"},
		"a capital":     {func(p *Kind) { p.Type = "Gem" }, "no type of purl"},
		"images":        {func(p *Kind) { p.Type = "oci" }, "no one kind"},
		"Go modules":    {func(p *Kind) { p.Type = "golang" }, "no one kind"},
		"no public one": {change: func(p *Kind) { p.Hosts = nil }},
		"no host for its address": {
			func(p *Kind) { p.Hosts, p.Address = nil, "https://gems.example.com" }, notOwn,
		},
		"an address":   {func(p *Kind) { p.Hosts = []string{"a.example/x"} }, "no address"},
		"no source":    {func(p *Kind) { p.Datasource = "" }, "no datasource"},
		"another host": {func(p *Kind) { p.Address = "https://b.example" }, notOwn},
		"http":         {func(p *Kind) { p.Address = "http://gems.example.com" }, notOwn},
		"a login":      {func(p *Kind) { p.Address = "https://a:b@gems.example.com" }, notOwn},
		"no example":   {func(p *Kind) { p.Example = "" }, "example"},
		"not its form": {func(p *Kind) { p.Before = "sparse+" }, "example"},
		"an ecosystem": {change: func(p *Kind) { p.Ecosystem = "RubyGems" }},
		"an ecosystem with no public one": {
			func(p *Kind) { p.Ecosystem, p.Hosts = "RubyGems", nil }, "a public registry, and it has none",
		},
		"npm's again":  {func(p *Kind) { p.Type = "npm" }, "registered already"},
		"every apk":    {func(p *Kind) { p.Type = "apk" }, "pkg:apk/wolfi is registered"},
		"npm's source": {func(p *Kind) { p.Datasource = "npm" }, "is that of pkg:npm"},
		"npm's host": {
			func(p *Kind) { p.Hosts = append(p.Hosts, "registry.npmjs.org") }, "one of pkg:npm",
		},
	} {
		p := planted(c.change)
		err := check(&p, known())

		switch {
		case c.says == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)):
			t.Errorf("%s: %v; want an error that says %q", name, err, c.says)
		}
	}
}
