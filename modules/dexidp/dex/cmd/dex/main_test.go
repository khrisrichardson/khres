// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestNew(t *testing.T) {
	m := New("omni", nil, "https://omni:8099/oidc/consume", "dex")
	if m.Host != "dex" || m.URL != "http://dex:5556/dex" {
		t.Errorf("New(host dex) = %+v", m)
	}

	// An IPv6 address takes brackets before a port.
	if m := New("omni", nil, "", "::1"); m.URL != "http://[::1]:5556/dex" {
		t.Errorf("New(host ::1) = %+v", m)
	}
}

func TestConfig(t *testing.T) {
	out, err := config(New("omni", nil, "", "dex").URL, "omni", "https://omni:8099/oidc/consume")
	if err != nil {
		t.Fatal(err)
	}

	var cfg struct {
		Issuer           string `yaml:"issuer"`
		EnablePasswordDB bool   `yaml:"enablePasswordDB"`
		StaticPasswords  []any  `yaml:"staticPasswords"`
		Web              struct {
			HTTP string `yaml:"http"`
		} `yaml:"web"`
		StaticClients []struct {
			ID           string   `yaml:"id"`
			Secret       string   `yaml:"secret"`
			SecretEnv    string   `yaml:"secretEnv"`
			RedirectURIs []string `yaml:"redirectURIs"`
		} `yaml:"staticClients"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Issuer != "http://dex:5556/dex" || cfg.Web.HTTP != "0.0.0.0:5556" {
		t.Errorf("issuer %q, listening on %q", cfg.Issuer, cfg.Web.HTTP)
	}
	// Dex starts only with a connector; the password database is it, empty.
	if !cfg.EnablePasswordDB || len(cfg.StaticPasswords) != 0 {
		t.Errorf("password database enabled %v with %d users, want enabled and empty",
			cfg.EnablePasswordDB, len(cfg.StaticPasswords))
	}

	if len(cfg.StaticClients) != 1 {
		t.Fatalf("%d clients, want 1", len(cfg.StaticClients))
	}

	c := cfg.StaticClients[0]
	// The secret is read from the environment, never written in the file.
	if c.ID != "omni" || c.Secret != "" || c.SecretEnv != secretEnv ||
		len(c.RedirectURIs) != 1 || c.RedirectURIs[0] != "https://omni:8099/oidc/consume" {
		t.Errorf("client = %+v", c)
	}
}
