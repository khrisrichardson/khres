// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestSignIn checks the entrypoint reads the key from the account volume and
// never prints it.
func TestSignIn(t *testing.T) {
	for _, want := range []string{
		accountDir + "/key", "export OMNI_SERVICE_ACCOUNT_KEY", `exec "$@"`,
	} {
		if !strings.Contains(signIn, want) {
			t.Errorf("signIn lacks %q:\n%s", want, signIn)
		}
	}

	if strings.Contains(signIn, `cat "$key"`+"\n") || strings.Contains(signIn, "echo \"$OMNI") {
		t.Errorf("signIn prints the key:\n%s", signIn)
	}
}

func TestConfig(t *testing.T) {
	m := &Omni{Host: "omni", URL: "https://omni:8099", EulaName: "name"}

	out, err := m.config("email", "secret", "http://dex:5556/dex")
	if err != nil {
		t.Fatal(err)
	}

	var cfg struct {
		Services struct {
			API struct {
				AdvertisedURL string `yaml:"advertisedURL"`
			} `yaml:"api"`
			MachineAPI struct {
				Endpoint      string `yaml:"endpoint"`
				AdvertisedURL string `yaml:"advertisedURL"`
			} `yaml:"machineAPI"`
			Siderolink struct {
				EventSinkPort int `yaml:"eventSinkPort"`
				WireGuard     struct {
					AdvertisedEndpoint string `yaml:"advertisedEndpoint"`
				} `yaml:"wireGuard"`
			} `yaml:"siderolink"`
		} `yaml:"services"`
		Auth struct {
			OIDC struct {
				Enabled      bool   `yaml:"enabled"`
				ClientID     string `yaml:"clientID"`
				ClientSecret string `yaml:"clientSecret"`
				ProviderURL  string `yaml:"providerURL"`
			} `yaml:"oidc"`
			InitialServiceAccount struct {
				KeyPath string `yaml:"keyPath"`
			} `yaml:"initialServiceAccount"`
		} `yaml:"auth"`
		EulaAccept struct {
			Name  string `yaml:"name"`
			Email string `yaml:"email"`
		} `yaml:"eulaAccept"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}

	s, a := cfg.Services, cfg.Auth
	for _, c := range []struct{ name, got, want string }{
		{"API URL", s.API.AdvertisedURL, "https://omni:8099"},
		{"machine API endpoint", s.MachineAPI.Endpoint, "0.0.0.0:8090"},
		{"machine API URL", s.MachineAPI.AdvertisedURL, "grpc://omni:8090"},
		{"WireGuard endpoint", s.Siderolink.WireGuard.AdvertisedEndpoint, "omni:50180"},
		{"OIDC client", a.OIDC.ClientID, "omni"},
		{"OIDC secret", a.OIDC.ClientSecret, "secret"},
		{"OIDC provider", a.OIDC.ProviderURL, "http://dex:5556/dex"},
		{"service account key", a.InitialServiceAccount.KeyPath, "/var/lib/omni-account/key"},
		{"EULA name", cfg.EulaAccept.Name, "name"},
		{"EULA email", cfg.EulaAccept.Email, "email"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}

	if !a.OIDC.Enabled {
		t.Error("OIDC is not enabled; Omni starts only with a provider")
	}
	// The event sink moves off the machine API's port, which the machine API
	// holds on every address.
	if s.Siderolink.EventSinkPort == machineAPIPort || s.Siderolink.EventSinkPort != eventSinkPort {
		t.Errorf("event sink port = %d, want %d", s.Siderolink.EventSinkPort, eventSinkPort)
	}
}

func TestSignedIn(t *testing.T) {
	got := signedIn("omnictl", "get", "clusters")

	want := []string{"sh", "-c", signIn, "sign-in", "omnictl", "get", "clusters"}
	if !slices.Equal(got, want) {
		t.Errorf("signedIn = %q, want %q", got, want)
	}
}
