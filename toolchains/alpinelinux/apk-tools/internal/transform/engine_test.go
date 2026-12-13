// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package transform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/internal/provider"
	gv1alpha1 "github.com/khrisrichardson/khres/toolchains/git/git/api/v1alpha1"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	ktransform "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/version"
)

// fakeLister returns fixed package versions.
type fakeLister []string

func (f fakeLister) List(
	context.Context, *v1alpha1.ApkRepository,
) ([]*provider.ApkMetadata, error) {
	out := make([]*provider.ApkMetadata, 0, len(f))
	for _, v := range f {
		out = append(out, &provider.ApkMetadata{Version: v})
	}

	return out, nil
}

// noneSelectable is the error of a package none of whose versions resolves.
const noneSelectable = "no version of 0 candidates is selectable"

// gitSrc names the Git Transformer the ceiling tests read.
const gitSrc = "git-src"

// versions are real Alpine version strings, none of them SemVer.
var versions = fakeLister{opensslV111w, opensslV354, opensslV360RC1, opensslV3510}

func resolve(t *testing.T, spec *v1alpha1.TransformerSpec) string {
	t.Helper()

	spec.ApkRepository = &v1alpha1.ApkRepository{
		URL: "https://dl-cdn.alpinelinux.org/alpine?branch=v3.23&repo=main&name=openssl",
	}

	e := New(&v1alpha1.Transformer{Spec: *spec}, krm.NewIndex(nil), versions)
	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	if e.Base.Status.Resolved == nil {
		return ""
	}

	return e.Base.Status.Resolved.Value
}

// With no filter set, apk's own ordering picks the highest stable version, and
// versions that are not SemVer are not filtered out.
func TestCollectDataDefaultsToApkOrdering(t *testing.T) {
	if got := resolve(t, &v1alpha1.TransformerSpec{}); got != opensslV3510 {
		t.Errorf("resolved %q, want 3.5.10-r2", got)
	}
}

func TestCollectDataHonorsFilterRegexp(t *testing.T) {
	got := resolve(t, &v1alpha1.TransformerSpec{
		Filter: &version.Filter{RegExp: &version.RegExp{Expr: `^1\.`}},
	})
	if got != opensslV111w {
		t.Errorf("resolved %q, want 1.1.1w-r1", got)
	}
}

func TestCollectDataRejectsInvalidFilter(t *testing.T) {
	e := New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		ApkRepository: &v1alpha1.ApkRepository{URL: "https://dl-cdn.alpinelinux.org/alpine?name=x"},
		Filter:        &version.Filter{RegExp: &version.RegExp{Expr: "("}},
	}}, krm.NewIndex(nil), versions)
	if err := e.CollectData(context.Background()); err == nil {
		t.Error("CollectData accepted an invalid filter regexp")
	}
}

func metas(vs ...string) []*provider.ApkMetadata {
	out := make([]*provider.ApkMetadata, 0, len(vs))
	for _, v := range vs {
		out = append(out, &provider.ApkMetadata{Version: v})
	}

	return out
}

func vers(ms []*provider.ApkMetadata) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Version)
	}

	return out
}

func TestPickWinner(t *testing.T) {
	tests := []struct {
		name               string
		in                 []string
		winner, latestWant string
	}{
		{
			"highest stable wins",
			[]string{opensslV354, opensslV360RC1, opensslV3510},
			opensslV3510, opensslV360RC1,
		},
		{
			"release revisions order",
			[]string{gitRelease, gitV24711, "2.47.1-r2"},
			gitV24711, gitV24711,
		},
		{"letter suffix", []string{"1.1.1v-r0", opensslV111w}, opensslV111w, opensslV111w},
		{"only pre-releases", []string{"2.0_alpha1-r0", preV20Beta2}, preV20Beta2, preV20Beta2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, l, ok := pickWinner(metas(tt.in...))
			if !ok || w == nil || l == nil || w.Version != tt.winner || l.Version != tt.latestWant {
				t.Errorf("pickWinner = %v, %v; want %s, %s", w, l, tt.winner, tt.latestWant)
			}
		})
	}

	if w, l, ok := pickWinner(nil); ok || w != nil || l != nil {
		t.Errorf("pickWinner(nil) = %v, %v, %v; want no winner, no loser and false", w, l, ok)
	}
}

