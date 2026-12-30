// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/validate/internal/dagger"
	"dagger/validate/internal/dagger/clients/cosign"
	"dagger/validate/registry"
	"dagger/validate/release/tags"
)

const (
	// releaseTagsCheck is what PlantedReleases controls, by DAG link.
	releaseTagsCheck = "dag://#Validate.releaseTags"

	// plantedSource is the repository the planted releases are of, and plantedRelease the
	// release that each planted image is of.
	plantedSource, plantedRelease = "https://github.com/example/planted", "v1.0.0"
	// signerKey and otherKey are the directories of the key that must sign the planted
	// provenance and of another, and keyName the name of each in cosign's files.
	signerKey, otherKey, keyName = "/signer", "/other", "cosign"
	// plantedSigning is a signing config that names no service.
	plantedSigning = "/signing-config.json"
	// plantedTree is the name Git gives the tree of the planted source: one file, planted,
	// that holds its name and a newline.
	plantedTree = "449a5cb43ce43d0788b3ccd2d9cff7faf6681af6"
)

// PlantedReleases fails when ReleaseTags misses a planted problem in a release.
//
// It fails too when ReleaseTags reports releases with none, or passes ones it cannot judge.
//
// It plants a Git repository's tags, a registry of images, which last as long as the check,
// and a release's files, and signs what is said of them with keys made for it. So nothing
// leaves the engine, and it says nothing of what only a real release has: that cosign tells
// the signature of one workflow, or branch, from another's.
//
// Its receipt examines ReleaseTags, by its DAG link, and finds each control that did not
// end as it must.
// +check
func (*Validate) PlantedReleases(ctx context.Context) (err error) {
	version, versionErr := module.Version(ctx)

	host, err := registry.Host()
	if err != nil {
		return err
	}

	images, err := registry.Serve(ctx, host)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, images.Close()) }()

	// It answers that it is a registry, and refuses anything else.
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/" {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer refusing.Close()

	controls, plantErr := releaseTagsControls(
		ctx, images.Address, strings.TrimPrefix(refusing.URL, "http://"))

	return control.Check(ctx, "validate planted-releases", version,
		errors.Join(versionErr, plantErr), controls...)
}

// plantedReleases is a repository with one release in which nothing is wrong, to plant a
// problem in.
type plantedReleases struct {
	releases

	// commits are what the repository's tags name.
	commits map[string]string
	// files are what the release carries, by name, and statement what GitHub signed of it.
	files     map[string]*dagger.File
	statement string
}

