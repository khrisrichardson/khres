// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
)

const (
	archiveHost = "cli.example.com"
	archiveAt   = "https://" + archiveHost + "/latest/cli.zip"
	archivePurl = "pkg:generic/cli.zip?download_url="
)

// archivesOf returns lookups of the archive at archiveAt, which its host serves at
// every version but missing, and lists another checksum for at doubted. rejects and
// unchecked are what asking the rule for it returns, and down says the host is.
func archivesOf(t *testing.T, rejects string, unchecked error, down bool) *Lookups {
	t.Helper()

	ask := lookups("")
	ask.Archives = map[string]ReadArchive{archiveHost: func(
		_ context.Context, address, version string,
	) (Sums, bool, error) {
		sums := Sums{Digest: "sha256:" + imageNew, Listed: []Listed{{"SHA256SUMS", "sha256:" + imageNew}}}

		switch {
		case address != archiveAt:
			t.Errorf("the host was asked for %q, want %q", address, archiveAt)
		case down:
			return Sums{}, false, errDown
		case version == missing:
			return Sums{}, false, nil
		case version == doubted:
			sums.Listed[0].Digest = "sha256:" + imageOld
		}

		return sums, true, nil
	}}
	ask.RejectsArchive = func(_ context.Context, address string) (string, error) {
		if address != archiveAt {
			return "", errors.New("asked of another archive")
		}

		return rejects, unchecked
	}

	return ask
}

// An archive outside GitHub moves to the digest of its bytes, which the report may
// leave out, when its host is one that a package registers how to read. One that
// must not move is refused by its rule or, when that is not known, not judged.
func TestRunArchives(t *testing.T) {
	at := func(address, tag, hex string) string {
		return "CLI: " + tag + "@sha256:" + hex + " # pin: " + archivePurl + address +
			" # kpt-set: ${" + address + "}\n"
	}

	for title, tt := range map[string]struct {
		address    string
		offered    offer
		rejects    string
		unchecked  error
		down       bool
		rule, says string
	}{
		"newer":              {offered: offer{newer, "sha256:" + imageNew}},
		"no digest reported": {offered: offer{newer, ""}},
		"another digest reported": {
			offered: offer{newer, imageOld}, rule: RuleDigest, says: imageNew,
		},
		"another checksum listed": {
			offered: offer{doubted, ""}, rule: RuleChecksum, says: "SHA256SUMS lists sha256:" + imageOld,
		},
		"no such version": {offered: offer{missing, ""}, rule: RuleMissing, says: missing},
		"a replaced file": {offered: offer{first, imageNew}, rule: RuleMoved, says: byHand},
		"an older version": {
			offered: offer{older, imageNew}, rule: RuleDowngrade, says: older,
		},
		"rejected": {
			offered: offer{newer, ""}, rejects: whyUnsigned, rule: RuleSignature, says: whyUnsigned,
		},
		"a rule that can't be read": {
			offered: offer{newer, ""}, unchecked: errNoLog, says: errNoLog.Error(),
		},
		"a host down": {offered: offer{newer, ""}, down: true, says: errDown.Error()},
		"a host nothing reads": {
			address: "https://other.example.com/latest/cli.zip", offered: offer{newer, ""},
			says: "pkg:generic pins",
		},
	} {
		t.Run(title, func(t *testing.T) {
			address := cmp.Or(tt.address, archiveAt)

			got, err := Run(t.Context(), tree.Files{goodFile: at(address, first, imageOld)},
				reportOf(dep(t, archivePurl+address, first, "sha256:"+imageOld, tt.offered)),
				archivesOf(t, tt.rejects, tt.unchecked, tt.down))
			if err != nil {
				t.Fatal(err)
			}

			want := map[string]string{}
			if tt.says == "" {
				want[goodFile] = at(address, newer, imageNew)
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %v; want %v", got.Written, want)
			}

			ended(t, got, tt.says == "", tt.rule, tt.says)
		})
	}
}
