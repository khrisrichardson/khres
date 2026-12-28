// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/provider"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/internal/transform"
	ktransform "github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

const (
	batchDigest = "sha256:feedface"
	batchTags   = "1.0.0 1.2.0 1.10.1 latest"
	baseImage   = "gcr.io/distroless/base"
	webPath     = "web.yaml"
	envPath     = "env.yaml"
	// listFailure is the error of a lister whose registry cannot be read.
	listFailure = "UNAUTHORIZED"
)

func parseItems(t *testing.T, docs ...string) []*yaml.RNode {
	t.Helper()

	items := make([]*yaml.RNode, 0, len(docs))
	for _, d := range docs {
		node, err := yaml.Parse(d)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}

		items = append(items, node)
	}

	return items
}

// newProcessor returns the image transformer, reading tags and digests from lister.
func newProcessor(lister provider.Lister) *ktransform.Kind {
	return transform.NewKind(transform.WithLister(lister))
}

// batchLister answers with batchTags and batchDigest.
func batchLister() *fakeLister {
	return &fakeLister{tags: strings.Fields(batchTags), digest: batchDigest}
}

// failingLister fails every listing, so a test that must not reach a registry
// fails if it does.
func failingLister() *fakeLister {
	return &fakeLister{listErr: errors.New(listFailure)}
}

func deployment(name, path, image string) string {
	return `apiVersion: apps/v1
kind: Deployment
metadata:
  name: ` + name + `
  annotations:
    config.kubernetes.io/path: ` + path + `
spec:
  template:
    spec:
      containers:
      - name: app
        image: ` + image + `
`
}

// A ${image} setter comment creates a virtual transformer limited to its file,
// and the setter is rewritten to the newest tag pinned to its digest.
func TestProcessUpdatesImplicitSetter(t *testing.T) {
	lister := batchLister()

	rl := &framework.ResourceList{Items: parseItems(t,
		deployment("web", webPath,
			baseImage+":1.0.0 # kpt-set: ${"+baseImage+"?name:tag@digest}"),
		// Same image without a comment in another file: not a target.
		deployment("other", "other.yaml", baseImage+":1.0.0"),
	)}

	if err := newProcessor(lister).Process(context.Background(), rl); err != nil {
		t.Fatalf("Process: %v", err)
	}

	web := rl.Items[0].MustString()

	want := "image: " + baseImage + ":1.10.1@" + batchDigest
	if !strings.Contains(web, want) {
		t.Errorf("web.yaml:\n%s\nwant %q", web, want)
	}

	if other := rl.Items[1].MustString(); !strings.Contains(other, "base:1.0.0\n") {
		t.Errorf("other.yaml changed:\n%s", other)
	}

	if len(rl.Results) != 1 || !strings.Contains(rl.Results[0].Message, "updated to 1.10.1") {
		t.Errorf("results = %v, want one update", rl.Results)
	}
}

// moduleRevision is the commit a version pointer's annotation names.
const moduleRevision = "0123456789abcdef0123456789abcdef01234567"

// pointerDeployment is a deployment whose image pins a module by the commit the
// ?annotation/org.opencontainers.image.revision of baseImage names.
func pointerDeployment() string {
	return deployment("web", webPath, "github.com/owner/name/module@0000000 # kpt-set: "+
		"github.com/owner/name/module@${"+baseImage+"?annotation/org.opencontainers.image.revision}")
}

// A ?annotation/<key> setter writes that annotation of the winning tag's
// manifest, read once, by its pinned digest.
func TestProcessWritesAnnotation(t *testing.T) {
	lister := batchLister()
	lister.annotations = map[string]string{"org.opencontainers.image.revision": moduleRevision}

	rl := &framework.ResourceList{Items: parseItems(t, pointerDeployment())}
	if err := newProcessor(lister).Process(context.Background(), rl); err != nil {
		t.Fatalf("Process: %v", err)
	}

	want := "image: github.com/owner/name/module@" + moduleRevision
	if web := rl.Items[0].MustString(); !strings.Contains(web, want) {
		t.Errorf("web.yaml:\n%s\nwant %q", web, want)
	}

	if len(lister.annotated) != 1 || lister.annotated[0] != batchDigest {
		t.Errorf("Annotations read for %v, want once, for %s", lister.annotated, batchDigest)
	}
}

// A manifest without the annotation a setter names fails the run, rather than
// leave the setter unwritten.
func TestProcessFailsOnMissingAnnotation(t *testing.T) {
	lister := batchLister()
	lister.annotations = map[string]string{"org.opencontainers.image.source": "x"}

	rl := &framework.ResourceList{Items: parseItems(t, pointerDeployment())}

	err := newProcessor(lister).Process(context.Background(), rl)
	if err == nil || !strings.Contains(err.Error(), "carries no annotation") {
		t.Errorf("Process: err = %v, want a missing annotation", err)
	}
}

