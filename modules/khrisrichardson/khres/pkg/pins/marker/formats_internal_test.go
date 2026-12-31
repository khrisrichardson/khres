// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package marker

import "testing"

// One image is the same pin in every kind of file, and moves to the same version there.
func TestEveryFormat(t *testing.T) {
	const (
		repository = "ghcr.io/o/x"
		purl       = "pkg:oci/x?repository_url=" + repository
		value      = repository + ":" + v1 + "@sha256:" + sha256Hex
		mark       = "# pin: " + purl + "\n"
	)

	for file, contents := range map[string]string{
		yamlFile:   "a: " + value + " " + mark,
		goFile:     "package a\n\nconst a = \"" + value + "\" // pin: " + purl + "\n",
		tomlFile:   "a = \"" + value + "\" " + mark,
		shellFile:  "a=" + value + " " + mark,
		dockerfile: mark + "FROM " + value + "\n",
		hclFile:    "a = \"" + value + "\" " + mark,
		unitFile:   "[Container]\n" + mark + "Image=" + value + "\n",
	} {
		if !Reads(file) {
			t.Errorf("Reads(%s) = false", file)
		}

		pins, err := Read(file, contents)
		if err != nil || len(pins) != 1 {
			t.Errorf("Read(%s) = %+v, %v; want one pin", file, pins, err)

			continue
		}

		moved := move(t, file, contents, pins[0].Line, "v2", newSha256)

		written, err := Write(file, contents, []Pin{moved})
		if err != nil {
			t.Errorf("Write(%s): %v", file, err)
		}

		again, err := Read(file, written)
		if err != nil || len(again) != 1 {
			t.Errorf("Read(%s) of what was written = %+v, %v; want one pin", file, again, err)

			continue
		}

		for _, got := range []Pin{pins[0], again[0]} {
			got.File, got.Line, got.Symbol = "", 0, ""

			want := Pin{
				Written: purl, Purl: pins[0].Purl, Version: v1, Algorithm: sha256, Digest: sha256Hex,
			}
			if got.Version != v1 {
				want.Version, want.Digest = "v2", newSha256
			}

			if got != want {
				t.Errorf("%s holds %+v; want %+v", file, got, want)
			}
		}
	}
}
