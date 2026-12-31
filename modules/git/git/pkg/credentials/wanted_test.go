// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package credentials_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/git/git/pkg/credentials"
)

const (
	refs   = "/info/refs"
	reader = "reader"
	right  = "planted"
	wrong  = "mistaken"
	// anonymous and signed are what a server is asked: without a login, and with one.
	anonymous, signed = "without", "with"
)

// planted is a server of repositories: open is read by anyone, team with the login, hidden
// says nothing of itself to anyone else, page answers with one to log in at, and the others
// redirect. It adds to asked whether each request had a login.
func planted(t *testing.T, elsewhere string, asked *[]string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		login := r.Header.Get("Authorization")

		if login == "" {
			*asked = append(*asked, anonymous)
		} else {
			*asked = append(*asked, signed)
		}

		in := login == "Basic "+base64.StdEncoding.EncodeToString([]byte(reader+":"+right))

		if r.URL.Query().Get("service") != "git-upload-pack" {
			t.Errorf("asked for %s, which is not what git asks", r.URL)
		}

		switch name := strings.TrimSuffix(r.URL.Path, refs); {
		case name == "/open", in && slices.Contains([]string{"/team", "/hidden", "/page"}, name):
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
		case name == "/renamed":
			redirect(w, "/team"+refs+"?"+r.URL.RawQuery, http.StatusMovedPermanently)
		case name == "/moved", name == "/moves" && in:
			redirect(w, elsewhere+"/open"+refs+"?"+r.URL.RawQuery, http.StatusFound)
		case name == "/loop":
			redirect(w, r.URL.String(), http.StatusFound)
		case name == "/hidden", name == "/none":
			http.NotFound(w, r)
		case name == "/page":
			w.Header().Set("Content-Type", "text/html")
		case name == "/secure":
			redirect(w, "https://"+r.Host+"/open"+refs+"?"+r.URL.RawQuery, http.StatusFound)
		case name == "/forbids":
			w.WriteHeader(http.StatusForbidden)
		case name == "/broken":
			w.WriteHeader(http.StatusTeapot)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(srv.Close)

	return srv
}

// redirect answers with status, which leads to address.
func redirect(w http.ResponseWriter, address string, status int) {
	w.Header().Set("Location", address)
	w.WriteHeader(status)
}

// A refusal is told from a repository that anybody reads and from one that does not answer.
func TestRefusal(t *testing.T) {
	var asked []string

	srv := planted(t, "https://elsewhere.example", &asked)

	for name, want := range map[string]string{
		"open": "", "broken": "", "moved": "",
		"team": "401 Unauthorized", "forbids": "403 Forbidden", "none": "not found",
	} {
		err := credentials.Refusal(t.Context(), srv.Client(), srv.URL+"/"+name)
		if (err != nil) != (want != "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", name, err, want)
		}
	}

	if slices.Contains(asked, signed) {
		t.Error("a login was sent")
	}
}

// A login goes only to a repository that wants one, at the server asked, and a refusal says
// that it was one. No error holds the password.
func TestLogin_Wanted(t *testing.T) {
	var asked, elsewhere []string

	other := planted(t, "", &elsewhere)
	srv := planted(t, other.URL, &asked)

	both := []string{anonymous, signed}

	for name, tt := range map[string]struct {
		password string
		want     bool
		fails    string
		asked    []string
	}{
		"open":    {password: right, asked: []string{anonymous}},
		"team":    {password: right, want: true, asked: both},
		"team/":   {password: right, want: true, asked: both},
		"hidden":  {password: right, want: true, asked: both},
		"page":    {password: right, want: true, asked: both},
		"renamed": {password: right, want: true, asked: []string{anonymous, anonymous, signed, signed}},
		"team?":   {password: wrong, fails: "the login given for it was refused", asked: both},
		"forbids": {password: right, fails: "403 Forbidden", asked: both},
		"none":    {password: right, fails: "asked again with the login given for it: ", asked: both},
		"broken":  {password: right, fails: "418", asked: []string{anonymous}},
		"moved": {
			password: right, asked: []string{anonymous},
			fails: "it redirects to " + other.URL + ", and the login is for the server asked alone",
		},
		"moves":  {password: right, fails: "it redirects to " + other.URL, asked: both},
		"secure": {password: right, fails: "it redirects to https://", asked: both[:1]},
		"loop": {
			password: right, fails: "stopped after 10 redirects", asked: slices.Repeat(both[:1], 10),
		},
	} {
		asked, elsewhere = nil, nil

		login := credentials.Login{Username: reader, Password: tt.password}

		got, err := login.Wanted(t.Context(), srv.Client(), srv.URL+"/"+strings.TrimSuffix(name, "?"))
		if got != tt.want || (err != nil) != (tt.fails != "") ||
			err != nil && (!strings.Contains(err.Error(), tt.fails) ||
				strings.Contains(err.Error(), tt.password)) {
			t.Errorf("%s: %t, %v; want %t, and an error of %q", name, got, err, tt.want, tt.fails)
		}

		if !slices.Equal(asked, tt.asked) || len(elsewhere) > 0 {
			t.Errorf("%s: asked %q, and elsewhere %q; want %q alone", name, asked, elsewhere, tt.asked)
		}
	}
}