// A pointer pinned by tag@digest beside the commit its annotation names makes
// a moved pointer tag fail the run, as a moved image tag does, and a failed run
// writes nothing, so the commit is never written from a manifest the tag was
// moved to.
func TestProcessFailsOnMovedPointer(t *testing.T) {
	lister := &fakeLister{
		tags: []string{"v0.2.0"}, digest: batchDigest,
		annotations: map[string]string{"org.opencontainers.image.revision": moduleRevision},
	}

	rl := &framework.ResourceList{Items: parseItems(t, `apiVersion: v1
kind: ConfigMap
metadata:
  name: module
  annotations:
    config.kubernetes.io/path: module.yaml
data:
  pointer: v0.2.0@sha256:0ld # kpt-set: ${`+baseImage+`}
  source: github.com/owner/name/module@0000000 # kpt-set: github.com/owner/name/module@${`+
		baseImage+`?annotation/org.opencontainers.image.revision}
`)}

	err := newProcessor(lister).Process(context.Background(), rl)
	if err == nil || !strings.Contains(err.Error(), "tag v0.2.0 moved") {
		t.Errorf("Process: err = %v, want the moved tag", err)
	}
}

// A run whose setters name no annotation reads no manifest.
func TestProcessReadsNoAnnotationsUnasked(t *testing.T) {
	lister := batchLister()

	rl := &framework.ResourceList{Items: parseItems(t,
		deployment("web", webPath, baseImage+":1.0.0 # kpt-set: ${"+baseImage+"?name:tag@digest}"),
	)}
	if err := newProcessor(lister).Process(context.Background(), rl); err != nil {
		t.Fatalf("Process: %v", err)
	}

	if len(lister.annotated) != 0 {
		t.Errorf("Annotations read for %v, want none", lister.annotated)
	}
}

// A setter that names a Transformer resource is written by it, so its filter
// applies, and the setter's file is added to its targets.
func TestProcessExplicitTransformer(t *testing.T) {
	lister := batchLister()

	rl := &framework.ResourceList{Items: parseItems(t,
		`apiVersion: go-containerregistry.google.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: pause
spec:
  ociRepository:
    name: registry.k8s.io/pause
  filter:
    regexp:
      expr: ^1\.2\.\d+$
  targets:
  - name: none-such
`,
		deployment("web", webPath,
			"registry.k8s.io/pause:1.0.0 # kpt-set: ${pause:tag}"),
	)}

	if err := newProcessor(lister).Process(context.Background(), rl); err != nil {
		t.Fatalf("Process: %v", err)
	}

	if web := rl.Items[1].MustString(); !strings.Contains(web, "image: 1.2.0 #") {
		t.Errorf("web.yaml:\n%s\nwant the :tag setter set to 1.2.0", web)
	}
}

// Without transformers or image setters the resource list is left alone and
// no registry is asked.
func TestProcessNothingToDo(t *testing.T) {
	lister := failingLister()

	doc := deployment("web", webPath,
		"nginx:1.0.0 # kpt-set: ${https://github.com/nginx/nginx.git}")
	rl := &framework.ResourceList{Items: parseItems(t,
		doc,
		// A setter naming a host other than a registry is ignored.
		deployment("x", "x.yaml", "example.com/a/b:1 # kpt-set: ${example.com/a/b}"),
		// So is a resource of the right group that is not a Transformer.
		"apiVersion: go-containerregistry.google.khres.dev/v1alpha1\nkind: Other\n"+
			"metadata:\n  name: c\n",
	)}

	if err := newProcessor(lister).Process(context.Background(), rl); err != nil {
		t.Fatalf("Process: %v", err)
	}

	if rl.Items[0].MustString() != parseItems(t, doc)[0].MustString() || len(rl.Results) != 0 {
		t.Errorf("resource list changed: %v", rl.Results)
	}

	if lister.listed != 0 {
		t.Errorf("lister called %d times, want none", lister.listed)
	}
}

// An invalid Transformer gets an error result and is skipped; the batch carries on.
func TestProcessSkipsMalformedTransformer(t *testing.T) {
	lister := failingLister()

	rl := &framework.ResourceList{Items: parseItems(t,
		`apiVersion: go-containerregistry.google.khres.dev/v1alpha1
kind: Transformer
metadata:
  name: broken
spec:
  ociRepository: not-a-map
`)}

	if err := newProcessor(lister).Process(context.Background(), rl); err != nil {
		t.Fatalf("Process: %v", err)
	}

	if len(rl.Results) != 1 || rl.Results[0].Severity != framework.Error {
		t.Errorf("results = %v, want one error for the invalid Transformer", rl.Results)
	}

	if lister.listed != 0 {
		t.Errorf("lister called %d times, want none", lister.listed)
	}
}

