// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/rust-lang/cargo/internal/provider"
)

func TestStanding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/to/ol/tool":
			_, _ = w.Write([]byte(`{"name":"tool","vers":"1.0.0","yanked":false}` + "\n" +
				`{"name":"tool","vers":"2.0.0","yanked":true}` + "\n"))
		case "/cl/os/closed":
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	const tool = "tool"

	read := standing(&provider.Index{URL: srv.URL})

	for _, tt := range []struct {
		name, version string
		want          apply.Standing
	}{
		{tool, "1.0.0", apply.Standing{}},
		{tool, "2.0.0", apply.Standing{Withdrawn: "its owners yanked it"}},
		{tool, "9.0.0", apply.Standing{Missing: "the crates.io index does not list it"}},
		{"none", "1.0.0", apply.Standing{Missing: "the crates.io index has no such crate"}},
	} {
		if got, err := read(t.Context(), tt.name, tt.version); err != nil || got != tt.want {
			t.Errorf("%s %s = %+v, %v; want %+v", tt.name, tt.version, got, err, tt.want)
		}
	}

	if got, err := read(t.Context(), "closed", "1.0.0"); err == nil {
		t.Errorf("an index that refuses = %+v, want an error", got)
	}
}

func TestRegistered(t *testing.T) {
	if apply.RegisteredVersions()["pkg:cargo/"] == nil {
		t.Error("crates' versions have no reader")
	}
}
