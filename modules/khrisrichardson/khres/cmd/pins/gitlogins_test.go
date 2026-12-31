// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/git/git/pkg/credentials"
	pinsrenovate "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/renovate"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// A repository that refuses who has no login is reported as such, once for all its pins, by
// the lookup and by what apply asks. One with a login given has said it by then, and what is
// wrong with one that anybody can read is something else.
func TestSayRefusals(t *testing.T) {
	const (
		why, says  = "no-result", "refuses to be read without one: "
		team, open = "team", "open"
	)

	asked := map[string]int{}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		asked[name]++

		if name == open {
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")

			return
		}

		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	of := func(name string) pinsrenovate.Pin {
		return pinsrenovate.Pin{Purl: "pkg:generic/a?vcs_url=git%2B" + srv.URL + "/" + name}
	}

	untold := of("untold")
	untold.Untold = errors.New(why)

	pins := []pinsrenovate.Pin{of(team), of(team), of(open), of("moves"), untold, {Purl: "pkg:npm/b"}}

	found := make([]pinsreport.Found, len(pins))
	for i := range found {
		found[i].Why = why
	}

	found[3].State = pinsreport.Moves

	sayRefusals(t.Context(), srv.Client(), pins, found)

	for i := range found {
		if got := found[i].Why; !strings.HasSuffix(got, why) || (got != why) != (i < 2) ||
			i < 2 && (!strings.Contains(got, says) || !strings.Contains(got, "401 Unauthorized")) {
			t.Errorf("%s: %q; want a refusal of the first two alone", pins[i].Purl, got)
		}
	}

	if want := map[string]int{team: 1, open: 1}; !maps.Equal(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}

	status := errors.New("exit status 128")

	err := unanswered(t.Context(), srv.Client(), srv.URL+"/"+team, status)
	if !errors.Is(err, status) || !strings.Contains(err.Error(), says) {
		t.Errorf("without a login: %v, want a refusal beside git's error", err)
	}

	host := strings.TrimPrefix(srv.URL, "https://")

	logins, err := credentials.Parse("https://reader:planted@" + host)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.WithValue(t.Context(), gitLoginsKey{}, &gitLogins{Logins: logins})
	if err := unanswered(ctx, srv.Client(), srv.URL+"/"+team, status); err.Error() != status.Error() {
		t.Errorf("with a login: %v, want git's error alone", err)
	}
}

// Each Git repository that there is a login for is asked once, whatever pins it. One that
// can't be read has its pins say why, and a pin that is not to be looked up asks nothing.
func TestGitLogins_Askable(t *testing.T) {
	asked := map[string]int{}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, password, _ := r.BasicAuth()
		name, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		asked[name]++

		if name == "team" && password == "planted" || name == "open" {
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")

			return
		}

		if name == "elsewhere" {
			t.Error("a repository that something else moves is asked")
		}

		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	host := strings.TrimPrefix(srv.URL, "https://")

	logins, err := credentials.Parse("https://reader:planted@" + host + "\n")
	if err != nil {
		t.Fatal(err)
	}

	of := func(name string) pinsrenovate.Pin {
		return pinsrenovate.Pin{Purl: "pkg:generic/a?vcs_url=git%2B" + srv.URL + "/" + name}
	}

	away := of("elsewhere")
	away.Elsewhere = "something else moves it"

	pins := []pinsrenovate.Pin{
		of("team"), of("team"), of("open"), of("other"), away,
		{Purl: "pkg:generic/a?vcs_url=git%2Bhttps://git.example/o/r"},
		{Purl: "pkg:npm/a"},
	}

	l := &gitLogins{
		Logins: logins, client: srv.Client(), wanted: map[string]func() (bool, error){},
	}
	if got := l.askable(t.Context(), pins); !maps.Equal(got, map[string]string{
		host: srv.URL + "/team",
	}) {
		t.Errorf("askable = %v, want the repository that wants its login", got)
	}

	for i := range pins {
		if says := pins[i].Untold; (says != nil) != (i == 3) ||
			says != nil && !strings.Contains(says.Error(), "the login given for it was refused") {
			t.Errorf("%s: %v; want a reason for the repository that refuses alone", pins[i].Purl, says)
		}
	}

	if want := map[string]int{"team": 2, "open": 1, "other": 2}; !maps.Equal(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}

	none := []pinsrenovate.Pin{of("team")}
	if got := (*gitLogins)(nil).askable(t.Context(), none); len(got) > 0 || none[0].Untold != nil {
		t.Errorf("with no logins: %v, %v; want the pin as it was", got, none[0].Untold)
	}
}
