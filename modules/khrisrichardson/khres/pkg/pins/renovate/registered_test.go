// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package renovate_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/registry"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/renovate"
)

// The registry of Elixir packages, which no package of this library registers, and a mirror.
const (
	hexHost = "hex.pm"
	files   = "repo.hex.pm"
	mirror  = "https://hex.example.com/mirror"
	tool    = "pkg:hex/tool"
)

// Both the types of their purls and Renovate's names for their registries.
const (
	elixir  = "hex"
	charted = "helm"
)

// charts is a server of Helm charts, which have no public registry.
const charts = "https://charts.example.com/stable"

// Alpine's packages, which are in the format of Wolfi's.
const (
	alpine    = "dl-cdn.alpinelinux.org"
	alpineGit = "pkg:apk/alpine/git"
	wolfiGit  = "pkg:apk/wolfi/git"
)

// TestMain registers the kinds, as a package outside this library does in its init.
func TestMain(m *testing.M) {
	registry.Register(registry.Kind{
		Type: elixir, Hosts: []string{hexHost, files}, Datasource: elixir,
		Versioning: "hex", Example: mirror,
	})
	registry.Register(registry.Kind{Type: charted, Datasource: charted, Example: charts})
	registry.Register(registry.Kind{
		Type: "gem", Hosts: []string{"gems.example.com"}, Datasource: "rubygems",
		Example: "https://gems.example.com", Undated: true,
	})
	registry.Register(registry.Kind{
		Type: "apk", Namespace: "alpine", Hosts: []string{alpine}, Datasource: registry.Apk,
		Name: func(_, name string) string { return name }, After: "?arch=x86_64",
		Example: "https://apk.example.com/main?arch=x86_64", Whole: true,
	})

	code := m.Run()

	// One refused stays so, and nothing is read or asked from then on, so it comes last.
	if err := refused(); err != nil {
		fmt.Fprintln(os.Stderr, err)

		code = 1
	}

	os.Exit(code)
}

// refused returns an error unless a registry registered twice makes both the policy and a
// lookup fail, naming it.
func refused() error {
	registry.Register(registry.Kind{
		Type: elixir, Hosts: []string{"b.example"}, Datasource: "b", Example: mirror,
	})

	_, read := policy.Read("")
	_, asked := renovate.Ask(nil, &policy.Policy{})

	for of, err := range map[string]error{"policy": read, "lookup": asked} {
		if err == nil || !strings.Contains(err.Error(), "pkg:hex is registered already") {
			return fmt.Errorf("the %s with a registry refused: %w", of, err)
		}
	}

	return nil
}

// question is what Renovate is asked about a pin, by the names it has.
type question struct {
	PackageName string `json:"packageName"`
	Datasource  string `json:"datasource"`
	RegistryURL string `json:"registryUrl"`
	Versioning  string `json:"versioning"`
}

// ask returns the host that is asked about purl under rules, the first question, and the
// configuration, or why none is.
func ask(t *testing.T, rules, purl string) (host string, q question, config, why string) {
	t.Helper()

	p, err := policy.Read(rules)
	if err != nil {
		t.Fatal(err)
	}

	asked, err := renovate.Ask([]renovate.Pin{{Purl: purl, Version: "1.2.3"}}, p)
	if err != nil {
		t.Fatal(err)
	}

	if len(asked.Runs) != 1 {
		found, _ := asked.Found(nil)

		return "", question{}, "", found[0].Why
	}

	var questions []question
	if err := json.Unmarshal([]byte(asked.Runs[0].Packages), &questions); err != nil {
		t.Fatal(err)
	}

	return asked.Runs[0].Registry, questions[0], asked.Runs[0].Config, ""
}

