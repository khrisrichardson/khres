// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/advisories"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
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

// Importing this package registers its source of advisories, which raises a pin with a
// marker alone, and orders its versions, so floors may write it.
func TestAdvisories(t *testing.T) {
	const (
		pin    = "widget: 1.0.0 # pin: pkg:cargo/widget\n"
		record = `{"cargo": {"vulnerabilities": [{"id": "A-1", "affected": [{
			"package": {"ecosystem": "crates.io", "name": "widget"},
			"ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.10.0"}]}]
		}]}]}}`
	)

	got, err := advisories.Raise([]byte(record), "tools.yaml", pin)
	if want := strings.Replace(pin, "1.0.0", "1.10.0", 1); err != nil || got != want {
		t.Errorf("Raise = %q, %v; want %q", got, err, want)
	}

	compare, ok := khrespins.OrderOf("https://crates.io/crates/widget")
	if !ok {
		t.Fatal("no order is registered")
	}

	if order, err := compare("1.9.0", "1.10.0"); err != nil || order >= 0 {
		t.Errorf("1.9.0 against 1.10.0 = %d, %v; want it below", order, err)
	}
}

// published is crates.io with the crate tool, whose version 1.0.0 is file.
type published struct{ file []byte }

// RoundTrip answers r with the index's file of the crate, or the crate itself.
func (p published) RoundTrip(r *http.Request) (*http.Response, error) {
	body := p.file
	if r.URL.Host == "index.crates.io" {
		body = fmt.Appendf(nil, `{"vers":"1.0.0","cksum":"%x"}`, sha256.Sum256(p.file))
	}

	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{}, Request: r,
		Body: io.NopCloser(bytes.NewReader(body)),
	}, nil
}

// crateOf returns a .crate file that holds contents as the file name.
func crateOf(t *testing.T, name, contents string) []byte {
	t.Helper()

	var buf bytes.Buffer

	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	head := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(contents))})
	_, body := tw.Write([]byte(contents))

	if err := errors.Join(head, body, tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// A crate's lock is read by name, each crate with every version it locks, and a crate that
// publishes none has none, which is no error.
func TestLocks(t *testing.T) {
	const (
		tool   = "tool"
		first  = "1.0.0"
		source = "source = \"registry+https://github.com/rust-lang/crates.io-index\"\n"
		locked = "version = 4\n[[package]]\nname = \"syn\"\nversion = \"1.0.0\"\n" + source +
			"[[package]]\nname = \"syn\"\nversion = \"2.0.0\"\n" + source
	)

	for file, want := range map[string]string{
		"tool-1.0.0/Cargo.lock": "1.0.0 2.0.0", "tool-1.0.0/Cargo.toml": "",
	} {
		client := &http.Client{Transport: published{crateOf(t, file, locked)}}

		got, ok, err := locks(t.Context(), client, tool, first)
		if err != nil || ok != (want != "") || strings.Join(got["syn"], " ") != want {
			t.Errorf("with a %s: locks = %v, %v, %v; want syn at %q", file, got, ok, err, want)
		}

		if _, _, err := locks(t.Context(), client, tool, "2.0.0"); err == nil {
			t.Error("locks read a version that the index does not have")
		}
	}
}

// mirrorOf returns the address of an index that has the crate tool, whose version 1.0.0 is
// file, and that refuses to say anything of the crate closed.
func mirrorOf(t *testing.T, file []byte) string {
	t.Helper()

	line := fmt.Appendf(nil, `{"name":"tool","vers":"1.0.0","cksum":"%x"}`, sha256.Sum256(file))

	var address string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index/to/ol/tool":
			_, _ = w.Write(line)
		case "/index/config.json":
			_, _ = w.Write([]byte(`{"dl":"` + address + `/dl"}`))
		case "/dl/tool/1.0.0/download":
			_, _ = w.Write(file)
		case "/index/cl/os/closed":
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	address = srv.URL

	return address
}

// The index that the policy names is asked in place of crates.io's, for the versions of a crate
// and for what one locks, and no other is asked when it fails or has no such crate.
func TestIndexOfThePolicy(t *testing.T) {
	const tool, first = "tool", "1.0.0"

	public := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("the public index was asked for %s", r.URL)
	}))
	t.Cleanup(public.Close)

	address := mirrorOf(t, crateOf(t, "tool-1.0.0/Cargo.lock", "version = 4\n"))
	index := address + "/index"

	from, ctx := &provider.Index{URL: public.URL}, policy.With(t.Context(), crateRules(t, index))

	for name, want := range map[string]apply.Standing{
		tool: {}, "none": {Missing: index + " has no such crate"},
	} {
		if got, err := standing(from)(ctx, name, first); err != nil || got != want {
			t.Errorf("%s = %+v, %v; want %+v", name, got, err, want)
		}
	}

	if got, err := standing(from)(ctx, "closed", first); err == nil {
		t.Errorf("an index that refuses = %+v; want an error", got)
	}

	if got, err := releases(from)(ctx, tool); err != nil || len(got) != 1 {
		t.Errorf("releases = %v, %v; want one", got, err)
	}
}

// What a crate locks is read from the registry that the policy names, and no other is asked.
func TestLocks_Policy(t *testing.T) {
	address := mirrorOf(t, crateOf(t, "tool-1.0.0/Cargo.lock", "version = 4\n"))
	client := &http.Client{Transport: mirrorOnly{strings.TrimPrefix(address, "http://")}}
	ctx := policy.With(t.Context(), crateRules(t, address+"/index"))

	if _, ok, err := locks(ctx, client, "tool", "1.0.0"); err != nil || !ok {
		t.Errorf("locks = %t, %v; want what the mirror's crate locks", ok, err)
	}

	if _, _, err := locks(ctx, client, "closed", "1.0.0"); err == nil ||
		!strings.Contains(err.Error(), address) {
		t.Errorf("locks of an index that refuses = %v; want an error naming it", err)
	}
}

// crateRules returns a policy that has crates read from the index at an address.
func crateRules(t *testing.T, index string) *policy.Policy {
	t.Helper()

	rules, err := policy.Read("packageRules:\n- {description: why, matchDatasources: [crate], " +
		"registryUrls: ['sparse+" + index + "/']}\n")
	if err != nil {
		t.Fatal(err)
	}

	return rules
}

// mirrorOnly refuses a request to any other host.
type mirrorOnly struct{ host string }

// RoundTrip answers r when it is to the host.
func (m mirrorOnly) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != m.host {
		return nil, errors.New("asked " + r.URL.Host)
	}

	return http.DefaultTransport.RoundTrip(r)
}
