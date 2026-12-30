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
	"strings"

	"dagger.io/dagger/core"

	"dagger/renovate/internal/dagger"
)

// hostRules is the environment variable Renovate reads its logins from.
const hostRules = "RENOVATE_HOST_RULES"

// hostRule is a login of Renovate's, as its hostRules option has one.
type hostRule struct {
	MatchHost string `json:"matchHost"`
	HostType  string `json:"hostType"`
	Username  string `json:"username"`
	Password  string `json:"password"`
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

	before, named := "", []string{registry, username, string(id)}

	if m.HostRules != nil {
		if before, err = m.HostRules.Plaintext(ctx); err != nil {
			return nil, fmt.Errorf("read the logins before: %w", err)
		}

		var name string
		if name, err = m.HostRules.Name(ctx); err != nil {
			return nil, fmt.Errorf("name the logins before: %w", err)
		}

		named = append(named, name)
	}

	rules, err := withRule(before, registry, username, plaintext)
	if err != nil {
		return nil, err
	}

	// The engine records a secret's name, so it is made of the password's ID, and of
	// nothing the password could be guessed from.
	sum := sha256.Sum256([]byte(strings.Join(named, "\n")))

	out := *m
	out.HostRules = core.SetSecret("renovate-host-rules-"+hex.EncodeToString(sum[:]), rules)
	out.Ctr = m.Ctr.WithSecretVariable(hostRules, out.HostRules)

	return &out, nil
}

// withRule returns before, the value of hostRules, with the login of username to registry
// after what it has.
func withRule(before, registry, username, password string) (string, error) {
	switch {
	case registry == "" || strings.ContainsAny(registry, "/@ \t\r\n"):
		return "", fmt.Errorf("%q is not a registry's host, such as ghcr.io", registry)
	case username == "":
		return "", errors.New("the user name is empty")
	case password == "":
		return "", errors.New("the password is empty")
	}

	rules := make([]hostRule, 0, 1)

	if before != "" {
		if err := json.Unmarshal([]byte(before), &rules); err != nil {
			return "", fmt.Errorf("parse the logins before: %w", err)
		}
	}

	for _, rule := range rules {
		if rule.MatchHost == address(registry) {
			return "", fmt.Errorf("%s has a login already", registry)
		}
	}

	rules = append(rules, hostRule{
		MatchHost: address(registry), HostType: "docker",
		Username: username, Password: password,
	})

	out, err := json.Marshal(rules) //nolint:gosec // Renovate reads its passwords from here
	if err != nil {
		return "", fmt.Errorf("write the logins: %w", err)
	}

	return string(out), nil
}

// address returns what Renovate matches registry by. It takes a host alone for every host
// below it too, and an address for that host alone.
func address(registry string) string {
	switch registry {
	case "docker.io", "registry-1.docker.io":
		// Where Renovate asks Docker Hub, whichever of its names an image has.
		registry = "index.docker.io"
	}

	return "https://" + registry + "/"
}