// A pin of a registered type is looked up at its public registry, as those of this library
// are.
func TestRegistered_Lookup(t *testing.T) {
	host, q, _, why := ask(t, "", tool)
	want := question{PackageName: "tool", Datasource: elixir, Versioning: "hex"}

	if host != hexHost || q != want {
		t.Errorf("asked %s about %+v (%s); want %+v of %s", host, q, why, want, hexHost)
	}

	host, q, _, why = ask(t, "", "pkg:pypi/my-tool")
	if host != "pypi.org" || q != (question{PackageName: "my-tool", Datasource: registry.PyPI}) {
		t.Errorf("asked %s about %+v (%s); want the Python package of PyPI", host, q, why)
	}

	host, _, _, why = ask(t, "", "pkg:cran/tool")
	if host != "" || !strings.Contains(why, "pkg:npm, pkg:cargo, pkg:pypi, pkg:apk/wolfi") {
		t.Errorf("a type nobody registered: %q", why)
	}
}

// The registry that the update policy names is asked in place of the public one, and none of
// the public one's hosts is.
func TestRegistered_Mirror(t *testing.T) {
	const of = "packageRules:\n- description: a\n  matchDatasources: [hex]\n"

	host, q, config, why := ask(t, of+"  registryUrls: ['"+mirror+"/']\n", tool)
	if host != "hex.example.com" || q.RegistryURL != mirror || q.PackageName != "tool" {
		t.Errorf("asked %s about %+v (%s); want the mirror", host, q, why)
	}

	for _, public := range []string{hexHost, files} {
		if !strings.Contains(config, "https://"+public+"/") {
			t.Errorf("%s is not barred:\n%s", public, config)
		}
	}

	if _, err := policy.Read("registryAliases: {hex.example.com: hex.pm}\n"); err != nil {
		t.Errorf("a mirror of it, by registryAliases: %v", err)
	}
}

// Of two kinds with one datasource, a rule that names the packages of one leaves those of the
// other alone, and one that names the datasource alone is for both.
func TestRegistered_Shared(t *testing.T) {
	const of = "packageRules:\n- description: a\n  matchDatasources: [apk]\n"

	for name, c := range map[string]struct{ rule, wolfi, alpine string }{
		"Wolfi's":  {"  matchDepNames: ['pkg:apk/wolfi/**']\n", "a.example", alpine},
		"Alpine's": {"  matchDepNames: ['pkg:apk/alpine/**']\n", "packages.wolfi.dev", "a.example"},
	} {
		rules := of + c.rule + "  registryUrls: ['https://a.example/os?arch=x86_64']\n"

		for purl, want := range map[string]string{wolfiGit: c.wolfi, alpineGit: c.alpine} {
			host, q, _, why := ask(t, rules, purl)
			if host != want || q.PackageName != "git" || q.Datasource != registry.Apk {
				t.Errorf("%s registry: %s asked %s about %+v (%s); want %s", name, purl, host, q, why, want)
			}
		}
	}

	const span = "9.9.9"

	for rule, want := range map[string][]bool{
		"": {true, true}, "  matchDepNames: ['pkg:apk/wolfi/**']\n": {true, false},
		"  matchDepNames: ['pkg:apk/alpine/git']\n": {false, true},
	} {
		for i, purl := range []string{wolfiGit, alpineGit} {
			_, _, config, why := ask(t, of+rule+"  allowedVersions: '< "+span+"'\n", purl)
			if got := strings.Contains(config, span); got != want[i] || config == "" {
				t.Errorf("%q: the range is for %s: %t (%s); want %t", rule, purl, got, why, want[i])
			}
		}
	}
}

// A rule that names a registry for more than one kind is refused, by what to write, and so is
// one for part of a registry that is read whole.
func TestRegistered_Ambiguous(t *testing.T) {
	const (
		of = "packageRules:\n- description: a\n  matchDatasources: [apk]\n" +
			"  registryUrls: ['https://a.example/os?arch=x86_64']\n"
		both = "as pkg:apk/wolfi/** or pkg:apk/alpine/**"
	)

	for names, says := range map[string]string{
		"":                                       both,
		"['pkg:apk/*/git']":                      both,
		"['pkg:apk/wolfi/**', pkg:apk/alpine/a]": both,
		"['pkg:apk/wolfi/git']":                  "have it name pkg:apk/wolfi/** alone",
		"['pkg:apk/alpine/**', pkg:apk/alpine/a]": "have it name pkg:apk/alpine/** alone",
	} {
		rule := of
		if names != "" {
			rule += "  matchDepNames: " + names + "\n"
		}

		if _, err := policy.Read(rule); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("for %s: %v; want an error that says %q", names, err, says)
		}
	}
}