// releaseTagsControls plants images in the registry at address and returns the controls of
// ReleaseTags on them, and on the registry at refusing, which refuses to say what it has.
func releaseTagsControls(
	ctx context.Context, address, refusing string,
) ([]control.Control, error) {
	built, another := strings.Repeat("a", 40), strings.Repeat("b", 40) //nolint:mnd // of a commit

	signed, fork, stranger, unsigned :=
		address+"/signed", address+"/fork", address+"/stranger", address+"/unsigned"
	absent := address + "/absent"
	tool := withKeys(cosign.New().Ctr())

	group, planting := errgroup.WithContext(ctx)
	plant := func(image, source, dir string) {
		group.Go(func() error { return plantImage(planting, tool, image, source, built, dir) })
	}

	plant(signed, plantedSource, signerKey)
	plant(fork, plantedSource+"-fork", signerKey)
	plant(stranger, plantedSource, otherKey)
	plant(unsigned, "", "")

	const archived = archiveStem + plantedRelease + archiveSuffix

	source := tool.WithNewFile("/w/"+archiveStem+plantedRelease+"/planted", "planted\n").
		WithExec([]string{"tar", "-C", "/w", "-czf", "/source", archiveStem + plantedRelease}).
		File("/source")

	digest, err := sha256Of(ctx, source)
	if err != nil {
		return nil, errors.Join(err, group.Wait())
	}

	// provenance returns that of the archive called name, built from commit of from.
	provenance := func(name, from, commit, dir string) *dagger.File {
		return signStatement(tool, dir, map[string]any{
			"subject":       []any{subject("name", name, "sha256", digest)},
			"predicateType": "https://slsa.dev/provenance/v1", "predicate": provenanceOf(from, commit),
		})
	}
	// states returns what GitHub signs of the release made from commit.
	states := func(commit, dir string) *dagger.File {
		return signStatement(tool, dir, map[string]any{
			"subject": []any{subject("uri", "pkg:github/"+
				strings.TrimPrefix(plantedSource, github)+"@"+plantedRelease, "sha1", commit)},
			"predicateType": statementType, "predicate": map[string]string{},
		})
	}

	stated, strange := "", ""

	group.Go(func() (err error) {
		stated, err = states(built, signerKey).Contents(planting)

		return err
	})
	group.Go(func() (err error) {
		strange, err = states(built, otherKey).Contents(planting)

		return err
	})

	if err := group.Wait(); err != nil {
		return nil, fmt.Errorf("plant a release: %w", declaration.Explain(err))
	}

	ours := provenance(archived, plantedSource, built, signerKey)

	// on returns a run of ReleaseTags on a repository with one release, after change.
	on := func(change func(p *plantedReleases)) func(context.Context) error {
		return func(ctx context.Context) error {
			p := &plantedReleases{
				source: plantedSource, since: plantedRelease, archived: plantedRelease,
				cosign: tool, github: tool,
				built:     func(context.Context) ([]string, error) { return []string{signed}, nil },
				listed:    publishes(signed),
				tree:      func(context.Context, string) (string, error) { return plantedTree, nil },
				publisher: verifiedBy(signerKey), archiver: verifiedBy(signerKey),
				githubSigner: verifiedBy(signerKey), anyone: verifiedBy(otherKey),

				commits: map[string]string{plantedRelease: built},
				files: map[string]*dagger.File{
					archived: source, archived + bundleSuffix: ours, "tool" + imageSuffix: ours,
				},
				statement: stated,

				// The planted images were signed just now, and a release takes less than this.
				now: time.Now().AddDate(0, 0, 1),
			}
			change(p)

			return p.run(ctx)
		}
	}
	// imaged returns a run on a release that published the one image.
	imaged := func(image string) func(context.Context) error {
		return on(func(p *plantedReleases) {
			p.built = func(context.Context) ([]string, error) { return []string{image}, nil }
			p.listed = publishes(image)
		})
	}
	// bundled returns a run on a release whose archive has bundle as its provenance.
	bundled := func(bundle *dagger.File) func(context.Context) error {
		return on(func(p *plantedReleases) { p.files[archived+bundleSuffix] = bundle })
	}

	const later, unreadable = "v1.1.0", "the planted release can't be read"

	ref := tags.Ref(plantedRelease)
	ends := func(
		want outcome.Outcome, input, at, says string, run func(context.Context) error,
	) control.Control {
		return control.Control{
			Check: releaseTagsCheck, //nolint:daggercontrol // ReleaseTags runs at night, as no check
			Input: input, Want: want, At: at, Says: says, Run: run,
		}
	}

	return []control.Control{
		ends(outcome.Clean, "a release with all of it signed", ref, "", on(func(*plantedReleases) {})),
		ends(outcome.Clean, "a release that published no image", ref, "", on(func(p *plantedReleases) {
			p.built = func(context.Context) ([]string, error) { return nil, nil }
			delete(p.files, "tool"+imageSuffix)
		})),
		ends(outcome.Clean, "a release older than the first with an archive", ref, "",
			on(func(p *plantedReleases) {
				p.archived = later
				delete(p.files, archived)
			})),

		ends(outcome.Findings, "a tag moved to another commit", ref, tags.RuleMoved,
			on(func(p *plantedReleases) { p.commits[plantedRelease] = another })),
		ends(outcome.Findings, "a tag moved from what GitHub signed", ref, tags.RuleNoStatement,
			on(func(p *plantedReleases) { p.commits[plantedRelease] = another })),
		ends(outcome.Findings, "a release whose tag was deleted", ref, tags.RuleMissing,
			on(func(p *plantedReleases) { p.commits = map[string]string{} })),
		ends(outcome.Findings, "images whose release and tag were deleted", ref, tags.RuleMissing,
			on(func(p *plantedReleases) { p.commits, p.files = map[string]string{}, nil })),
		ends(outcome.Findings, "a tag that no release has", tags.Ref(later), tags.RuleNoRelease,
			on(func(p *plantedReleases) { p.commits[later] = another })),

		ends(outcome.Findings, "a release without its archive", ref, tags.RuleNoArchive,
			on(func(p *plantedReleases) { delete(p.files, archived) })),
		ends(outcome.Findings, "an archive without its provenance", ref, tags.RuleNoProvenance,
			on(func(p *plantedReleases) { delete(p.files, archived+bundleSuffix) })),
		ends(outcome.Findings, "another version's archive", ref, tags.RuleOther,
			bundled(provenance(archiveStem+later+archiveSuffix, plantedSource, built, signerKey))),
		ends(outcome.Findings, "an archive that somebody else signed", ref, tags.RuleSigner,
			bundled(provenance(archived, plantedSource, built, otherKey))),
		ends(outcome.Findings, "an archive of another repository", ref, tags.RuleSource,
			bundled(provenance(archived, plantedSource+"-fork", built, signerKey))),
		ends(outcome.Findings, "an archive of another commit", ref, tags.RuleMoved,
			bundled(provenance(archived, plantedSource, another, signerKey))),
		ends(outcome.Findings, "an archive whose files are not the commit's", ref, tags.RuleContent,
			on(func(p *plantedReleases) {
				p.tree = func(context.Context, string) (string, error) { return another, nil }
			})),

		ends(outcome.Findings, "a published image that the registry lost", ref,
			tags.RuleImageMissing,
			on(func(p *plantedReleases) { p.listed = publishes(signed, absent) })),
		ends(outcome.Findings, "a release whose every image the registry lost", ref,
			tags.RuleImageMissing, imaged(absent)),
		ends(outcome.Findings, "an image with no provenance", ref, tags.RuleNoProvenance,
			imaged(unsigned)),
		ends(outcome.Findings, "provenance that somebody else signed", ref, tags.RuleSigner,
			imaged(stranger)),
		ends(outcome.Findings, "provenance of another repository", ref, tags.RuleSource,
			imaged(fork)),

		ends(outcome.CouldNotRun, "a statement of GitHub's that doesn't verify", "",
			"verify GitHub's statement", on(func(p *plantedReleases) { p.statement = strange })),
		ends(outcome.CouldNotRun, "a statement of GitHub's that can't be read", "",
			"GitHub's statement of", on(func(p *plantedReleases) { p.statement = "{}" })),
		ends(outcome.CouldNotRun, "an archive's provenance that can't be read", "",
			"read a Sigstore bundle", bundled(source)),
		ends(outcome.CouldNotRun, "a release whose images can't be read", "", unreadable,
			on(func(p *plantedReleases) {
				p.listed = func(context.Context, string) ([]string, error) {
					return nil, errors.New(unreadable)
				}
			})),
		ends(outcome.CouldNotRun, "a registry that refuses to say what it has", "",
			tags.ErrRefused.Error(), imaged(refusing+"/tool")),
		ends(outcome.CouldNotRun, "images whose release is still being made", "",
			errUnderway.Error(), on(func(p *plantedReleases) {
				p.commits, p.files, p.now = map[string]string{}, nil, time.Now()
			})),
		ends(outcome.CouldNotRun, "a repository with no release", "", errNoReleases.Error(),
			on(func(p *plantedReleases) { p.since = later })),
		ends(outcome.CouldNotRun, "a repository that is not there", "", "list the tags of",
			on(func(p *plantedReleases) { p.remote = "http://" + address + "/no-repository" })),
	}, nil
}

