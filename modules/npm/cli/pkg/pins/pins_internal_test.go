// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/registry"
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
