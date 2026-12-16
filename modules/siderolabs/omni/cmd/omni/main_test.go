// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// clusterTemplate is a cluster template shaped as cluster.yaml is.
const clusterTemplate = `kind: Cluster
name: khres
talos:
  version: v1.14.7
---
kind: ControlPlane
machines:
- 4c4c4544-0000-1000-8000-000000000001
- 4c4c4544-0000-1000-8000-000000000002
---
kind: Workers
machines:
- 4c4c4544-0000-1000-8000-000000000003
`

func TestTemplateMachines(t *testing.T) {
	ids, talos, err := templateMachines(clusterTemplate)

	want := []string{
		"4c4c4544-0000-1000-8000-000000000001",
		"4c4c4544-0000-1000-8000-000000000002",
		"4c4c4544-0000-1000-8000-000000000003",
	}
	if err != nil || !slices.Equal(ids, want) || talos != "v1.14.7" {
		t.Errorf("templateMachines = %v, %q, %v; want %v, v1.14.7", ids, talos, err, want)
	}

	for name, bad := range map[string]string{
		"a machine that is not a UUID": strings.Replace(clusterTemplate,
			"4c4c4544-0000-1000-8000-000000000003", "worker-1", 1),
		"no Talos version": strings.Replace(clusterTemplate, "  version: v1.14.7\n", "", 1),
		"no machines":      "kind: Cluster\ntalos:\n  version: v1.14.7\n",
		"not YAML":         "kind: [",
	} {
		if ids, talos, err := templateMachines(bad); err == nil {
			t.Errorf("%s: templateMachines = %v, %q; want an error", name, ids, talos)
		}
	}
}

func TestClusterScript(t *testing.T) {
	ids := []string{
		"4c4c4544-0000-1000-8000-000000000001",
		"4c4c4544-0000-1000-8000-000000000002",
	}

	script := clusterScript(ids)
	for _, want := range []string{
		`kernel_args=$(omnictl jointoken kernel-args)`,
		`--kernel-args="$kernel_args" --machines=2 --talos-version="$TALOS_VERSION"`,
		`[ $# -eq 2 ]`,
		`-e "s/4c4c4544-0000-1000-8000-000000000001/$1/g" ` +
			`-e "s/4c4c4544-0000-1000-8000-000000000002/$2/g"` +
			` "$TEMPLATE" > "$EMULATED"`,
		`omnictl cluster template sync -f "$EMULATED"`,
		`exec omnictl cluster template status -f "$EMULATED" --wait "$WAIT"`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q:\n%s", want, script)
		}
	}
	// The join token is fetched, and talemu started, before the script waits
	// for its machines.
	token, start := strings.Index(script, "jointoken"), strings.Index(script, "talemu --kernel-args")

	wait := strings.Index(script, "for i in")
	if token > start || start > wait {
		t.Errorf("script waits before it starts talemu:\n%s", script)
	}
}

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