// A failed listing fails the run, since it would leave the pin stale, and the
// setter keeps its value.
func TestProcessListFailureFails(t *testing.T) {
	lister := failingLister()

	doc := deployment("web", webPath,
		baseImage+":1.0.0 # kpt-set: ${"+baseImage+"?name:tag}")
	rl := &framework.ResourceList{Items: parseItems(t, doc)}

	err := newProcessor(lister).Process(context.Background(), rl)
	if err == nil || !strings.Contains(err.Error(), listFailure) {
		t.Fatalf("Process = %v, want the listing failure", err)
	}

	if !strings.Contains(rl.Items[0].MustString(), "base:1.0.0 #") {
		t.Errorf("setter changed:\n%s", rl.Items[0].MustString())
	}
}

// A digest the registry cannot report fails the run, and the pin is left as it is.
func TestProcessDigestFailureFails(t *testing.T) {
	lister := &fakeLister{tags: strings.Fields(batchTags)}

	doc := deployment("web", webPath,
		baseImage+":1.0.0@sha256:old # kpt-set: ${"+baseImage+"?name:tag@digest}")
	rl := &framework.ResourceList{Items: parseItems(t, doc)}

	err := newProcessor(lister).Process(context.Background(), rl)
	if err == nil || !strings.Contains(err.Error(), "no digest returned") {
		t.Fatalf("Process = %v, want the digest failure", err)
	}

	if !strings.Contains(rl.Items[0].MustString(), "base:1.0.0@sha256:old #") {
		t.Errorf("setter changed:\n%s", rl.Items[0].MustString())
	}
}

func TestCheckSetters(t *testing.T) {
	tests := []struct {
		line string
		ok   bool
	}{
		// The documented forms, on every registry the signature reads.
		{`A: x # kpt-set: ${docker.io/alpine}`, true},
		{`A: x # kpt-set: ${docker.io/alpine:tag}`, true},
		{`A: x # kpt-set: ${docker.io/alpine@digest}`, true},
		{`A: x # kpt-set: ${docker.io/alpine:tag@digest}`, true},
		{`A: x # kpt-set: ${docker.io/alpine?name}`, true},
		{`A: x # kpt-set: ${docker.io/alpine?name:tag}`, true},
		{`A: x # kpt-set: ${docker.io/alpine?name@digest}`, true},
		{`A: x # kpt-set: ${docker.io/alpine?name:tag@digest}`, true},
		{`A: x # kpt-set: ${cgr.dev/chainguard/wolfi-base}`, true},
		{`A: x # kpt-set: ${us-docker.pkg.dev/a/b/c:tag}`, true},
		{`A: x # kpt-set: ${public.ecr.aws/a/b}`, true},
		{`A: x # kpt-set: ${mirror.gcr.io/library/alpine}`, true},
		{`A: x # kpt-set: ${oci.external-secrets.io/a/b?name:tag}`, true},
		// Setters on other hosts are not this transformer's.
		{`A: x # kpt-set: ${https://github.com/docker/cli.git}`, true},
		{`A: x # kpt-set: ${example.com/a/b}`, true},
		// The forms a pin would sit inert under: each fails the run instead.
		{`A: x # kpt-set: ${https://docker.io/alpine}`, false},
		{`A: x # kpt-set: ${www.docker.io/alpine}`, false},
		{`A: x # kpt-set: ${Docker.io/alpine}`, false},
		{`A: x # kpt-set: ${docker.io}`, false},
		{`A: x # kpt-set: ${docker.io/}`, false},
		{`A: x # kpt-set: ${docker.io/alpine#tag}`, false},
		{`A: x # kpt-set: ${docker.io:5000/alpine}`, false},
	}
	for _, tt := range tests {
		node := yaml.MustParse(tt.line)
		_ = node.PipeE(yaml.SetAnnotation("config.kubernetes.io/path", envPath))

		err := newProcessor(failingLister()).CheckSetters([]*yaml.RNode{node})
		if (err == nil) != tt.ok {
			t.Errorf("%s: err = %v, want ok = %v", tt.line, err, tt.ok)
		}

		if err != nil && !strings.Contains(err.Error(), envPath) {
			t.Errorf("%s: error %q does not name the file", tt.line, err)
		}
	}
}

// An unreadable setter fails the run before any registry is asked.
func TestProcessFailsOnUnreadableSetter(t *testing.T) {
	lister := failingLister()

	rl := &framework.ResourceList{Items: parseItems(t,
		deployment("web", webPath, "alpine:1 # kpt-set: ${https://docker.io/alpine}"))}

	err := newProcessor(lister).Process(context.Background(), rl)
	if err == nil || !strings.Contains(err.Error(), webPath) {
		t.Fatalf("Process = %v, want an unreadable setter error naming %s", err, webPath)
	}

	if lister.listed != 0 {
		t.Errorf("lister called %d times, want none", lister.listed)
	}
}
