// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package declarations

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

// goSDKGenerator is the name of the Go SDK's generator in the tests' workspace.
const goSDKGenerator = "go-sdk/generate"

// The modules of the tests' workspace: top uses middle as a client, middle uses
// base, and alone uses none. Each is built from a package of its own name, and
// top and alone from shared too.
const (
	alone  = "cmd/alone"
	base   = "cmd/base"
	middle = "cmd/middle"
	top    = "cmd/top"
	// libraryMod is what the packages require.
	libraryMod = "pkg/go.mod"
)

// reachSource is the tests' workspace.
func reachSource() tree.Files {
	source := tree.Files{model.Config: `[modules.alone]
source = "cmd/alone"
[modules.base]
source = "cmd/base"
[modules.middle]
source = "cmd/middle"
[modules.top]
source = "cmd/top"
[sdks.go]
module = "go-sdk"
[sdks.go.scopes."cmd/alone"]
[sdks.go.scopes."cmd/base"]
[sdks.go.scopes."cmd/middle"]
clients = ["./cmd/base", "github.com/example/remote"]
[sdks.go.scopes."cmd/top"]
clients = ["./cmd/middle"]
`}

	const shared = ", \"../../pkg/shared/*.go\""

	for name, also := range map[string]string{
		"alone": shared, "base": "", "middle": "", "top": shared,
	} {
		source["cmd/"+name+"/"+manifest] = "name = \"" + name + "\"\ninclude = [\"../../pkg/" +
			name + "/*.go\", \"../../pkg/go.mod\"" + also + "]\n"
	}

	return source
}

// reachSDK is what the tests register as the Go SDK: its generator reads each
// go.mod and the modules' files, and writes *.gen.go whole.
func reachSDK() map[string]SDK {
	return map[string]SDK{goName: {
		Generator: model.Files{
			Inputs: append(slices.Clone(model.ModuleFiles), "**/go.mod"),
			Outputs: []model.Output{
				{Kind: model.Exclusive, Paths: []string{"**/*.gen.go"}},
				{Kind: model.Shared, Paths: []string{"**/go.sum"}, Part: model.Layout()},
			},
		},
		Code: []string{"**/*.go", "go.mod"},
	}}
}

// A change reaches the modules whose code it changes, wherever that code is, and
// each that uses one of those as a client, however far; a file nobody edits by
// hand reaches its own module alone. One the generator reads that is no
// module's reaches every module, since nothing says which.
func TestReached(t *testing.T) {
	withBuiltins(t, reachSDK())

	every := []string{alone, base, middle, top}

	const main = "/main.go"

	for name, tc := range map[string]struct {
		changed, want []string
		// every has the change reach every module, since its last file changed.
		every bool
	}{
		"nothing":               {},
		"a file no module has":  {changed: []string{"README.md", "pkg/unused/a.go"}},
		"a module's own file":   {changed: []string{alone + main}, want: []string{alone}},
		"a module others use":   {[]string{base + main}, []string{base, middle, top}, false},
		"a module one uses":     {[]string{middle + main}, []string{middle, top}, false},
		"a library of one":      {changed: []string{"pkg/alone/a.go"}, want: []string{alone}},
		"a library of a client": {[]string{"pkg/base/a.go"}, []string{base, middle, top}, false},
		"a library of two":      {[]string{"pkg/shared/a.go"}, []string{alone, top}, false},
		"a generated file":      {changed: []string{base + "/dagger.gen.go"}, want: []string{base}},
		"a file that is not Go": {changed: []string{base + "/notes.txt"}, want: []string{base}},
		"a module's own go.mod": {changed: []string{alone + "/go.mod"}, want: []string{alone}},
		"a module's own go.sum": {changed: []string{alone + "/go.sum"}, want: []string{alone}},
		"two changes": {
			[]string{alone + main, middle + main}, []string{alone, middle, top}, false,
		},
		"a name that only begins so": {changed: []string{alone + "2/main.go"}},
		"the configuration":          {[]string{model.Config}, every, true},
		"the lock":                   {[]string{lockFile}, every, true},
		"a library's requirements":   {[]string{libraryMod}, every, true},
		"a library's checksums":      {[]string{"pkg/go.sum"}, every, true},
		"requirements none lists":    {[]string{"far/go.mod"}, every, true},
		"a module that is gone":      {[]string{"cmd/gone/main.go", "cmd/gone/" + manifest}, every, true},
		"one of those after another": {[]string{alone + main, libraryMod}, every, true},
	} {
		t.Run(name, func(t *testing.T) {
			r, ok, err := Reached(t.Context(), reachSource(), goSDKGenerator, tc.changed)
			if err != nil || !ok {
				t.Fatalf("Reached = %v, %v", ok, err)
			}

			if !slices.Equal(r.Modules, tc.want) || r.Of != len(every) {
				t.Errorf("reached %q of %d, want %q of %d", r.Modules, r.Of, tc.want, len(every))
			}

			var since string
			if tc.every {
				since = tc.changed[len(tc.changed)-1] + " changed"
			}

			if r.Every != since {
				t.Errorf("every since %q, want %q", r.Every, since)
			}
		})
	}
}

