// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package toml_test

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/dagger/toml"
)

// toolDir is the directory of the tests' tool module, named toolModule.
const (
	toolDir    = "modules/o/r/cmd/tool"
	toolModule = "tool"
)

// modDir is the directory of the tests' workspace module, named modModule.
const (
	modDir    = ".dagger/modules/mod"
	modModule = "mod"
	sdkModule = "go-sdk"
)

func TestModules(t *testing.T) {
	got, err := toml.Modules(`
[modules.tool]
source = "modules/o/r/cmd/tool/"

[modules.mod]
source = ".dagger/modules/mod"


[modules.go-sdk]
source = "github.com/dagger/go-sdk@v1.0.0"
`)

	want := map[string]string{
		toolModule: toolDir,
		modModule:  modDir,
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("Modules = %v, %v, want %v", got, err, want)
	}

	if _, err := toml.Modules("[modules"); err == nil {
		t.Error("Modules parsed a malformed dagger.toml")
	}
}

// Elsewhere reads each module from elsewhere with its source as recorded, and
// leaves out the workspace's own.
func TestElsewhere(t *testing.T) {
	got, err := toml.Elsewhere(`
[modules.tool]
source = "modules/o/r/cmd/tool"

[modules.go-sdk]
source = "github.com/dagger/go-sdk@v1.0.0"
`)

	want := map[string]string{sdkModule: "github.com/dagger/go-sdk@v1.0.0"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("Elsewhere = %v, %v, want %v", got, err, want)
	}

	if _, err := toml.Elsewhere("[modules"); err == nil {
		t.Error("Elsewhere parsed a malformed dagger.toml")
	}
}

func TestTargetVersion(t *testing.T) {
	got, err := toml.TargetVersion(`
[modules.go-sdk]
source = "github.com/dagger/go-sdk"

[modules.go-sdk.settings]
targetVersion = "v1.0.0-beta.30"

[sdks.go]
module = "go-sdk"
`)
	if err != nil || got != "v1.0.0-beta.30" {
		t.Errorf("TargetVersion = %q, %v", got, err)
	}

	const none = "[sdks.go]\nmodule = \"go-sdk\"\n"
	if got, err := toml.TargetVersion(none); !errors.Is(err, toml.ErrNoTargetVersion) {
		t.Errorf("TargetVersion of a dagger.toml that sets none = %q, %v", got, err)
	}
}

// A dang.toml's release is that of the Dagger it imports, and one that imports
// none is an error, not a release without a name.
func TestEntrypointVersion(t *testing.T) {
	got, err := toml.EntrypointVersion(`
dang = "2.1"

[imports]

[imports.Dagger]
dagger = "v1.0.0"
`)
	if err != nil || got != "v1.0.0" {
		t.Errorf("EntrypointVersion = %q, %v", got, err)
	}

	for _, contents := range []string{"dang = \"2.1\"\n\n[imports]\n", "[imports"} {
		if got, err := toml.EntrypointVersion(contents); err == nil {
			t.Errorf("EntrypointVersion(%q) = %q, want an error", contents, got)
		}
	}
}

// Clients reads every SDK scope's clients, by the scope's directory, each path
// cleaned.
func TestClients(t *testing.T) {
	got, err := toml.Clients(`
[sdks.go]
module = "go-sdk"

[sdks.go.scopes."modules/o/r/cmd/tool"]
is-module = true
name = "tool"
clients = ["./modules/p/q/cmd/a", "./modules/p/q/cmd/b"]

[sdks.go.scopes.".dagger/modules/mod/"]
is-module = true
name = "mod"
`)

	want := map[string][]string{
		toolDir: {
			"modules/p/q/cmd/a", "modules/p/q/cmd/b",
		},
	}
	if err != nil || !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Clients = %v, %v, want %v", got, err, want)
	}

	if _, err := toml.Clients("[sdks"); err == nil {
		t.Error("Clients parsed a malformed dagger.toml")
	}
}

