// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"github.com/docker/cli/cli/config/configfile"
)

const (
	registry = "ghcr.io"
	username = "someone"
	letters  = "letters"
)

// TestConfig checks that Docker's own reader finds the login that was given,
// whatever is in the password, under the key it has for the registry.
func TestConfig(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ registry, password, key string }{
		"a plain password":  {registry, letters, registry},
		"a quote":           {registry, `a"b'c`, registry},
		"a backslash":       {registry, `a\b\n`, registry},
		"a colon":           {registry, "a:b:", registry},
		"a line's end":      {registry, "a\n", registry},
		"a dollar":          {registry, "$PATH`id`", registry},
		"other letters":     {registry, "pässwörd", registry},
		"a port":            {"localhost:5000", letters, "localhost:5000"},
		"Docker Hub":        {"docker.io", letters, dockerHub},
		"Docker Hub's host": {"index.docker.io", letters, dockerHub},
	} {
		contents, err := config(tt.registry, username, tt.password)
		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		read := configfile.New("")
		if err := read.LoadFromReader(strings.NewReader(contents)); err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		got := read.AuthConfigs[tt.key]
		if len(read.AuthConfigs) != 1 || got.Username != username || got.Password != tt.password {
			t.Errorf("%s: Docker does not read the login back under %s", name, tt.key)
		}
	}
}

// TestConfigRefuses checks that what could be no login, or would be read as
// another, is refused, and that no error says the password.
func TestConfigRefuses(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ registry, username, password string }{
		"no registry":              {"", username, letters},
		"a registry's URL":         {"https://ghcr.io", username, letters},
		"an image's repository":    {"ghcr.io/owner/image", username, letters},
		"no user name":             {registry, "", letters},
		"a colon in the user name": {registry, "some:one", letters},
		"no password":              {registry, username, ""},
	} {
		contents, err := config(tt.registry, tt.username, tt.password)
		if err == nil || contents != "" {
			t.Errorf("%s: not refused", name)

			continue
		}

		if tt.password != "" && strings.Contains(err.Error(), tt.password) {
			t.Errorf("%s: the error says the password", name)
		}
	}
}
