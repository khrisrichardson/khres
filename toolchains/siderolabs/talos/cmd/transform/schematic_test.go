// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// defaultID is the ID Image Factory gives its default schematic, which has no
// customization.
const defaultID = "376567988ad370138ad8b2698212367b8edcb69b5fd68c80be1f2ec7d603b4ba"

// The default schematic has the ID Image Factory publishes for it, whatever
// comments and layout its file has.
func TestSchematicID(t *testing.T) {
	for _, contents := range []string{
		"customization: {}\n",
		"# No system extensions.\ncustomization:\n  {}\n",
	} {
		id, err := schematicID(contents)
		if err != nil {
			t.Fatal(err)
		}

		if id != defaultID {
			t.Errorf("schematicID(%q) = %s, want %s", contents, id, defaultID)
		}
	}
}

// A system extension changes the ID.
func TestSchematicIDOfExtensions(t *testing.T) {
	id, err := schematicID("customization:\n  systemExtensions:\n" +
		"    officialExtensions:\n      - siderolabs/iscsi-tools\n")
	if err != nil {
		t.Fatal(err)
	}

	if id == defaultID || len(id) != len(defaultID) {
		t.Errorf("schematicID = %s, want an ID other than the default's", id)
	}
}

// A schematic Image Factory would refuse fails: an unknown field, or a field
// only Omni's enterprise edition accepts.
func TestSchematicIDRefuses(t *testing.T) {
	for _, contents := range []string{
		"customization: {}\nextensions: []\n",
		"owner: someone\ncustomization: {}\n",
	} {
		if _, err := schematicID(contents); err == nil {
			t.Errorf("schematicID(%q) accepted a schematic Image Factory refuses", contents)
		}
	}
}

// Every ${schematic.yaml} setter gets the ID, in place, the other setters keep
// their values, and a value no template of it sets is left alone.
func TestWithSchematic(t *testing.T) {
	const (
		old       = "0000000000000000000000000000000000000000000000000000000000000000"
		talos     = "${https://github.com/siderolabs/talos.git}"
		installer = "factory.talos.dev/metal-installer/"
		iso       = "https://factory.talos.dev/image/"
		in        = "# Built from schematic.yaml.\ninstaller:\n" +
			"  image: " + installer + old + ":v1.14.7 # kpt-set: " +
			installer + "${schematic.yaml}:" + talos + "\n" +
			`  iso: "` + iso + old + `/v1.14.7/metal-amd64.iso" # kpt-set: ` +
			iso + "${schematic.yaml}/${talos}/metal-amd64.iso\n" +
			"other: ghcr.io/example/" + old + "\n"
	)

	got, err := withSchematic(in, defaultID)
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Replace(in, "metal-installer/"+old, "metal-installer/"+defaultID, 1)

	want = strings.Replace(want, "image/"+old, "image/"+defaultID, 1)
	if got != want {
		t.Errorf("withSchematic =\n%s\nwant\n%s", got, want)
	}
}

// A value its template does not write fails rather than being rewritten.
func TestWithSchematicRefusesAMismatch(t *testing.T) {
	const in = "image: ghcr.io/other:v1 # kpt-set: " +
		"factory.talos.dev/installer/${schematic.yaml}:${t}\n"
	if _, err := withSchematic(in, defaultID); err == nil {
		t.Error("withSchematic rewrote a value its template does not write")
	}
}

// Only a line whose template derives the ID may reference an Image Factory image.
func TestDerivesSchematic(t *testing.T) {
	const ref = "factory.talos.dev/metal-installer/" + defaultID + ":v1.14.7"
	for line, want := range map[string]bool{
		"image: " + ref + " # kpt-set: factory.talos.dev/metal-installer/${schematic.yaml}:${t}": true,
		"image: " + ref + " # kpt-set: factory.talos.dev/metal-installer/" + defaultID + ":${t}": false,
		"image: " + ref: false,
	} {
		if got := derivesSchematic(line); got != want {
			t.Errorf("derivesSchematic(%q) = %v, want %v", line, got, want)
		}
	}
}

// A digest setter is written with the digest of the reference the rest of the
// value names, and nothing else on the line changes.
func TestWithDigests(t *testing.T) {
	const (
		id     = "376567988ad370138ad8b2698212367b8edcb69b5fd68c80be1f2ec7d603b4ba"
		ref    = "factory.talos.dev/metal-installer/" + id + ":v1.14.7"
		oldSum = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
		newSum = "sha256:c2ea1eb57a282dc4b147a4fca59efa43dc493f463c3f25f893aae2b56cf7aa81"
		tmpl   = " # kpt-set: factory.talos.dev/metal-installer/${schematic.yaml}:${talos}" +
			"@${schematic.yaml@digest}\n"
	)

	in := "kind: UnattendedInstallConfig\ninstaller:\n  image: " + ref + "@" + oldSum + tmpl

	var asked []string

	got, err := withDigests(in, func(r string) (string, error) {
		asked = append(asked, r)

		return newSum, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if want := strings.Replace(in, oldSum, newSum, 1); got != want {
		t.Errorf("withDigests =\n%s\nwant\n%s", got, want)
	}

	if len(asked) != 1 || asked[0] != ref {
		t.Errorf("resolved %q, want [%q]", asked, ref)
	}
}