// SDKModules reads the module of each SDK.
func TestSDKModules(t *testing.T) {
	got, err := toml.SDKModules(`
[modules.go-sdk]
source = "github.com/dagger/go-sdk"

[sdks.go]
module = "go-sdk"

[sdks.go.scopes."modules/o/r/cmd/tool"]
name = "tool"
`)

	want := map[string]string{"go": "go-sdk"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("SDKModules = %v, %v, want %v", got, err, want)
	}

	if _, err := toml.SDKModules("[sdks"); err == nil {
		t.Error("SDKModules parsed a malformed dagger.toml")
	}
}

// A source in the workspace is a path; one elsewhere starts with a host.
func TestLocal(t *testing.T) {
	for source, want := range map[string]bool{
		toolDir:                    true,
		modDir:                     true,
		"./m":                      true,
		"../m":                     true,
		"github.com/dagger/go-sdk": false,
	} {
		if got := toml.Local(source); got != want {
			t.Errorf("Local(%q) = %v, want %v", source, got, want)
		}
	}
}

func TestSkips(t *testing.T) {
	got, err := toml.Skips(`
[modules.tool]
source = "modules/o/r/cmd/tool"
# What this workspace has no subject for.
check.skip = ["clusters", "boot"]
generate.skip = ["render"]

[modules.mod]
source = ".dagger/modules/mod"
up.skip = ["server"]
`)

	want := []toml.Skip{
		{Module: modModule, Action: "up", Pattern: "server"},
		{Module: toolModule, Action: "check", Pattern: "boot"},
		{Module: toolModule, Action: "check", Pattern: "clusters"},
		{Module: toolModule, Action: "generate", Pattern: "render"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Skips = %v, %v, want %v", got, err, want)
	}

	if _, err := toml.Skips("[modules"); err == nil {
		t.Error("Skips parsed a malformed dagger.toml")
	}
}

// Settings reads what each module is set, whatever its type, and refuses a malformed
// dagger.toml.
func TestSettings(t *testing.T) {
	const config = `
[modules.tool.settings]
path = "./a"
strict = true
[modules.mod]
source = "cmd/mod"
`

	got, err := toml.Settings(config)
	want := map[string]map[string]any{toolModule: {"path": "./a", "strict": true}, modModule: nil}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Settings = %v, %v, want %v", got, err, want)
	}

	if _, err := toml.Settings("[modules"); err == nil {
		t.Error("Settings parsed a malformed dagger.toml")
	}
}

// ListSetting reads the list a module sets, by the module's own name, and
// refuses a value that is no list of strings, which it would otherwise read as
// nothing set.
func TestListSetting(t *testing.T) {
	const (
		list   = "paths"
		config = `
[modules.tool.settings]
paths = ["a", "b/c"]
one = "a"
mixed = ["a", 1]

[modules.mod.settings]
paths = ["d"]
`
	)

	for _, c := range []struct {
		module, setting string
		want            []string
		fails           bool
	}{
		{toolModule, list, []string{"a", "b/c"}, false},
		{modModule, list, []string{"d"}, false},
		{modModule, "one", nil, false},
		{"absent", list, nil, false},
		{toolModule, "one", nil, true},
		{toolModule, "mixed", nil, true},
	} {
		got, err := toml.ListSetting(config, c.module, c.setting)
		if (err != nil) != c.fails || !slices.Equal(got, c.want) {
			t.Errorf("ListSetting(%s, %s) = %q, %v, want %q, an error %v",
				c.module, c.setting, got, err, c.want, c.fails)
		}
	}

	if _, err := toml.ListSetting("[modules", toolModule, list); err == nil {
		t.Error("ListSetting parsed a malformed dagger.toml")
	}
}

// The directories of the scopes tests' dagger.toml, scopeP another SDK's: scopeA
// and scopeP have scopeB as a client.
const (
	scopeA = "cmd/a"
	scopeB = "cmd/b"
	scopeP = "cmd/p"
)

