// Package main is a Dagger module that writes the config.json docker login
// would, from which a tool that runs in a container reads its registry login.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"dagger.io/dagger/core"
	"github.com/docker/cli/cli/config/configfile"
	"github.com/docker/cli/cli/config/types"

	"dagger/docker-config/internal/dagger"
)

// dockerHub is the key config.json has Docker Hub's login under, whichever of
// its names it is given by.
const dockerHub = "https://index.docker.io/v1/"

// DockerConfig writes the config.json docker login would.
type DockerConfig struct{}

// Login returns a config.json with one login, as docker login writes it.
//
// It signs in to nothing, so a wrong password is found by the tool that reads
// the file. Give it to a tool's WithDockerConfig, or mount it as config.json in
// the directory DOCKER_CONFIG names.
// +cache="session"
func (*DockerConfig) Login(
	ctx context.Context,
	// The registry's host, with its port if it has one, such as ghcr.io.
	registry string,
	// The user to sign in as.
	username string,
	// The user's password or token.
	password *dagger.Secret,
) (*dagger.Secret, error) {
	plaintext, err := password.Plaintext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the password: %w", err)
	}

	contents, err := config(registry, username, plaintext)
	if err != nil {
		return nil, err
	}

	// The engine records a secret's name, so it is made of the password's ID, and
	// of nothing the password could be guessed from.
	id, err := password.ID(ctx)
	if err != nil {
		return nil, fmt.Errorf("identify the password: %w", err)
	}

	sum := sha256.Sum256([]byte(strings.Join([]string{registry, username, string(id)}, "\n")))

	return core.SetSecret("docker-config-"+hex.EncodeToString(sum[:]), contents), nil
}

// config returns the config.json that signs username in to registry with
// password.
func config(registry, username, password string) (string, error) {
	switch {
	case registry == "" || strings.ContainsAny(registry, "/ \t\r\n"):
		return "", fmt.Errorf("%q is not a registry's host, such as ghcr.io", registry)
	case username == "":
		return "", errors.New("the user name is empty")
	case strings.Contains(username, ":"):
		return "", errors.New("the user name has a colon, which ends it in config.json")
	case password == "":
		return "", errors.New("the password is empty")
	}

	file := configfile.New("")
	file.AuthConfigs[key(registry)] = types.AuthConfig{Username: username, Password: password}

	var contents bytes.Buffer
	if err := file.SaveToWriter(&contents); err != nil {
		return "", fmt.Errorf("write config.json: %w", err)
	}

	return contents.String(), nil
}

// key returns the key config.json has the login of registry under.
func key(registry string) string {
	switch registry {
	case "docker.io", "index.docker.io", "registry-1.docker.io":
		return dockerHub
	default:
		return registry
	}
}