func TestCompareApk(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{opensslV3510, opensslV354, 1},
		{opensslV111w, "1.1.1v-r9", 1},
		{gitRelease, "2.47.1-r1", -1},
		{gitRelease, gitRelease, 0},
		// Invalid apk versions fall back to string ordering.
		{"not a version", "also not", 1},
		{"abc", "abd", -1},
	}
	for _, tt := range tests {
		if got := compareApk(tt.a, tt.b); got != tt.want {
			t.Errorf("compareApk(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestIsApkStable(t *testing.T) {
	for v, want := range map[string]bool{
		gitRelease:        true,
		opensslV111w:      true,
		opensslV360RC1:    false,
		"3.6.0_RC1-r0":    false,
		"2.0_alpha1-r0":   false,
		preV20Beta2:       false,
		"1.0_pre20240101": false,
		"1.0_p1-r0":       true,
	} {
		if got := isApkStable(v); got != want {
			t.Errorf("isApkStable(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestNewCompilesFilterRegexp(t *testing.T) {
	newEngine := func(f *version.Filter) *ktransform.ListEngine[*provider.ApkMetadata] {
		return New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{Filter: f}},
			krm.NewIndex(nil), fakeLister{gitRelease, "1"})
	}
	for _, f := range []*version.Filter{
		nil, {}, {RegExp: &version.RegExp{}}, {Equals: &version.Equals{Value: "1"}},
	} {
		e := newEngine(f)
		if e.FilterRe != nil {
			t.Errorf("New(filter %+v): FilterRe = %v, want none", f, e.FilterRe)
		}
		// No filter error is recorded: collection succeeds.
		if err := e.CollectData(context.Background()); err != nil {
			t.Errorf("New(filter %+v): CollectData: %v", f, err)
		}
	}

	e := newEngine(&version.Filter{RegExp: &version.RegExp{Expr: `^2\.`}})
	if e.FilterRe == nil || !e.FilterRe.MatchString(gitRelease) {
		t.Errorf("New: FilterRe = %v; want a compiled ^2\\.", e.FilterRe)
	}

	if err := e.CollectData(context.Background()); err != nil {
		t.Errorf("New: CollectData: %v", err)
	}
}

func TestUpstreamVersionCeiling(t *testing.T) {
	in := metas(gitV2460, gitRelease, apkRelease, "2.48.0_rc1-r0", opensslV111w)

	if got := ktransform.BelowCeiling(in, nil, upstreamVersion); len(got) != len(in) {
		t.Errorf("no ceiling kept %v, want all", vers(got))
	}

	// An apk release of the ceiling version (gitRelease) is kept; newer versions,
	// pre-releases included, are dropped. Non-SemVer versions are kept.
	got := vers(ktransform.BelowCeiling(in, semver.MustParse("2.47.1"), upstreamVersion))

	want := []string{gitV2460, gitRelease, opensslV111w}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("capped at 2.47.1 = %v, want %v", got, want)
	}
}

func TestCollectDataHonorsEqualsFilter(t *testing.T) {
	got := resolve(t, &v1alpha1.TransformerSpec{
		Filter: &version.Filter{Equals: &version.Equals{Value: opensslV354}},
	})
	if got != opensslV354 {
		t.Errorf("resolved %q, want 3.5.4-r0", got)
	}
}

func TestCollectDataRecordsCandidatesAndLatest(t *testing.T) {
	e := New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		ApkRepository: &v1alpha1.ApkRepository{URL: "https://dl-cdn.alpinelinux.org/alpine?name=x"},
	}}, krm.NewIndex(nil), versions)
	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	if len(e.Base.Status.Candidates) != len(versions) {
		t.Errorf("candidates = %v, want all of %v", vers(e.Base.Status.Candidates), versions)
	}

	if l := e.Base.Status.Latest; l == nil || l.Value != opensslV360RC1 || l.Data == nil {
		t.Errorf("latest = %+v, want 3.6.0_rc1-r0", l)
	}

	if r := e.Base.Status.Resolved; r.Data == nil || r.Data.Version != r.Value {
		t.Errorf("resolved = %+v, want its metadata attached", r)
	}
}

// A package with no versions resolves nothing, and fails: a pin left unresolved would
// look current while it goes stale.
func TestCollectDataWithNoVersionsResolvesNothing(t *testing.T) {
	e := New(&v1alpha1.Transformer{}, krm.NewIndex(nil), fakeLister{})

	err := e.CollectData(context.Background())
	if err == nil || !strings.Contains(err.Error(), noneSelectable) {
		t.Errorf("CollectData error = %v, want %q", err, noneSelectable)
	}

	if e.Base.Status.Resolved != nil || e.Base.Status.Latest != nil {
		t.Errorf("status = %+v, want nothing resolved", e.Base.Status)
	}
}

// errLister fails every listing.
type errLister struct{}

func (errLister) List(context.Context, *v1alpha1.ApkRepository) ([]*provider.ApkMetadata, error) {
	return nil, errors.New("index unavailable")
}

func TestCollectDataReportsListerError(t *testing.T) {
	tr := &v1alpha1.Transformer{}
	tr.Name = pkgGit
	e := New(tr, krm.NewIndex(nil), errLister{})

	err := e.CollectData(context.Background())
	if err == nil || !strings.Contains(err.Error(), "index unavailable") ||
		!strings.Contains(err.Error(), pkgGit+": list versions") {
		t.Errorf("CollectData error = %v, want the wrapped lister error", err)
	}
}

