// SPDX-License-Identifier: MPL-2.0

// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// The references and patterns here are those of the pinned Talos release's
// internal/pkg/containers/image/imageref/imageref_test.go.

package policy

import (
	"strings"
	"testing"
)

// refused stands for the form of a reference Talos refuses.
const refused = "refused"

// references are image references, each with what Talos matches of it.
const references = `
registry.k8s.io/pause:3.9 = registry.k8s.io/pause
REGISTRY.K8S.IO/pause:3.9 = registry.k8s.io/pause
Registry.K8s.IO:5000/pause:3.9 = registry.k8s.io:5000/pause
registry.k8s.io:443/pause:3.9 = registry.k8s.io/pause
registry.k8s.io:0443/pause:3.9 = registry.k8s.io/pause
REGISTRY.K8S.IO:00000443/pause@DIGEST = registry.k8s.io/pause
registry.k8s.io:05000/pause:3.9 = registry.k8s.io:5000/pause
registry.k8s.io:4430/pause:3.9 = registry.k8s.io:4430/pause
localhost:443/foo = localhost/foo
[::1]:443/foo = [::1]/foo
[::1]/foo = [::1]/foo
[FE80::1]:05000/foo = [fe80::1]:5000/foo
registry:443/foo = registry:443/foo
Registry:0443/foo = registry:443/foo
registry-1.docker.io:443/library/alpine:3.19 = docker.io/library/alpine
INDEX.DOCKER.IO:0443/alpine = docker.io/library/alpine
docker.io:443/alpine:3.19 = docker.io/library/alpine
registry.hub.docker.com/library/alpine:3.19 = docker.io/library/alpine
index.docker.io:5000/library/alpine:3.19 = index.docker.io:5000/library/alpine
docker.io/library/alpine:3.19 = docker.io/library/alpine
index.docker.io/library/alpine:3.19 = docker.io/library/alpine
INDEX.DOCKER.IO/library/alpine:3.19 = docker.io/library/alpine
registry-1.docker.io/library/alpine:3.19 = docker.io/library/alpine
Registry-1.Docker.IO/alpine = docker.io/library/alpine
INDEX.DOCKER.IO/alpine = docker.io/library/alpine
DOCKER.IO/alpine:3.19 = docker.io/library/alpine
alpine = docker.io/library/alpine
localhost = docker.io/library/localhost
siderolabs/kubelet:v1.34.1 = docker.io/siderolabs/kubelet
GHCR.IO/siderolabs/kubelet@DIGEST = ghcr.io/siderolabs/kubelet
GHCR.IO/siderolabs/kubelet:v1.34.1@DIGEST = ghcr.io/siderolabs/kubelet
LOCALHOST:5000/foo = localhost:5000/foo
registry.k8s.io/Pause:3.9 = refused
Foo/bar = refused
LOCALHOST/foo = localhost/foo
`

// patterns are rules' patterns, each with the form Talos matches it in.
const patterns = `
registry.k8s.io/* = registry.k8s.io/*
REGISTRY.K8S.IO/* = registry.k8s.io/*
docker.io/library/nginx = docker.io/library/nginx
index.docker.io/library/alpine* = docker.io/library/alpine*
Index.Docker.IO/library/alpine* = docker.io/library/alpine*
* = *
*.docker.io/library/* = *.docker.io/library/*
*.Example.COM/Team/* = *.example.com/team/*
registry.k8s.io:443/* = registry.k8s.io/*
REGISTRY.K8S.IO:0443/* = registry.k8s.io/*
registry.k8s.io:443 = registry.k8s.io
*.example.com:443/* = *.example.com/*
*.example.com:0443/team/* = *.example.com/team/*
*.example.com:05000/* = *.example.com:5000/*
*:443/* = */*
registry.k8s.io:44* = registry.k8s.io:44*
registry.k8s.io:*/pause = registry.k8s.io:*/pause
registry-1.docker.io:443/library/* = docker.io/library/*
registry.hub.docker.com/library/* = docker.io/library/*
registry:0443/* = registry:443/*
[::1]:443/* = [::1]/*
*/library/* = */library/*
docker.io* = docker.io*
nginx* = nginx*
index.docker.io* = docker.io*
registry-1.docker.io/library/alpine* = docker.io/library/alpine*
REGISTRY-1.DOCKER.IO* = docker.io*
INDEX.DOCKER.I* = index.docker.i*
REGISTRY.K8S.IO = registry.k8s.io
localhost:5000/* = localhost:5000/*
`

// pairs returns the two sides of each line of table.
func pairs(t *testing.T, table string) [][2]string {
	t.Helper()

	var out [][2]string

	for line := range strings.Lines(strings.TrimSpace(table)) {
		in, want, ok := strings.Cut(strings.TrimSpace(line), " = ")
		if !ok {
			t.Fatalf("%q is no pair", line)
		}

		out = append(out, [2]string{in, want})
	}

	return out
}

// A reference is matched as Talos matches it, and refused when Talos refuses it.
func TestRepositoryAsTalos(t *testing.T) {
	for _, p := range pairs(t, references) {
		image, want := strings.Replace(p[0], "@DIGEST", sum, 1), p[1]
		if err := WellFormed(image); (err != nil) != (want == refused) {
			t.Errorf("WellFormed(%q) = %v; Talos matches it as %q", image, err, want)
		}

		if got := Repository(image); want != refused && got != want {
			t.Errorf("Repository(%q) = %q, want %q", image, got, want)
		}
	}

	if WellFormed("") == nil {
		t.Error("WellFormed took an empty reference")
	}
}

// A pattern is matched as Talos matches it. Those added here are of a port that is all
// zeros, of a colon with no port, of a port with a nine, and of what is no port for a letter
// or a glob in it, whose zeros stay.
func TestNormalizePattern(t *testing.T) {
	const added = `registry:00/* = registry:0/*
registry:/* = registry:/*
registry:09/* = registry:9/*
registry:0x/* = registry:0x/*
registry.k8s.io:04* = registry.k8s.io:04*`

	for _, p := range pairs(t, patterns+added) {
		got := normalizePattern(p[0])
		if got != p[1] {
			t.Errorf("normalizePattern(%q) = %q, want %q", p[0], got, p[1])
		}

		if again := normalizePattern(got); again != got {
			t.Errorf("normalizePattern(%q) = %q; want no change", got, again)
		}
	}
}

// A release's repository is matched whatever the case it is written in.
func TestMatchReleaseRepositoryCase(t *testing.T) {
	const repo = "github.com/DavidAnson/markdownlint-cli2"
	if _, ok := Match([]Rule{{Image: repo}}, repo); !ok {
		t.Errorf("the rule %q does not govern itself", repo)
	}
}
