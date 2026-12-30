// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package login reads the registry logins of a Docker configuration, and gives them to
// what asks a registry by the context of the call, so none is ever written to a file.
package login

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/docker/cli/cli/config/configfile"
	"github.com/docker/cli/cli/config/credentials"
	"github.com/docker/cli/cli/config/types"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
)

// errHelper is why a configuration that keeps its logins elsewhere has none to read.
var errHelper = errors.New("the Docker configuration keeps logins with a credential helper " +
	"(credsStore or credHelpers), which is a program that is not here: give one whose auths " +
	"hold them")

// Logins are the registry logins of a Docker configuration, each by its registry's host.
type Logins struct{ byHost map[string]types.AuthConfig }

// errNone is why a configuration without a login is refused: whoever gives one means to log
// in somewhere.
var errNone = errors.New("the Docker configuration holds no login")

// Parse returns the logins that contents, a Docker config.json, holds. It refuses one
// that leaves any to a credential helper, one that holds none, and one with an entry that
// has no login or a second one to the same registry, since a registry gets one login
// whatever repository of it is asked for.
func Parse(contents string) (*Logins, error) {
	file := configfile.New("")
	if err := file.LoadFromReader(strings.NewReader(contents)); err != nil {
		return nil, fmt.Errorf("read the Docker configuration: %w", err)
	}

	switch {
	case file.CredentialsStore != "" || len(file.CredentialHelpers) > 0:
		return nil, errHelper
	case len(file.AuthConfigs) == 0:
		return nil, errNone
	}

	logins := &Logins{byHost: map[string]types.AuthConfig{}}

	for _, address := range slices.Sorted(maps.Keys(file.AuthConfigs)) {
		found := file.AuthConfigs[address]
		found.ServerAddress = ""

		if found == (types.AuthConfig{}) {
			return nil, fmt.Errorf("the Docker configuration names %s with no login", address)
		}

		host := hostOf(address)
		if had, ok := logins.byHost[host]; ok && had != found {
			return nil, fmt.Errorf("the Docker configuration holds more than one login to %s: "+
				"give one with the login to use", host)
		}

		logins.byHost[host] = found
	}

	return logins, nil
}

// hostOf returns the host of address, a registry however a Docker configuration writes it,
// and one name for each of Docker Hub's.
func hostOf(address string) string {
	switch host := strings.ToLower(credentials.ConvertToHostname(address)); host {
	case "docker.io", "registry-1.docker.io":
		return name.DefaultRegistry
	default:
		return host
	}
}

// Of returns the user name and the password or token of the login to registry, a host
// such as ghcr.io, and whether there is one. A login that is a token alone, with no user
// name, is an error, since only the registry's own protocol takes it.
func (l *Logins) Of(registry string) (username, password string, ok bool, err error) {
	found, ok := l.byHost[hostOf(registry)]

	switch {
	case !ok:
		return "", "", false, nil
	case found.Username == "" || found.Password == "":
		return "", "", false, fmt.Errorf(
			"the Docker configuration's login to %s has no user name and password", registry)
	}

	return found.Username, found.Password, true, nil
}

// key is what With keeps logins under.
type key struct{}

// With returns a context whose calls log in with logins, and no others, where they ask a
// registry with Keychain.
func With(ctx context.Context, logins *Logins) context.Context {
	return context.WithValue(ctx, key{}, logins)
}

// Keychain logs in with what With gave the context of the call, and without that as the
// crane CLI does, from the machine's own Docker configuration.
//
//nolint:gochecknoglobals // it holds nothing, as authn.DefaultKeychain
var Keychain authn.Keychain = keychain{}

// keychain is the type of Keychain.
type keychain struct{}

// Resolve returns the machine's own login to target.
func (k keychain) Resolve(target authn.Resource) (authn.Authenticator, error) {
	return k.ResolveContext(context.Background(), target)
}

// ResolveContext returns the login to target that ctx has.
func (keychain) ResolveContext(
	ctx context.Context, target authn.Resource,
) (authn.Authenticator, error) {
	logins, ok := ctx.Value(key{}).(*Logins)
	if !ok {
		auth, err := authn.Resolve(ctx, authn.DefaultKeychain, target)
		if err != nil {
			return nil, fmt.Errorf("read this machine's login to %s: %w", target.RegistryStr(), err)
		}

		return auth, nil
	}

	if found, ok := logins.byHost[hostOf(target.RegistryStr())]; ok {
		return authn.FromConfig(authn.AuthConfig{
			Username: found.Username, Password: found.Password,
			IdentityToken: found.IdentityToken, RegistryToken: found.RegistryToken,
		}), nil
	}

	return authn.Anonymous, nil
}
