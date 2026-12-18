// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

// gitGit is the name of a git pin transformer, its module's path.
const gitGit = "example.com/tools/git/git"

// A function configured by a resource of one of the workspace's config APIs
// runs from its source, as an executable; one configured by any other, and
// every other field, stay as written.
func TestFromSource(t *testing.T) {
	git := &KrmFunction{
		Name: gitGit, Group: "git.git.khres.dev",
		Paths: FnPaths{ExecPath: "/usr/local/bin/git-git"},
	}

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

func TestImageName(t *testing.T) {
	git := &KrmFunction{Name: gitGit}

	for _, c := range []struct{ within, prefix, want string }{
		{"example.com/tools", "tools-", "tools-git-git"},
		{"example.com/tools/", "", "example.com-tools-git-git"},
		{"example.com/other", "", "example.com-tools-git-git"},
		{"", "x-", "x-example.com-tools-git-git"},
	} {
		if got := git.ImageName(c.within, c.prefix); got != c.want {
			t.Errorf("ImageName(%q, %q) = %q, want %q", c.within, c.prefix, got, c.want)
		}
	}
}
