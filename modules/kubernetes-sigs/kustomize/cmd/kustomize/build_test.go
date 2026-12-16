// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

const (
	// gitGit is the git/git pin transformer, and gitGitImage its image's name.
	gitGit      = "git/git"
	gitGitImage = "khres-git-git"
)

// A function from one of the workspace's images runs from its source, as an
// executable; one from any other image, and every other field, stay as written.
func TestFromSource(t *testing.T) {
	git := &KrmFunction{Name: gitGit, Paths: FnPaths{ExecPath: "/usr/local/bin/git-git"}}

	const config = `# A comment.
apiVersion: git.git.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: talos
  annotations:
    config.kubernetes.io/function: |
      container:
        image: ttl.sh/khres-git-git@` + vexDigest + `
        network: true
spec:
  paths:
  - data.version
---
apiVersion: example.com/v1
kind: Other
metadata:
  annotations:
    config.kubernetes.io/function: |
      container:
        image: ghcr.io/else/fn:v1
`

	got, used, err := fromSource(config, []*KrmFunction{git})
	if err != nil {
		t.Fatal(err)
	}

	if len(used) != 1 || used[0] != git {
		t.Errorf("fromSource used %v, want %s", used, gitGit)
	}

	for _, want := range []string{
		"config.kubernetes.io/function: |\n      exec:\n        path: /usr/local/bin/git-git\n",
		"image: ghcr.io/else/fn:v1",
		"- data.version",
		"# A comment.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("fromSource =\n%s\nwant it to hold %q", got, want)
		}
	}

	if strings.Contains(got, "ttl.sh") {
		t.Errorf("fromSource kept the image:\n%s", got)
	}

	const plain = "apiVersion: v1\nkind: ConfigMap\n"

	got, used, err = fromSource(plain, []*KrmFunction{git})
	if err != nil || got != plain || used != nil {
		t.Errorf("fromSource changed a configuration with no function: %q, %v, %v", got, used, err)
	}
}

func TestRepositoryName(t *testing.T) {
	for image, want := range map[string]string{
		"ttl.sh/" + gitGitImage + "@" + vexDigest:            gitGitImage,
		"ghcr.io/org/" + gitGitImage + ":v1":                 gitGitImage,
		"localhost:5000/" + gitGitImage + ":v1@" + vexDigest: gitGitImage,
		gitGitImage:              gitGitImage,
		"not an image reference": "",
	} {
		if got := repositoryName(image); got != want {
			t.Errorf("repositoryName(%q) = %q, want %q", image, got, want)
		}
	}
}