// A module at the root is reached by every change, and does not make a change
// of the configuration, or of what a library requires, its own.
func TestReachedRoot(t *testing.T) {
	withBuiltins(t, reachSDK())

	source := reachSource()
	source[model.Config] += "[modules.root]\nsource = \".\"\n[sdks.go.scopes.\".\"]\n"
	source[manifest] = "name = \"root\"\n"

	every := []string{".", alone, base, middle, top}

	for changed, want := range map[string][]string{
		alone + "/main.go": {".", alone},
		"go.mod":           {"."},
		"far/go.mod":       every,
		model.Config:       every,
		lockFile:           every,
	} {
		r, ok, err := Reached(t.Context(), source, goSDKGenerator, []string{changed})
		if err != nil || !ok || !slices.Equal(r.Modules, want) {
			t.Errorf("%s reaches %q, want %q; %v, %v", changed, r.Modules, want, ok, err)
		}
	}
}

// The generator of a module is no SDK's, nor is another function of the SDK's
// module; a workspace whose files cannot be read is an error, not one a change
// does not reach.
func TestReachedOther(t *testing.T) {
	withBuiltins(t, reachSDK())

	for _, name := range []string{"alone/generate", "go-sdk/other", "generate"} {
		if _, ok, err := Reached(t.Context(), reachSource(), name, nil); ok || err != nil {
			t.Errorf("Reached(%s) = %v, %v, want the generator of no SDK", name, ok, err)
		}

		if _, ok, err := EveryModule(t.Context(), reachSource(), name, ""); ok || err != nil {
			t.Errorf("EveryModule(%s) = %v, %v, want the generator of no SDK", name, ok, err)
		}
	}

	noManifest := reachSource()
	delete(noManifest, base+"/"+manifest)

	for name, source := range map[string]tree.Files{
		"no configuration": {}, "a broken one": {model.Config: "["},
		"a module with no manifest": noManifest,
	} {
		if r, ok, err := Reached(t.Context(), source, goSDKGenerator, nil); ok || err == nil {
			t.Errorf("%s: Reached = %v, %v, want an error", name, r, ok)
		}
	}
}

// The shortened configuration names the modules reached and no other, and one
// that would not is refused.
func TestShorten(t *testing.T) {
	withBuiltins(t, reachSDK())

	config := reachSource()[model.Config]

	r, _, err := Reached(t.Context(), reachSource(), goSDKGenerator, []string{middle + "/main.go"})
	if err != nil {
		t.Fatal(err)
	}

	short, err := r.Shorten(config)
	if err != nil {
		t.Fatal(err)
	}

	for dir, want := range map[string]bool{alone: false, base: false, middle: true, top: true} {
		if got := strings.Contains(short, "scopes.'"+dir+"'"); got != want {
			t.Errorf("names %s = %v, want %v, in\n%s", dir, got, want, short)
		}
	}

	r.Modules = append(r.Modules, "cmd/unknown")
	if _, err := r.Shorten(config); !errors.Is(err, errScopes) {
		t.Errorf("Shorten to a module the configuration does not name = %v", err)
	}
}

// Every module is the reach of a reconcile of everything, for the reason given,
// and what is written says which modules and of how many, or why every one.
func TestReachString(t *testing.T) {
	withBuiltins(t, reachSDK())

	all, ok, err := EveryModule(t.Context(), reachSource(), goSDKGenerator, "it says so")
	if err != nil || !ok {
		t.Fatalf("EveryModule = %v, %v", ok, err)
	}

	for want, r := range map[string]Reach{
		"SDK code of every module, 4, since it says so":   all,
		"SDK code of 0 of 4 modules":                      {Of: 4},
		"SDK code of 2 of 4 modules: cmd/base, cmd/alone": {Of: 4, Modules: []string{base, alone}},
	} {
		if got := r.String(); got != want {
			t.Errorf("String = %q, want %q", got, want)
		}
	}
}
