// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
