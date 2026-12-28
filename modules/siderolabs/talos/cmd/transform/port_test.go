// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

const portCode = `package main

import (
	"fmt"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
	"example.com/unrelated/pkg"
)
`

const portMod = `module dagger/port

go 1.27.4

require (
	example.com/unrelated v1.0.0
	github.com/google/go-containerregistry v0.22.0
	github.com/sigstore/cosign/v3 v3.1.6
	github.com/sigstore/sigstore v1.10.10
)

// Held where Talos builds them.
replace github.com/sigstore/cosign/v3 => github.com/sigstore/cosign/v3 v3.1.3

replace example.com/local => ../local
`

const talosMod = `module github.com/siderolabs/talos

go 1.25

require (
	github.com/google/go-containerregistry v0.21.9
	github.com/sigstore/cosign/v3 v3.1.3
	github.com/sigstore/rekor v1.4.0
	github.com/sigstore/sigstore v1.10.9
	github.com/theupdateframework/go-tuf/v2 v2.4.1
	google.golang.org/grpc v1.80.0
)
`

// portPackages is what go list prints for the port's module: its own package
// reaches grpc itself, and go-tuf only through sigstore.
const portPackages = "dagger/port/verify dagger/port true|" +
	"github.com/sigstore/sigstore/pkg/cryptoutils google.golang.org/grpc/codes\n" +
	"github.com/sigstore/sigstore/pkg/cryptoutils github.com/sigstore/sigstore false|" +
	"github.com/theupdateframework/go-tuf/v2/metadata\n" +
	"github.com/theupdateframework/go-tuf/v2/metadata " +
	"github.com/theupdateframework/go-tuf/v2 false|\n" +
	"google.golang.org/grpc/codes google.golang.org/grpc false|\n" +
	"fmt|\n"

// Each module the port reaches, from a publisher of a module it imports, that
// Talos requires is held at Talos's version, rekor included though the port does
// not import it, and so is go-tuf, which only sigstore reaches. A general library
// the module also reaches itself, such as grpc, keeps its own version; a held
// module the port no longer reaches is let go; a replace by directory stays.
func TestHoldVersions(t *testing.T) {
	talos, err := modfile.ParseLax("go.mod", []byte(talosMod), nil)
	if err != nil {
		t.Fatal(err)
	}

	imports, err := thirdPartyImports(portCode)
	if err != nil {
		t.Fatal(err)
	}

	reached := map[string]bool{
		"github.com/google/go-containerregistry": true, "github.com/sigstore/sigstore": true,
		"github.com/sigstore/rekor": true, "google.golang.org/grpc": true, "example.com/unrelated": true,
	}

	got, err := holdVersions(imports, reached, parsePackages(portPackages), portMod, talos)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"github.com/google/go-containerregistry => github.com/google/go-containerregistry v0.21.9",
		"github.com/sigstore/rekor => github.com/sigstore/rekor v1.4.0",
		"github.com/sigstore/sigstore => github.com/sigstore/sigstore v1.10.9",
		"github.com/theupdateframework/go-tuf/v2 => github.com/theupdateframework/go-tuf/v2 v2.4.1",
		"example.com/local => ../local",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("go.mod lacks %q:\n%s", want, got)
		}
	}

	for _, unwanted := range []string{"cosign/v3 => ", "example.com/unrelated =>", "grpc =>"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("go.mod holds %q, which the port does not import from Talos:\n%s", unwanted, got)
		}
	}
}

// settledTalosMod is a Talos release that requires a library only the version of
// sigstore it holds reaches.
const settledTalosMod = `module github.com/siderolabs/talos

go 1.25

require (
	filippo.io/edwards25519 v1.2.0
	github.com/sigstore/sigstore v1.10.9
	github.com/theupdateframework/go-tuf/v2 v2.4.1
)
`

// packagesAt returns what go list prints for a module with go.mod mod: sigstore
// reaches edwards25519 at the version Talos requires, and go-tuf at any other.
func packagesAt(mod string) string {
	library, pkg := "github.com/theupdateframework/go-tuf/v2", "metadata"
	if strings.Contains(mod, "sigstore => github.com/sigstore/sigstore v1.10.9") {
		library, pkg = "filippo.io/edwards25519", "field"
	}

	imported := library + "/" + pkg

	return "dagger/port/verify dagger/port true|github.com/sigstore/sigstore/pkg/cryptoutils\n" +
		"github.com/sigstore/sigstore/pkg/cryptoutils github.com/sigstore/sigstore false|" +
		imported + "\n" + imported + " " + library + " false|\n"
}

// A library held at Talos's version can reach another module than the version it
// replaces, so one run ends holding what the module reaches with the versions
// held: a second run changes nothing.
func TestSettle_HeldVersionReachesAnotherModule(t *testing.T) {
	talos, err := modfile.ParseLax("go.mod", []byte(settledTalosMod), nil)
	if err != nil {
		t.Fatal(err)
	}

	imports := []string{"github.com/sigstore/sigstore/pkg/cryptoutils"}
	reached := map[string]bool{"github.com/sigstore/sigstore": true}

	var got string

	hold := func(mod string) (string, error) {
		held, holdErr := holdVersions(imports, reached, parsePackages(packagesAt(mod)), mod, talos)
		got = held

		return held, holdErr
	}

	err = settle(portMod, hold)
	if err != nil {
		t.Fatal(err)
	}

	want := "filippo.io/edwards25519 => filippo.io/edwards25519 v1.2.0"
	if !strings.Contains(got, want) {
		t.Errorf("go.mod lacks %q:\n%s", want, got)
	}

	if strings.Contains(got, "go-tuf/v2 =>") {
		t.Errorf("go.mod holds go-tuf, which the module no longer reaches:\n%s", got)
	}

	again, err := hold(got)
	if err != nil {
		t.Fatal(err)
	}

	if again != got {
		t.Errorf("a second run changed the go.mod:\n%s", again)
	}
}

// Versions that never settle are an error, not a loop without end.
func TestSettle_NeverSettles(t *testing.T) {
	rounds := 0

	err := settle("", func(mod string) (string, error) {
		rounds++

		return mod + "x", nil
	})
	if err == nil {
		t.Fatal("settle accepted versions that change every round")
	}

	if rounds != maxRounds {
		t.Errorf("settle held %d times, want %d", rounds, maxRounds)
	}
}

// What a round fails with is what settle returns.
func TestSettle_RoundFails(t *testing.T) {
	want := errors.New("no such module")

	err := settle("", func(string) (string, error) { return "", want })
	if !errors.Is(err, want) {
		t.Errorf("settle returned %v, want %v", err, want)
	}
}