// The kind's engines list versions with the lister WithLister gives.
func TestKindListsWithLister(t *testing.T) {
	r := fakeApk(t)

	e, _, err := NewKind(WithLister(r)).Discovered(gitURL, krm.NewIndex(nil))
	if err != nil {
		t.Fatalf("Discovered(%q): %v", gitURL, err)
	}

	if err := e.CollectData(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := r.Listed(); !slices.Equal(got, []string{pkgGit}) {
		t.Errorf("listed %q through the lister, want git", got)
	}
}

// gitRepo creates a local Git repository with the given tags and returns its file:// URL.
// Git ceilings are resolved through go-git, which reads file:// remotes without a network.
func gitRepo(t *testing.T, tags ...string) string {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not found; go-git's file:// transport runs git-upload-pack")
	}
	// Keep git, and the Git auth lookup, away from the user's config, agent and keys.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("SSH_AUTH_SOCK", "")
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.invalid")

	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		//nolint:gosec // test helper: runs the git binary on a temporary repository
		cmd := exec.CommandContext(context.Background(), "git", args...)

		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q")
	run("commit", "-q", "--allow-empty", "-m", "init")

	for _, tag := range tags {
		run("tag", tag)
	}

	return "file://" + filepath.ToSlash(dir)
}

// ceilingEngine returns an engine with the given gitRef over items.
func ceilingEngine(
	gitRef string, items ...*yaml.RNode,
) *ktransform.ListEngine[*provider.ApkMetadata] {
	return New(&v1alpha1.Transformer{Spec: v1alpha1.TransformerSpec{
		ApkRepository: &v1alpha1.ApkRepository{URL: gitURL},
		GitRef:        gitRef,
	}}, krm.NewIndex(items), fakeLister{gitV2460, gitRelease, "2.48.0-r0"})
}

func TestGitCeilingFromVirtualTransformer(t *testing.T) {
	// The gitRef is not in the index, so it is used as the repository URL.
	e := ceilingEngine(gitRepo(t, "v2.46.0", "v2.47.1"))
	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	if got := e.Base.Status.Resolved.Value; got != gitRelease {
		t.Errorf("resolved %q, want 2.47.1-r0 under the v2.47.1 ceiling", got)
	}
}

func TestGitCeilingFromIndexedTransformer(t *testing.T) {
	url := gitRepo(t, "v2.46.0", "v2.47.1", "release-x")
	git := parse(t, `apiVersion: `+gv1alpha1.Group+`/v1alpha1
kind: Transformer
metadata:
  name: `+gitSrc+`
spec:
  gitRepository:
    url: `+url+`
  policy:
    semver:
      constraints: "<2.47.0"
`)

	e := ceilingEngine(gitSrc, git)
	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	if got := e.Base.Status.Resolved.Value; got != gitV2460 {
		t.Errorf("resolved %q, want 2.46.0-r0 under the v2.46.0 ceiling", got)
	}
}

// A gitRef whose Git Transformer resolves to a version that is not SemVer fails:
// there is nothing to cap at, and dropping the cap would let the pin move past it.
func TestGitCeilingFailsWhenNotSemVer(t *testing.T) {
	url := gitRepo(t, "release-a", "release-b")
	git := parse(t, `apiVersion: `+gv1alpha1.Group+`/v1alpha1
kind: Transformer
metadata:
  name: `+gitSrc+`
spec:
  gitRepository:
    url: `+url+`
  filter:
    regexp:
      expr: "^release-"
  policy:
    alphabetical: {}
`)

	e := ceilingEngine(gitSrc, git)
	if err := e.CollectData(context.Background()); err == nil {
		t.Error("CollectData succeeded under a non-SemVer gitRef, want a failure")
	}
}

// A gitRef that resolves to nothing, or cannot be read, fails rather than leaving
// the package uncapped.
func TestGitCeilingFailsWhenUnresolvable(t *testing.T) {
	if err := ceilingEngine(gitRepo(t)).CollectData(context.Background()); err == nil {
		t.Error("CollectData succeeded under a gitRef with no tags, want a failure")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := ceilingEngine("file:///nonexistent").CollectData(ctx); err == nil {
		t.Error("CollectData succeeded under an unreadable gitRef, want a failure")
	}
}

// Without a gitRef there is no ceiling.
func TestGitCeilingNeedsRef(t *testing.T) {
	e := ceilingEngine("")
	if err := e.CollectData(context.Background()); err != nil {
		t.Fatalf("CollectData: %v", err)
	}

	if got := e.Base.Status.Resolved.Value; got != "2.48.0-r0" {
		t.Errorf("resolved %q, want 2.48.0-r0 with no ceiling", got)
	}
}
