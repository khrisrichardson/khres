// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

const (
	tool  = "tool"
	first = "1.0.0"
	// stable is the path of a server below its host, and elsewhere the archive of one version
	// at another host.
	stable    = "/stable"
	elsewhere = "/releases/tool-1.1.0.tgz"
)

// answers are what a server says by path. What it has nothing of is not found.
type answers map[string]string

// serve returns the server of a, and fails t when a login reaches it.
func (a answers) serve(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("%s was asked with a login", r.URL)
		}

		body, ok := a[r.URL.Path]

		switch {
		case !ok:
			http.NotFound(w, r)
		case body == "":
			w.WriteHeader(http.StatusForbidden)
		default:
			_, _ = io.WriteString(w, body)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

// sum returns the sha256 of contents, in hex.
func sum(contents string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(contents))) }

// entry returns a version of a chart in an index, with more fields of it.
func entry(version, digest, address string, more ...string) string {
	return "  - version: " + version + "\n    digest: " + digest + "\n" +
		"    urls: ['" + address + "']\n" + strings.Join(more, "")
}

// of returns the name of the chart name at address, as what reads it gets it.
func of(name, address string) string { return name + "?repository_url=" + address }

// serveCharts returns a server with a version of tool for each way that one can stand, and
// another host that has one archive.
func serveCharts(t *testing.T) *httptest.Server {
	t.Helper()

	other := answers{elsewhere: "other"}.serve(t)
	listed := answers{
		stable + "/charts/tool-1.0.0.tgz": "first", "/root/tool.tgz": "root",
		stable + "/charts/closed.tgz": "",
	}
	listed[stable+"/index.yaml"] = "apiVersion: v1\nentries:\n  tool:\n" +
		entry("v1.3.0", sum("first"), "charts/tool-1.0.0.tgz", "    created: 2026-01-02T03:04:05Z\n") +
		entry("1.1.0", "sha256:"+strings.ToUpper(sum("other")), other.URL+elsewhere) +
		entry("1.0.3", sum("root"), "/root/tool.tgz") +
		entry(first, sum("first"), "charts/tool-1.0.0.tgz") +
		entry("0.9.0", sum("first"), "charts/tool-1.0.0.tgz", "    deprecated: true\n") +
		entry("0.8.0", sum("another"), "charts/tool-1.0.0.tgz") +
		entry("0.7.0", "", "charts/tool-1.0.0.tgz") +
		entry("0.6.0", sum("first"), "oci://registry.example.com/tool:0.6.0") +
		entry("0.5.0", sum("first"), "charts/gone.tgz") +
		entry("0.4.0", sum("first"), "charts/closed.tgz") +
		"  0.3.0: []\n"

	return listed.serve(t)
}

// A version is in good standing when the archive that its server's index names holds what the
// index says, wherever it is, and in no other case.
func TestStanding(t *testing.T) {
	srv := serveCharts(t)
	address := srv.URL + stable
	read := standing(srv.Client())

	for version, want := range map[string]apply.Standing{
		first: {}, "1.1.0": {}, "1.0.3": {}, "v1.3.0": {},
		"1.3.0": {Missing: "the index of " + address + " does not list it"},
		"0.9.0": {Withdrawn: "the chart is deprecated there, as its index says"},
		"0.8.0": {Altered: "its archive at " + address + "/charts/tool-1.0.0.tgz has the digest sha256:" +
			sum("first") + ", and its index lists sha256:" + sum("another")},
		"0.7.0": {Altered: "its index has no digest of it, so nothing says what its archive is to hold"},
		"0.6.0": {Altered: "its index names no archive of it that is read by https"},
		"0.5.0": {Altered: address + "/charts/gone.tgz, where its index says that its archive is, " +
			"has none"},
	} {
		if got, err := read(t.Context(), of(tool, address), version); err != nil || got != want {
			t.Errorf("%s = %+v, %v; want %+v", version, got, err, want)
		}
	}

	// A slash at the end of the address is no other server.
	if got, err := read(t.Context(), of(tool, address+"/"), first); err != nil ||
		got != (apply.Standing{}) {
		t.Errorf("with a slash = %+v, %v; want it in good standing", got, err)
	}

	if got, err := read(t.Context(), of("none", address), first); err != nil ||
		got.Missing != address+" has no such chart" {
		t.Errorf("another chart = %+v, %v; want none", got, err)
	}

	if got, err := read(t.Context(), of(tool, address), "0.4.0"); err == nil {
		t.Errorf("with an archive that is refused = %+v; want an error", got)
	}
}

// A chart is the one of the server that its purl names, and not one of the same name at
// another.
func TestStanding_Servers(t *testing.T) {
	index := func(version, contents string) answers {
		return answers{
			"/index.yaml": "entries:\n  tool:\n" + entry(version, sum(contents), "tool.tgz"),
			"/tool.tgz":   contents,
		}
	}
	one, other := index(first, "one").serve(t), index("2.0.0", "other").serve(t)
	read := standing(one.Client())

	for server, has := range map[*httptest.Server]string{one: first, other: "2.0.0"} {
		for _, version := range []string{first, "2.0.0"} {
			got, err := read(t.Context(), of(tool, server.URL), version)
			if err != nil || (got == apply.Standing{}) != (version == has) {
				t.Errorf("%s of the server with %s = %+v, %v", version, has, got, err)
			}
		}
	}
}

// A server that says nothing of a chart gives no standing, and why.
func TestStanding_Unanswered(t *testing.T) {
	srv := answers{
		"/closed/index.yaml": "", "/page/index.yaml": "<!DOCTYPE html>",
		"/empty/index.yaml": "apiVersion: v1\n", "/broken/index.yaml": "entries: [",
	}.serve(t)
	read := standing(srv.Client())
	host := strings.TrimPrefix(srv.URL, "https://")

	for name, says := range map[string]string{
		of(tool, srv.URL+"/closed"):              "403",
		of(tool, srv.URL+"/page"):                "index.yaml",
		of(tool, srv.URL+"/empty"):               "has no entries, so it is no index of charts",
		of(tool, srv.URL+"/broken"):              "index.yaml",
		of(tool, srv.URL+"/none"):                "has no index of charts",
		of(tool, "http://"+host):                 "no address by https",
		of(tool, "https://reader:planted@"+host): "with no login",
		of(tool, "oci://ghcr.io/o/tool"):         "pinned as one, by pkg:oci",
		tool:                                     "names no server of its own, by repository_url",
	} {
		if got, err := read(t.Context(), name, first); err == nil ||
			!strings.Contains(err.Error(), says) {
			t.Errorf("%s = %+v, %v; want an error that says %q", name, got, err, says)
		}
	}
}

// Importing this package registers what reads the versions of charts, and a module that does
// not import it reads their markers and rules all the same.
func TestRegistered(t *testing.T) {
	if apply.RegisteredVersions()[purls] == nil {
		t.Error("the versions have no reader")
	}

	const named = purls + tool + "?repository_url=https://charts.example.com/stable"

	pins, err := marker.Read("a.yaml", "a: 1.0.0 # pin: "+named+"\n")
	if err != nil || len(pins) != 1 || pins[0].Written != named {
		t.Errorf("read %+v, %v; want one pin of %s", pins, err, named)
	}

	if _, err := policy.Read("packageRules:\n" +
		"- {description: why, matchDatasources: [helm], allowedVersions: '*'}\n"); err != nil {
		t.Errorf("a rule for charts: %v", err)
	}
}
