// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"dagger.io/dagger/core"

	"dagger/renovate/internal/dagger"
)

// hostRules is the environment variable Renovate reads its rules about hosts from.
const hostRules = "RENOVATE_HOST_RULES"

// hostRule is a rule of Renovate's hostRules option. One with no login permits the host,
// also at an internal address.
type hostRule struct {
	MatchHost string `json:"matchHost"`
	HostType  string `json:"hostType,omitempty"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	Token     string `json:"token,omitempty"`
}

// WithLogin returns a Renovate that logs in to registry, of images, beside any other it was
// given a login for.
//
// The login goes to that host and to no other, not even one below it in the same domain,
// but for a registry that has another host issue its tokens, as Docker Hub does: that one
// gets it as it does from docker login. Renovate reads it from its environment, and it is
// in neither the report nor the log. A wrong one is found by the lookup, which the
// registry then refuses.
// +cache="session"
func (m *Renovate) WithLogin(
	ctx context.Context,
	// The registry's host, with its port if it has one, such as ghcr.io.
	registry string,
	// The user to sign in as.
	username string,
	// The user's password or token.
	password *dagger.Secret,
) (*Renovate, error) {
	plaintext, err := password.Plaintext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the password: %w", err)
	}

	id, err := password.ID(ctx)
	if err != nil {
		return nil, fmt.Errorf("identify the password: %w", err)
	}

	rule, err := loginRule("docker", registry, username, plaintext)
	if err != nil {
		return nil, err
	}

	return m.withHostRule(ctx, rule, registry, username, string(id))
}

// WithGitLogin returns a Renovate that logs in to a Git server over HTTPS, beside any other
// it was given a login or a token for, to read the tags and branches of its repositories.
//
// The login is for the repositories that this host serves itself. Whether one redirects to
// another host is not checked here, so ask before a login is given for it. Renovate reads the
// login from its environment, and it is in neither the report nor the log. A wrong one is
// found by the lookup, which the server then refuses.
// +cache="session"
func (m *Renovate) WithGitLogin(
	ctx context.Context,
	// The server's host, with its port if it has one, such as git.example.com.
	host string,
	// The user to sign in as.
	username string,
	// The user's password or token.
	password *dagger.Secret,
) (*Renovate, error) {
	plaintext, err := password.Plaintext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the password: %w", err)
	}

	id, err := password.ID(ctx)
	if err != nil {
		return nil, fmt.Errorf("identify the password: %w", err)
	}

	out := m

	for _, datasource := range gitDatasources {
		rule, err := loginRule(datasource, host, username, plaintext)
		if err != nil {
			return nil, err
		}

		if out, err = out.withHostRule(ctx, rule, datasource, host, username, string(id)); err != nil {
			return nil, err
		}
	}

	return out, nil
}

// WithNpmToken returns a Renovate that asks the npm registry at an address with a token,
// beside any other it was given a login or a token for.
//
// The token goes to that address and what is under it, and to no other host, port or path,
// not even when the registry redirects there. Renovate reads it from its environment, and it
// is in neither the report nor the log. A wrong one is found by the lookup, whose log says
// what the registry answered.
// +cache="session"
func (m *Renovate) WithNpmToken(
	ctx context.Context,
	// The registry's address, such as https://npm.example.com/team.
	registry string,
	// The token, as npm sends it: one that an .npmrc has as _authToken.
	token *dagger.Secret,
) (*Renovate, error) {
	plaintext, err := token.Plaintext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the token: %w", err)
	}

	id, err := token.ID(ctx)
	if err != nil {
		return nil, fmt.Errorf("identify the token: %w", err)
	}

	rule, err := tokenRule(registry, plaintext)
	if err != nil {
		return nil, err
	}

	return m.withHostRule(ctx, rule, registry, string(id))
}

// WithInternalHost returns a Renovate that may ask host at an internal address, as one of
// a private network has.
//
// Renovate warns of each request to such an address that nothing permits, and says that a
// later major version refuses them. This permits host alone, and neither one below it in
// the same domain nor another that it redirects to.
// +cache="session"
func (m *Renovate) WithInternalHost(
	ctx context.Context,
	// The host, with its port if it has one, such as registry.example.com:5000.
	host string,
) (*Renovate, error) {
	if err := isHost(host); err != nil {
		return nil, err
	}

	return m.withHostRule(ctx, &hostRule{MatchHost: address(host)}, host)
}

// withHostRule returns a Renovate with rule after the host rules it has. What names tell
// rule from any other, and hold no secret.
func (m *Renovate) withHostRule(
	ctx context.Context, rule *hostRule, names ...string,
) (*Renovate, error) {
	before := ""

	if m.HostRules != nil {
		var err error
		if before, err = m.HostRules.Plaintext(ctx); err != nil {
			return nil, fmt.Errorf("read the host rules before: %w", err)
		}

		name, err := m.HostRules.Name(ctx)
		if err != nil {
			return nil, fmt.Errorf("name the host rules before: %w", err)
		}

		names = append(names, name)
	}

	rules, err := withRule(before, rule)
	if err != nil {
		return nil, err
	}

	// The engine records a secret's name, so it is made of the password's ID, and of
	// nothing the password could be guessed from.
	sum := sha256.Sum256([]byte(strings.Join(names, "\n")))

	out := *m
	out.HostRules = core.SetSecret("renovate-host-rules-"+hex.EncodeToString(sum[:]), rules)
	out.Ctr = m.Ctr.WithSecretVariable(hostRules, out.HostRules)

	return &out, nil
}

// isHost returns an error unless host is one, with its port if it has one.
func isHost(host string) error {
	if host == "" || strings.ContainsAny(host, "/@ \t\r\n") {
		return fmt.Errorf("%q is not a host, such as ghcr.io", host)
	}

	return nil
}

// gitDatasources are Renovate's names for what reads a Git server's tags, and its branches too.
var gitDatasources = []string{"git-tags", "git-refs"}

// loginRule returns the rule of the login of username to registry, for hostType alone.
func loginRule(hostType, registry, username, password string) (*hostRule, error) {
	if err := isHost(registry); err != nil {
		return nil, err
	}

	switch "" {
	case username:
		return nil, errors.New("the user name is empty")
	case password:
		return nil, errors.New("the password is empty")
	}

	return &hostRule{
		MatchHost: address(registry), HostType: hostType, Username: username, Password: password,
	}, nil
}

// tokenRule returns the rule of the token of the npm registry at an address.
func tokenRule(registry, token string) (*hostRule, error) {
	at, err := url.Parse(registry)
	if err != nil || at.Scheme != "https" && at.Scheme != "http" || at.Host == "" ||
		at.User != nil || at.RawQuery != "" || at.Fragment != "" {
		return nil, errors.New("the registry is not an address, such as https://npm.example.com")
	}

	if token == "" {
		return nil, errors.New("the token is empty")
	}

	return &hostRule{
		MatchHost: strings.TrimSuffix(registry, "/") + "/", HostType: "npm", Token: token,
	}, nil
}

// secret reports whether r logs in.
func (r *hostRule) secret() bool { return r.Username != "" || r.Token != "" }

// withRule returns before, the value of hostRules, with rule after what it has. It refuses
// a second login to one registry.
func withRule(before string, rule *hostRule) (string, error) {
	rules := make([]hostRule, 0, 1)

	if before != "" {
		if err := json.Unmarshal([]byte(before), &rules); err != nil {
			return "", fmt.Errorf("parse the host rules before: %w", err)
		}
	}

	for _, other := range rules {
		if rule.secret() && other.secret() && other.HostType == rule.HostType &&
			other.MatchHost == rule.MatchHost {
			return "", fmt.Errorf("%s has a login already", rule.MatchHost)
		}
	}

	out, err := json.Marshal(append(rules, *rule)) //nolint:gosec // Renovate reads its passwords here
	if err != nil {
		return "", fmt.Errorf("write the host rules: %w", err)
	}

	return string(out), nil
}

// address returns what Renovate matches registry, or any other host, by. It takes a host
// alone for every host below it too, and an address for that host alone.
func address(registry string) string {
	switch registry {
	case "docker.io", "registry-1.docker.io":
		// Where Renovate asks Docker Hub, whichever of its names an image has.
		registry = "index.docker.io"
	}

	return "https://" + registry + "/"
}
