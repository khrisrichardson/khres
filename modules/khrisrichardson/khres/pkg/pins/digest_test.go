// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package pins_test

import (
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

func TestSplitDigest(t *testing.T) {
	const tag = "v1.2.3"

	var (
		sha1   = strings.Repeat("a", 40)
		sha256 = strings.Repeat("b", 64)
	)
	for value, want := range map[string][2]string{
		tag + "@sha1:" + sha1:     {tag, "sha1:" + sha1},
		tag + "@sha256:" + sha256: {tag, "sha256:" + sha256},
	} {
		gotTag, digest, err := pins.SplitDigest(value)
		if err != nil || gotTag != want[0] || digest != want[1] {
			t.Errorf("SplitDigest(%q) = %q, %q, %v; want %q, %q",
				value, gotTag, digest, err, want[0], want[1])
		}
	}

	for _, value := range []string{
		tag,
		"@sha1:" + sha1,
		tag + "@" + sha1,
		tag + "@md5:" + sha1,
		tag + "@sha1:" + sha256,
		tag + "@sha256:" + sha1,
		tag + "@sha1:" + strings.ToUpper(sha1),
		tag + "@sha1:" + strings.Repeat("g", 40),
	} {
		if gotTag, digest, err := pins.SplitDigest(value); err == nil {
			t.Errorf("SplitDigest(%q) = %q, %q; want an error", value, gotTag, digest)
		}
	}
}