// Only the directories to keep stay recorded, each as it was, and so does every
// other value: the modules, the SDK's own settings, and another SDK's
// directories.
func TestWithScopes(t *testing.T) {
	const config = `[modules.a]
source = "cmd/a"
[modules.a.settings]
strict = ["yes"]
[sdks.go]
module = "go-sdk"
[sdks.go.scopes."cmd/a"]
is-module = true
clients = ["./cmd/b"]
[sdks.go.scopes."./cmd/b"]
is-module = true
[sdks.python.scopes."cmd/p"]
is-module = true
clients = ["./cmd/b"]
`

	both := []string{scopeA, scopeB}

	scopes, err := toml.Scopes(config, "go")
	if err != nil || !slices.Equal(scopes, both) {
		t.Errorf("Scopes = %q, %v, want %q", scopes, err, both)
	}

	for name, tc := range map[string]struct{ keep, scopes, clients []string }{
		"the first":     {both[:1], both[:1], []string{scopeA, scopeP}},
		"the second":    {both[1:], both[1:], []string{scopeP}},
		"both":          {both, both, []string{scopeA, scopeP}},
		"none":          {nil, nil, []string{scopeP}},
		"one not there": {[]string{"cmd/c"}, nil, []string{scopeP}},
	} {
		short, err := toml.WithScopes(config, "go", tc.keep)
		if err != nil {
			t.Fatal(err)
		}

		if got, err := toml.Scopes(short, "go"); err != nil || !slices.Equal(got, tc.scopes) {
			t.Errorf("%s: Scopes = %q, %v, want %q", name, got, err, tc.scopes)
		}

		if clients, err := toml.Clients(short); err != nil ||
			!slices.Equal(slices.Sorted(maps.Keys(clients)), tc.clients) {
			t.Errorf("%s: Clients = %v, %v, want those of %q", name, clients, err, tc.clients)
		}

		if sdks, err := toml.SDKModules(short); err != nil || sdks["go"] != sdkModule {
			t.Errorf("%s: SDKModules = %v, %v, want them as they were", name, sdks, err)
		}

		if set, err := toml.ListSetting(short, "a", "strict"); err != nil || len(set) != 1 {
			t.Errorf("%s: the module's setting is %q, %v, want it as it was", name, set, err)
		}
	}

	if _, err := toml.Scopes("[", "go"); err == nil {
		t.Error("Scopes read a file that is not TOML")
	}

	if _, err := toml.WithScopes("[", "go", nil); err == nil {
		t.Error("WithScopes read a file that is not TOML")
	}
}

// Alone, an SDK keeps its module's entry whole, and no other module, SDK or
// directory is left; an SDK that is no module of the configuration's is an error.
func TestSDKAlone(t *testing.T) {
	const config = `[modules.go-sdk]
source = "github.com/dagger/go-sdk@v1"
[modules.go-sdk.settings]
targetVersion = "v1.0.0"
[modules.lib]
source = "lib"
[sdks.go]
module = "go-sdk"
[sdks.go.scopes.lib]
name = "lib"
[sdks.other]
module = "gone"
`

	alone, err := toml.SDKAlone(config, "go")
	if err != nil {
		t.Fatal(err)
	}

	if v, err := toml.TargetVersion(alone); err != nil || v != "v1.0.0" {
		t.Errorf("TargetVersion = %q, %v, in\n%s", v, err, alone)
	}

	if from, err := toml.Elsewhere(alone); err != nil ||
		from[sdkModule] != "github.com/dagger/go-sdk@v1" {
		t.Errorf("Elsewhere = %v, %v, in\n%s", from, err, alone)
	}

	for _, gone := range []string{"lib", "scopes", "other"} {
		if strings.Contains(alone, gone) {
			t.Errorf("it holds %s:\n%s", gone, alone)
		}
	}

	for name, contents := range map[string]string{
		"a module that is gone": "other", "an SDK not there": "none",
	} {
		if alone, err := toml.SDKAlone(config, contents); err == nil {
			t.Errorf("%s: SDKAlone = %q, want an error", name, alone)
		}
	}

	if _, err := toml.SDKAlone("[", "go"); err == nil {
		t.Error("SDKAlone read a broken dagger.toml")
	}
}
