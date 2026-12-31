// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"cmp"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/lock"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/registry"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/settings"
)

func TestStanding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/@o%2Ftool":
			_, _ = w.Write([]byte(`{"versions": {"1.0.0": {}, "2.0.0": {"deprecated": "use\n3"}}}`))
		case "/closed":
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	const tool = "@o/tool"

	read := standing(&registry.Registry{URL: srv.URL})

	for _, tt := range []struct {
		name, version string
		want          apply.Standing
	}{
		{tool, "1.0.0", apply.Standing{}},
		{tool, "2.0.0", apply.Standing{
			Withdrawn: `its publisher deprecated it, saying "use\n3"`,
		}},
		{tool, "9.0.0", apply.Standing{Missing: "npm's registry does not list it"}},
		{"none", "1.0.0", apply.Standing{Missing: "npm's registry has no such package"}},
	} {
		if got, err := read(t.Context(), tt.name, tt.version); err != nil || got != tt.want {
			t.Errorf("%s %s = %+v, %v; want %+v", tt.name, tt.version, got, err, tt.want)
		}
	}

	if got, err := read(t.Context(), "closed", "1.0.0"); err == nil {
		t.Errorf("a registry that refuses = %+v, want an error", got)
	}
}

// A package of another registry is asked about there, with its token and as its purl names
// it, and nowhere without one. Npm's own is asked with its own token alone, and a refusal is
// an error that says so, not a missing version.
func TestStanding_Tokens(t *testing.T) {
	const right, first, npms, teams = "right", "1.0.0", "own", "team"

	asked := map[string]string{}
	serve := func(name string) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked[name] = r.URL.EscapedPath() + " " + r.Header.Get("Authorization")
			if name == npms || r.Header.Get("Authorization") == "Bearer "+right {
				_, _ = w.Write([]byte(`{"versions": {"1.0.0": {}}}`))

				return
			}

			w.WriteHeader(http.StatusUnauthorized)
		}))
		t.Cleanup(srv.Close)

		return srv
	}

	own, team := serve(npms), serve(teams)
	host := strings.TrimPrefix(team.URL, "http:")
	read := standing(&registry.Registry{URL: own.URL})

	for name, tt := range map[string]struct {
		npmrc, pkg, version string
		want                apply.Standing
		fails               string
		asked               map[string]string
	}{
		"its token": {
			npmrc: host + "/npm/:_authToken=" + right, version: first,
			asked: map[string]string{teams: "/npm/@o%2Ftool Bearer right"},
		},
		"no such version": {
			npmrc: host + "/npm/:_authToken=" + right, version: "2.0.0",
			want:  apply.Standing{Missing: team.URL + "/npm does not list it"},
			asked: map[string]string{teams: "/npm/@o%2Ftool Bearer right"},
		},
		"a wrong token": {
			npmrc: host + "/:_authToken=wrong", version: first, fails: "401",
			asked: map[string]string{teams: "/npm/@o%2Ftool Bearer wrong"},
		},
		"another's token": {
			npmrc: "//registry.npmjs.org/:_authToken=" + right, version: first,
			fails: "is asked with a token alone",
		},
		"no .npmrc": {version: first, fails: "is asked with a token alone"},
		"a login that is no token": {
			npmrc: host + "/:_auth=" + right, version: first, fails: "only _authToken is read",
		},
		"npm's own, with a token of the other": {
			npmrc: host + "/:_authToken=" + right, pkg: "@o/tool", version: first,
			asked: map[string]string{npms: "/@o%2Ftool "},
		},
		"npm's own, with its token": {
			npmrc: "//registry.npmjs.org/:_authToken=" + right, pkg: "tool", version: first,
			asked: map[string]string{npms: "/tool Bearer right"},
		},
		"a file from elsewhere": {
			npmrc: host + "/:_authToken=" + right, pkg: "tool?download_url=" + team.URL + "/t.tgz",
			version: first, fails: "is from no registry that is asked",
		},
	} {
		clear(asked)

		ctx := t.Context()

		if tt.npmrc != "" {
			tokens, err := settings.Parse(tt.npmrc)
			if err != nil {
				t.Fatal(err)
			}

			ctx = settings.With(ctx, tokens)
		}

		got, err := read(ctx, cmp.Or(tt.pkg, "@o/tool?repository_url="+team.URL+"/npm"), tt.version)
		if got != tt.want || (err != nil) != (tt.fails != "") ||
			err != nil && (!strings.Contains(err.Error(), tt.fails) ||
				strings.Contains(err.Error(), right)) {
			t.Errorf("%s: %+v, %v; want %+v, and an error of %q", name, got, err, tt.want, tt.fails)
		}

		if !maps.Equal(asked, tt.asked) {
			t.Errorf("%s: asked %q, want %q", name, asked, tt.asked)
		}
	}
}

func TestRegistered(t *testing.T) {
	if apply.RegisteredVersions()["pkg:npm/"] == nil {
		t.Error("npm's versions have no reader")
	}
}

