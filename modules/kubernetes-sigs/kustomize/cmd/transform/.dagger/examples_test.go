// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// digest stands in for the digest a function's source builds.
var digest = "sha256:" + strings.Repeat("1", 64)

// exampleYAML is a pin transformer's example package, its image pinned by an
// older digest.
const exampleYAML = `# A comment.
apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: https://github.com/siderolabs/talos.git
  annotations:
    config.kubernetes.io/function: |
      container:
        image: ghcr.io/org/khres-git-git@sha256:` +
	"0000000000000000000000000000000000000000000000000000000000000000" + `
        network: true
spec:
  paths:
  - data.version
`

// The image is pinned to the digest in place, and nothing else changes.
func TestWithDigest(t *testing.T) {
	got, err := withDigest(exampleYAML, "git.git.khres.dev", digest)
	if err != nil {
		t.Fatal(err)
	}

	want := strings.Replace(exampleYAML, "sha256:"+strings.Repeat("0", 64), digest, 1)
	if got != want {
		t.Errorf("withDigest =\n%s\nwant\n%s", got, want)
	}

	tagged := strings.Replace(exampleYAML, "@sha256:"+strings.Repeat("0", 64), ":v1", 1)
	if got, err = withDigest(tagged, "git.git.khres.dev", digest); err != nil || got != want {
		t.Errorf("withDigest of a tagged image =\n%s, %v\nwant\n%s", got, err, want)
	}

	if _, err := withDigest(exampleYAML, "cli.cli.khres.dev", digest); err == nil {
		t.Error("withDigest pinned the image of another function's resource")
	}
}
