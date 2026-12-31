// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/secret"
	"github.com/khrisrichardson/khres/modules/git/git/pkg/credentials"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
	pinsrenovate "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/renovate"
	pinsreport "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/report"
)

// gitLogins are the logins of Git credentials that were given as a secret, and which
// repositories want theirs.
type gitLogins struct {
	*credentials.Logins

	// id is the secret's, which says nothing of what it holds.
	id string
	// client asks the repositories.
	client *http.Client

	lock sync.Mutex
	// wanted are what each repository asked said, by its address.
	wanted map[string]func() (bool, error)
}

// gitLoginsKey is what withGitLogins keeps logins under.
type gitLoginsKey struct{}

// withGitLogins returns a context whose reads of Git repositories log in with the logins p was
// given, or ctx when it was given none or has them.
func (p *Pins) withGitLogins(ctx context.Context) (context.Context, error) {
	if p.GitCredentials == nil || gitLoginsOf(ctx) != nil {
		return ctx, nil
	}

	contents, err := p.GitCredentials.Plaintext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the Git credentials: %w", err)
	}

	id, err := p.GitCredentials.ID(ctx)
	if err != nil {
		return nil, fmt.Errorf("identify the Git credentials: %w", err)
	}

	logins, err := credentials.Parse(contents)
	if err != nil {
		return nil, err
	}

	return context.WithValue(ctx, gitLoginsKey{}, &gitLogins{
		Logins: logins, id: string(id), client: fetch.RetryClient,
		wanted: map[string]func() (bool, error){},
	}), nil
}

// gitLoginsOf returns the logins that withGitLogins gave ctx, or nil.
func gitLoginsOf(ctx context.Context) *gitLogins {
	logins, _ := ctx.Value(gitLoginsKey{}).(*gitLogins)

	return logins
}

// login returns the login to the repository at address when it is read with one alone.
func (l *gitLogins) login(
	ctx context.Context, address string,
) (username string, password *core.Secret, ok bool, err error) {
	login, ok, err := l.wants(ctx, address)
	if err != nil || !ok {
		return "", nil, false, err
	}

	return login.Username, l.secret(address, login.Password), true, nil
}

// wants returns the login to the repository at address when it is read with one alone. It
// asks the repository once, before the login is given to anything else, and fails when the
// repository refuses the login, is not there or redirects to another server. It trusts no
// root certificate that was given for a registry, as git, which reads the repository, does not.
func (l *gitLogins) wants(
	ctx context.Context, address string,
) (login credentials.Login, ok bool, err error) {
	if l == nil {
		return credentials.Login{}, false, nil
	}

	login, ok = l.Of(address)
	if !ok {
		return credentials.Login{}, false, nil
	}

	l.lock.Lock()

	ask := l.wanted[address]
	if ask == nil {
		ask = sync.OnceValues(func() (bool, error) {
			return login.Wanted(roots.With(ctx, nil), l.client, address)
		})
		l.wanted[address] = ask
	}

	l.lock.Unlock()

	ok, err = ask()

	return login, ok, err
}

// secret returns password, that of the login to the server of address, as a secret.
func (l *gitLogins) secret(address, password string) *core.Secret {
	server := address
	if at, err := url.Parse(address); err == nil {
		server = at.Host
	}

	return secret.New("git-login", []byte(l.id+"\n"+server), password)
}

// askable asks each Git repository of pins that there is a login for, and has a pin say why
// its repository can't be looked up. It returns the address of one that wants its login, by
// its host.
func (l *gitLogins) askable(ctx context.Context, pins []pinsrenovate.Pin) map[string]string {
	wanting := map[string]string{}

	for i := range pins {
		address, ok := pins[i].GitRepository()
		if !ok || pins[i].Untold != nil || pins[i].Follows != "" || pins[i].Elsewhere != "" {
			continue
		}

		_, wants, err := l.wants(ctx, address)
		pins[i].Untold = err

		if at, parseErr := url.Parse(address); wants && parseErr == nil {
			wanting[at.Host] = address
		}
	}

	return wanting
}

// gitRepository returns the Git repository at address, logged in to when it wants the login
// that ctx has for it.
func gitRepository(ctx context.Context, address string) (*core.GitRepository, error) {
	username, password, ok, err := gitLoginsOf(ctx).login(ctx, address)
	if err != nil {
		return nil, err
	}

	if !ok {
		return core.Git(address), nil
	}

	return core.Git(address, core.GitOpts{
		HTTPAuthUsername: username, HTTPAuthToken: password,
	}), nil
}

// unanswered returns err, why git could not read the repository at address, with what the
// repository answers when it refuses who has no login and ctx has none for it: git gives an
// exit status alone.
func unanswered(ctx context.Context, client *http.Client, address string, err error) error {
	if refusal := refusalOf(ctx, client, address); refusal != nil {
		return fmt.Errorf("%w: %w", refusal, err)
	}

	return err
}

// refusalOf returns what the repository at address answers when ctx has no login for it and
// the repository refuses to be read without one, or nil.
func refusalOf(ctx context.Context, client *http.Client, address string) error {
	if l := gitLoginsOf(ctx); l != nil {
		if _, given := l.Of(address); given {
			return nil
		}
	}

	if refusal := credentials.Refusal(roots.With(ctx, nil), client, address); refusal != nil {
		return fmt.Errorf("no login was given for it, and it refuses to be read without one: %w",
			refusal)
	}

	return nil
}

// sayRefusals has each of found, what was found of pins, that could not be looked up in a Git
// repository say so when the repository refuses to be read without a login: Renovate says
// that it got no result. It asks each repository once.
func sayRefusals(
	ctx context.Context, client *http.Client, pins []pinsrenovate.Pin, found []pinsreport.Found,
) {
	refusals := map[string]error{}

	for i := range found {
		address, ok := pins[i].GitRepository()
		if !ok || found[i].State != pinsreport.Unreadable || pins[i].Untold != nil {
			continue
		}

		if _, asked := refusals[address]; !asked {
			refusals[address] = refusalOf(ctx, client, address)
		}

		if refusals[address] != nil {
			found[i].Why = refusals[address].Error() + ": " + found[i].Why
		}
	}
}