// publishes returns what a release that published images says: each by its digest.
func publishes(images ...string) func(context.Context, string) ([]string, error) {
	return func(context.Context, string) ([]string, error) {
		listed := make([]string, len(images))
		for i, image := range images {
			listed[i] = image + "@sha256:0"
		}

		return listed, nil
	}
}

// run compares p, whose tags it serves unless its remote is elsewhere. A nil files is of a
// release that was deleted.
func (p *plantedReleases) run(ctx context.Context) error {
	if p.remote == "" {
		git := httptest.NewServer(tags.Remote(p.commits))
		defer git.Close()

		p.remote = git.URL
	}

	p.made = func(ctx context.Context) (map[string]map[string]string, error) {
		if p.files == nil {
			return map[string]map[string]string{}, nil
		}

		digests := map[string]string{}

		for name, file := range p.files {
			digest, err := sha256Of(ctx, file)
			if err != nil {
				return nil, err
			}

			digests[name] = "sha256:" + digest
		}

		return map[string]map[string]string{plantedRelease: digests}, nil
	}
	p.statements = func(context.Context, string) ([]string, error) {
		return []string{p.statement}, nil
	}
	p.file = func(_, name, _ string) *dagger.File { return p.files[name] }

	_, err := p.compare(ctx)

	return err
}

