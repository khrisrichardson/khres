// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package credentials reads logins to Git servers in the form of git's own credential store,
// and asks a repository whether it wants the one it has, before anything else is given it.
package credentials

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Login is a user name and a password, or a token in its place.
type Login struct{ Username, Password string }

// Logins are the logins of a credential store, one for each server. A nil *Logins has none.
type Logins struct{ byServer map[string]Login }

// errNone is why a store without a login is refused: whoever gives one means to log in
// somewhere.
var errNone = errors.New("the Git credentials hold no login: git's credential store has one " +
	"on a line for each server")

// Parse returns the logins that contents, a file as git's credential store writes it, holds:
// for each server a line with its address, and before the host the user and the password,
// both percent-encoded. It refuses a file with none, with two for one server, and with a
// path in a line, which git takes for a login to that repository alone or to every one, as
// credential.useHttpPath says. No error says more of a line than its number, since it holds
// a password.
//
// https://git-scm.com/docs/git-credential-store#_storage_format has the form.
func Parse(contents string) (*Logins, error) {
	l := &Logins{byServer: map[string]Login{}}

	n := 0
	for line := range strings.Lines(contents) {
		n++

		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		server, found, err := read(line)
		if had, ok := l.byServer[server]; ok && err == nil && had != found {
			err = errors.New("is a second login to one server: keep the one to use")
		}

		if err != nil {
			return nil, fmt.Errorf("line %d of the Git credentials %w", n, err)
		}

		l.byServer[server] = found
	}

	if len(l.byServer) == 0 {
		return nil, errNone
	}

	return l, nil
}

// read returns the server and the login of line. Its error goes on from what names the line.
func read(line string) (server string, found Login, err error) {
	at, err := url.Parse(line)
	if err != nil || at.Host == "" || at.Scheme != "https" && at.Scheme != "http" {
		return "", Login{}, errors.New("is no login, as https://user:token@git.example.com")
	}

	found.Username = at.User.Username()
	found.Password, _ = at.User.Password()

	switch {
	case found.Username == "" || found.Password == "":
		return "", Login{}, errors.New("has no user name and password")
	case strings.Trim(at.Path, "/") != "" || at.RawQuery != "" || at.Fragment != "":
		return "", Login{}, errors.New("has a path, and a login is to a whole server: leave it out")
	}

	return serverOf(at), found, nil
}

// Of returns the login to the server of address, a repository's URL, and whether there is one.
// It is that of the scheme, the host and the port of address, and of no other.
func (l *Logins) Of(address string) (login Login, ok bool) {
	at, err := url.Parse(address)
	if l == nil || err != nil {
		return Login{}, false
	}

	login, ok = l.byServer[serverOf(at)]

	return login, ok
}

// serverOf returns the scheme, the host and the port of at, the last left out where it is the
// scheme's own.
func serverOf(at *url.URL) string {
	host := strings.ToLower(at.Host)

	return at.Scheme + "://" + strings.TrimSuffix(
		host, map[string]string{"https": ":443", "http": ":80"}[at.Scheme])
}