// Importing this package registers its source of advisories, which raises a pin with a
// marker alone, and orders its versions, so floors may write it.
func TestAdvisories(t *testing.T) {
	const (
		pin    = "widget: 1.0.0 # pin: pkg:npm/%40example/widget\n"
		record = `{"npm": {"vulnerabilities": [{"id": "A-1", "affected": [{
			"package": {"ecosystem": "npm", "name": "@example/widget"},
			"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.10.0"}]}]
		}]}]}}`
	)

	got, err := advisories.Raise([]byte(record), "tools.yaml", pin)
	if want := strings.Replace(pin, "1.0.0", "1.10.0", 1); err != nil || got != want {
		t.Errorf("Raise = %q, %v; want %q", got, err, want)
	}

	compare, ok := khrespins.OrderOf("https://www.npmjs.com/package/@example/widget")
	if !ok {
		t.Fatal("no order is registered")
	}

	if order, err := compare("1.9.0", "1.10.0"); err != nil || order >= 0 {
		t.Errorf("1.9.0 against 1.10.0 = %d, %v; want it below", order, err)
	}
}

// What every lock of the workspace locks is covered, but for the lock of an installed
// package, and one that cannot be read is named.
func TestLocked(t *testing.T) {
	lockOf := func(version string) string {
		return `{"lockfileVersion": 3, "packages": {"node_modules/katex": {"version": "` +
			version + `"}}}`
	}

	source := tree.Files{
		"package-lock.json": lockOf("0.1.0"), "a/package-lock.json": lockOf("0.2.0"),
		"a/node_modules/b/package-lock.json": lockOf("0.3.0"),
		// From a registry of the workspace's own, so osv.dev is not to be asked about it.
		"b/package-lock.json": lockOf("0.4.0"), "b/.npmrc": "registry=https://npm.example.com/",
	}

	got, err := locked(t.Context(), source)
	if err != nil || len(got) != 1 || !slices.Equal(
		slices.Sorted(slices.Values(got["katex"])), []string{"0.1.0", "0.2.0"}) {
		t.Errorf("locked = %v, %v; want katex at 0.1.0 and 0.2.0", got, err)
	}

	source["a/package-lock.json"] = "{"
	if _, err := locked(t.Context(), source); err == nil ||
		!strings.Contains(err.Error(), "a/package-lock.json") {
		t.Errorf("locked = %v, want an error naming the lock", err)
	}

	registered := advisories.Sources()
	if len(registered) != 1 || registered[0].Locked == nil ||
		!slices.Equal(registered[0].Locks, lock.Files) {
		t.Errorf("the sources are %+v, want npm's alone, which reads every lock", registered)
	}
}

// The registry that the policy names is asked in place of npm's own, with a token of its own
// address alone, and npm's is not asked when it fails or has no such package.
func TestRegistryOfThePolicy(t *testing.T) {
	const (
		right = "right"
		first = "1.0.0"
		other = "//other.example/:_authToken=other"
		tool  = "@o/tool"
		at    = "/npm/@o%2Ftool "
	)

	// This one says nothing of whose it is.
	t.Setenv("NPM_TOKEN", "anyone")

	public := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("npm's own registry was asked for %s", r.URL)
	}))
	t.Cleanup(public.Close)

	var asked []string

	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.EscapedPath()+" "+r.Header.Get("Authorization"))

		switch r.URL.Path {
		case "/npm/@o/tool":
			_, _ = w.Write([]byte(`{"versions": {"1.0.0": {}}}`))
		case "/npm/closed":
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(mirror.Close)

	address := mirror.URL + "/npm"
	host := strings.TrimPrefix(address, "http:")

	rules, err := policy.Read("packageRules:\n- {description: why, matchDatasources: [npm], " +
		"registryUrls: ['" + address + "']}\n")
	if err != nil {
		t.Fatal(err)
	}

	from := &registry.Registry{URL: public.URL}

	for _, tt := range []struct {
		npmrc, name string
		want        apply.Standing
		fails       bool
		asked       string
		releases    int
	}{
		{npmrc: other, name: tool, asked: at, releases: 1},
		{
			npmrc: host + "/:_authToken=" + right, name: tool,
			asked: at + "Bearer " + right, releases: 1,
		},
		{
			npmrc: "//registry.npmjs.org/:_authToken=" + right, name: tool,
			asked: at, releases: 1,
		},
		{
			npmrc: other, name: "none", asked: "/npm/none ",
			want: apply.Standing{Missing: address + " has no such package"},
		},
		{npmrc: other, name: "closed", asked: "/npm/closed ", fails: true},
	} {
		tokens, err := settings.Parse(tt.npmrc)
		if err != nil {
			t.Fatal(err)
		}

		asked = nil
		ctx := policy.With(settings.With(t.Context(), tokens), rules)

		got, err := standing(from)(ctx, tt.name, first)
		if (err != nil) != tt.fails || got != tt.want {
			t.Errorf("%s with %q = %+v, %v; want %+v, fails: %t", tt.name, tt.npmrc, got, err,
				tt.want, tt.fails)
		}

		all, err := releases(from)(ctx, tt.name)
		if (err != nil) != tt.fails || len(all) != tt.releases {
			t.Errorf("releases of %s = %v, %v; want %d", tt.name, all, err, tt.releases)
		}

		if !slices.Equal(asked, []string{tt.asked, tt.asked}) {
			t.Errorf("%s with %q asked %q; want %q twice", tt.name, tt.npmrc, asked, tt.asked)
		}
	}
}