// sha256Of returns the sha256 digest of what file holds, in hex.
func sha256Of(ctx context.Context, file *dagger.File) (string, error) {
	const at = "/file"

	printed, err := cosign.New().Ctr().WithMountedFile(at, file).
		WithExec([]string{"sha256sum", at}).Stdout(ctx)
	if err != nil {
		return "", fmt.Errorf("read a planted file's digest: %w", declaration.Explain(err))
	}

	digest, _, _ := strings.Cut(printed, " ")

	return digest, nil
}

// signStatement returns the Sigstore bundle of statement, an in-toto one without its type,
// signed by tool with the key in dir.
func signStatement(tool *dagger.Container, dir string, statement map[string]any) *dagger.File {
	const at, bundle = "/statement.json", "/bundle.json"

	statement["_type"] = "https://in-toto.io/Statement/v1"

	holds, _ := json.Marshal(statement) //nolint:errchkjson // it holds strings alone

	return tool.WithNewFile(at, string(holds)).WithExec([]string{
		"attest-blob", "--yes", "--statement=" + at, "--key=" + dir + "/" + keyName + ".key",
		"--signing-config=" + plantedSigning, "--bundle=" + bundle,
	}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).File(bundle)
}

// subject returns what a statement is of, or was built from: what key calls it, and its
// digest by algorithm.
func subject(key, called, algorithm, digest string) map[string]any {
	return map[string]any{key: called, "digest": map[string]string{algorithm: digest}}
}

// provenanceOf returns SLSA provenance of what was built from commit of source.
func provenanceOf(source, commit string) map[string]any {
	return map[string]any{
		"buildDefinition": map[string]any{
			"buildType": plantedSource,
			"resolvedDependencies": []any{
				subject("uri", "git+"+source+"@refs/heads/main", "gitCommit", commit),
			},
		},
		"runDetails": map[string]any{"builder": map[string]string{"id": plantedSource}},
	}
}

// withKeys returns ctr, of cosign, with a key pair in each of signerKey and otherKey, and a
// signing config that names no service.
func withKeys(ctr *dagger.Container) *dagger.Container {
	entrypoint := dagger.ContainerWithExecOpts{UseEntrypoint: true}

	ctr = ctr.WithEnvVariable("COSIGN_PASSWORD", "").
		WithExec([]string{"signing-config", "create", "--out", plantedSigning}, entrypoint)
	for _, dir := range []string{signerKey, otherKey} {
		ctr = ctr.WithWorkdir(dir).WithExec([]string{"generate-key-pair"}, entrypoint)
	}

	return ctr
}

// verifiedBy returns the flags that have cosign accept what the key in dir signed.
func verifiedBy(dir string) []string {
	return []string{"--key=" + dir + "/" + keyName + ".pub", "--insecure-ignore-tlog"}
}

// plantImage pushes a new image as plantedRelease of image, with provenance that names
// commit of source, signed with the key in dir. With no dir it has none.
func plantImage(
	ctx context.Context, tool *dagger.Container, image, source, commit, dir string,
) error {
	tag, err := name.NewTag(image + ":" + plantedRelease)
	if err != nil {
		return fmt.Errorf("name a planted image: %w", err)
	}

	contents, err := random.Image(1, 1)
	if err != nil {
		return fmt.Errorf("make a planted image: %w", err)
	}

	if err = remote.Write(tag, contents, remote.WithContext(ctx)); err != nil {
		return fmt.Errorf("push a planted image: %w", err)
	}

	if dir == "" {
		return nil
	}

	digest, err := contents.Digest()
	if err != nil {
		return fmt.Errorf("read a planted image's digest: %w", err)
	}

	predicate, err := json.Marshal(provenanceOf(source, commit))
	if err != nil {
		return fmt.Errorf("write a planted provenance: %w", err)
	}

	const at = "/provenance.json"

	_, err = tool.WithNewFile(at, string(predicate)).
		WithExec([]string{
			"attest", "--yes", "--type=slsaprovenance1", "--predicate=" + at,
			"--key=" + dir + "/" + keyName + ".key", "--signing-config=" + plantedSigning,
			tag.Digest(digest.String()).String(),
		}, dagger.ContainerWithExecOpts{UseEntrypoint: true}).
		Sync(ctx)
	if err != nil {
		return fmt.Errorf("sign the provenance of %s: %w", tag, declaration.Explain(err))
	}

	return nil
}
