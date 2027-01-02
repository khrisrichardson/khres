// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package registry

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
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

// A registry whose datasource or host other pins are looked up by is refused, by how to
// write those.
func TestCheck_Elsewhere(t *testing.T) {
	const gitHub, other = "pkg:github", "pkg:generic"

	for of, purl := range map[string]string{
		"docker": "pkg:oci", "go": "pkg:golang", "github-tags": gitHub, "github-releases": gitHub,
		"git-tags": other, "git-refs": other, "custom.newest": other,
	} {
		p := planted(func(p *Kind) { p.Datasource = of })

		err := check(&p, nil)
		if want := of + " is what pins of " + purl + " are"; err == nil ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("the datasource %s: %v; want an error that says %q", of, err, want)
		}
	}

	for host, purl := range map[string]string{
		"github.com": gitHub, hosts.GoProxy: "pkg:golang",
	} {
		p := planted(func(p *Kind) { p.Hosts = append(p.Hosts, host) })

		err := check(&p, nil)
		if want := host + " is where pins of " + purl + " are"; err == nil ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("the host %s: %v; want an error that says %q", host, err, want)
		}
	}
}

// A registry that breaks a rule is refused by it.
func TestCheck(t *testing.T) {
	const (
		notOwn = "not one by https"
		noType = "no type of purl"
		noHost = "no address"
	)

	for name, c := range map[string]struct {
		change func(p *Kind)
		says   string
	}{
		"holds to all":   {change: func(*Kind) {}},
		"another of apk": {change: func(p *Kind) { p.Type, p.Namespace = "apk", "alpine" }},
		"Alpine": {change: func(p *Kind) {
			p.Type, p.Namespace, p.Datasource = Apk, "alpine", Apk
		}},
		"a port": {change: func(p *Kind) { p.Hosts = []string{"gems.example.com:8443"} }},
		"with an address": {change: func(p *Kind) {
			p.Before, p.Address, p.Example = "a+", "a+https://gems.example.com/x", "a+https://b.example"
		}},
		"no type":       {func(p *Kind) { p.Type = "" }, noType},
		"a capital":     {func(p *Kind) { p.Type = "Gem" }, noType},
		"a space":       {func(p *Kind) { p.Type = "ruby gem" }, `"ruby gem" is no type of purl: write`},
		"a slash":       {func(p *Kind) { p.Type = "gem/a" }, noType},
		"a digit first": {func(p *Kind) { p.Type = "7z" }, noType},
		"images":        {func(p *Kind) { p.Type = "oci" }, "no one kind"},
		"Go modules":    {func(p *Kind) { p.Type = "golang" }, "no one kind"},
		"no public one": {change: func(p *Kind) { p.Hosts = nil }},
		"no host for its address": {
			func(p *Kind) { p.Hosts, p.Address = nil, "https://gems.example.com" }, notOwn,
		},
		"an address":   {func(p *Kind) { p.Hosts = []string{"a.example/x"} }, "no address: write"},
		"a tab":        {func(p *Kind) { p.Hosts = []string{"a.example\t"} }, noHost},
		"a line":       {func(p *Kind) { p.Hosts = []string{"a.example\n"} }, noHost},
		"no host":      {func(p *Kind) { p.Hosts = []string{""} }, noHost},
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

// A Python package goes by one form of its name, which is its own form.
func TestNormalized(t *testing.T) {
	for name, want := range map[string]string{
		"tool": "tool", "My-Tool": "my-tool", "jaraco.context": "jaraco-context",
		"a_b": "a-b", "A-_.b--c": "a-b-c",
	} {
		if got := normalized(name); got != want || normalized(got) != got {
			t.Errorf("normalized(%s) = %s; want %s", name, got, want)
		}
	}
}