// A package of another registry, whose name is its owner's alone, is asked about nowhere.
func TestRegistered_Elsewhere(t *testing.T) {
	host, q, _, why := ask(t, "", tool+"?repository_url=https://own.example.com/simple")
	if host != "" || !strings.Contains(why, "own.example.com") {
		t.Errorf("asked %s about %+v (%s); want nowhere", host, q, why)
	}
}

// A pin of a kind with no public registry is looked up at the one its purl names, and one
// that names none, or one that is not by https, nowhere.
func TestRegistered_NoPublic(t *testing.T) {
	const chart = "pkg:helm/chart"

	named := chart + "?repository_url=" + charts

	pins, err := marker.Read("a.yaml", "a: 1.2.3 # pin: "+named+"\n")
	if err != nil || len(pins) != 1 || pins[0].Written != named {
		t.Fatalf("read %+v, %v; want one pin of %s", pins, err, named)
	}

	host, q, _, why := ask(t, "", pins[0].Purl)
	want := question{PackageName: "chart", Datasource: charted, RegistryURL: charts}

	if host != "charts.example.com" || q != want {
		t.Errorf("asked %s about %+v (%s); want %+v", host, q, why, want)
	}

	for of, says := range map[string]string{
		"": "no public registry", "?repository_url=http://charts.example.com": "no address by https",
		"?download_url=" + charts + "/chart.tgz": "no public registry",
	} {
		if host, q, _, why := ask(t, "", chart+of); host != "" || !strings.Contains(why, says) {
			t.Errorf("%s: asked %s about %+v (%s); want nowhere, for %s", of, host, q, why, says)
		}
	}

	_, err = policy.Read("packageRules:\n- description: a\n  matchDatasources: [helm]\n" +
		"  registryUrls: ['" + charts + "']\n")
	if err == nil || !strings.Contains(err.Error(), "kind has none") {
		t.Errorf("a registry in place of a public one there is none of = %v", err)
	}
}

// Two ways to write a name that its registry takes for one package are one package here.
func TestRegistered_Name(t *testing.T) {
	pins, err := marker.Read("a.yaml",
		"a: 1.0.0 # pin: pkg:pypi/My_Tool\nb: 1.0.0 # pin: pkg:pypi/my-tool\n")
	if err != nil || len(pins) != 2 || pins[0].Purl != pins[1].Purl {
		t.Errorf("read %+v, %v; want two pins of one package", pins, err)
	}
}

// A name in another form than the one that its registry has for it is refused, by the one to
// write, and so is that of a package of another registry of the kind. A kind that names no
// form takes each name as it is.
func TestRegistered_Form(t *testing.T) {
	const own = "?repository_url=https://own.example.com/simple"

	for purl, says := range map[string]string{
		"pkg:pypi/my.tool":       "that package is my-tool",
		"pkg:pypi/My.Tool" + own: "that package is my-tool",
		"pkg:pypi/my-tool" + own: "",
		"pkg:gem/my.tool":        "",
		"pkg:npm/my.tool":        "",
	} {
		pins, err := marker.Read("a.yaml", "a: 1.0.0 # pin: "+purl+"\n")

		switch {
		case says == "" && (err != nil || len(pins) != 1):
			t.Errorf("%s: read %+v, %v; want one pin", purl, pins, err)
		case says != "" && (err == nil || !strings.Contains(err.Error(), says)):
			t.Errorf("%s: %v; want an error that says %q", purl, err, says)
		}
	}
}

// Datasources names the datasource of each registry, those of this library first.
func TestRegistered_Datasources(t *testing.T) {
	want := []string{"npm", "crate", "pypi", "apk", elixir, charted, "rubygems"}
	if got := registry.Datasources(); !slices.Equal(got, want) {
		t.Errorf("the datasources are %v; want %v", got, want)
	}
}
