// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
	"golang.org/x/sync/errgroup"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/google/go-containerregistry/pkg/login"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	khrespins "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
	pinsapply "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/apply"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
	"github.com/khrisrichardson/khres/modules/npm/cli/pkg/settings"

	"dagger/pins/internal/dagger"
	cosignvalidate "dagger/pins/internal/dagger/clients/cosign-validate"
	"dagger/pins/internal/dagger/clients/wolfi"
	"dagger/pins/updates"
)

// applyFiles is what Apply reads: every file that may hold a marked pin or the
// rules for who may sign an image, and .gitattributes, which says which files are
// generated.
var applyFiles = declaration.Files{
	Inputs:  slices.Concat(khrespins.MarkedPatterns, []string{declaration.AttributesFiles}),
	Network: true,
}

// Applied is what Apply did with a lookup report. Its changes hold only the
// pins that moved, so read its outcome before using them: a pin that was
// refused, or that could not be judged, is not among them.
type Applied struct {
	// Outcome is how the run ended: clean, when the report has an entry for
	// every pin and each it has an update for, and does not hold back, moved;
	// findings, when a pin was refused; or could not run, when a pin could not be
	// judged, as one the report has no entry for cannot, or the report says that
	// something went wrong.
	Outcome string
	// Reason names each pin that did not move, and why. It is empty when
	// Outcome is clean.
	Reason string
	// Held names each pin that waits for a version, and why: the report holds the version
	// back, the update policy wants someone to approve it, or the build date that the image
	// it offers states is too recent or is none. That is no fault, so it leaves Outcome as
	// it is.
	Held string
	// Receipt is the run in SARIF 2.1.0: the files it examined and the pins it
	// refused.
	Receipt string
	// Details are, in JSON, what Reason and Held say for a person to read: under held and
	// refused, each pin that waits or was refused, with its file, line, rule and message,
	// and under unjudged, what could not be judged and why.
	Details *dagger.File
	// Changes are the pins that moved.
	Changes *dagger.Changeset
}

// Apply moves the workspace's pins to the versions a lookup report offers.
//
// The report is Renovate's report.json, with each package named by its purl, as
// pins.json writes it but for its version. A pin is found by its marker, and its
// version and what fixes its content move together, where they stand. Before a pin
// is written, the version is looked up at its source: one that does not exist,
// whose tag names another commit or digest than the report says, or that is not
// newer, is refused, and so is an image or a release's file that the workspace's
// rule for who may sign it rejects. A pin written from a file of the workspace, as
// the engine's image is from dagger.toml, is refused too, naming the file to
// change. Each pin is judged alone, so the others still move, and Outcome says
// whether every one did. A version the report holds back, as one released too
// recently, moves no pin, and is no fault. An image waits too, and Held says so, until
// the build date it states is as long ago as a release must be before a pin may move to it:
// the days update-policy.yaml states, or 3. Only a tag that names no one
// release does not wait.
//
// Of several versions the report offers a pin, it moves to the newest that
// update-policy.yaml allows, and waits for each newer one, which Held names with the
// rule. A pin that no rule gives a range takes patches alone, and without the file every
// version is allowed.
//
// It moves the pins of a Git tag or branch and its commit, of a GitHub Action's or a
// Dagger module's commit, of an image and its digest, of a file of a GitHub release or of
// CodeRabbit's and its digest, and of a version alone. An Action's or a module's commit
// moves to one that a tag of a newer version names and that still has it at its path, and
// a branch's to a later one on the branch. An image's tag may keep its name and move its
// digest only when it names no one release, as latest and 3.20 do. A release's Git tag
// never may. A file is downloaded and hashed, and refused when its bytes are not what the
// report, GitHub or a checksum file of the release says.
//
// A version alone is that of a Wolfi, npm or Python package, a crate, a Helm chart, or a
// Git tag. It moves when its source has it: Wolfi's signed index for every architecture,
// npm's registry, the crates.io index, PyPI, the chart's server, or the repository. One its
// publisher withdrew, as npm and charts deprecate and crates.io and PyPI yank, is refused,
// and so is a chart whose archive is not what its server lists. Such a pin holds nothing that
// fixes its content, though its source may publish a checksum, so clean says of it
// that the version is published, and not that its content was checked.
//
// An update of another kind could not run, and says so. Apply fails, with nothing
// to use, when the report does not parse, has an entry no pin matches, or offers a
// pin one version with two digests.
// +cache="session"
func (p *Pins) Apply(
	ctx context.Context,
	ws *dagger.Workspace,
	// Renovate's report.json.
	report *dagger.File,
) (*Applied, error) {
	return p.ApplyTo(ctx, applyFiles.Source(ws), report)
}

// ApplyTo does with source what Apply does with the workspace, for a module that has a
// tree of its own: every file of it that may hold a marked pin, its update policy and its
// rules for who may sign an image.
// +cache="session"
func (p *Pins) ApplyTo(
	ctx context.Context,
	source *dagger.Directory,
	// Renovate's report.json.
	report *dagger.File,
) (*Applied, error) {
	version, err := module.Version(ctx)
	if err != nil {
		return nil, err
	}

	run := outcome.NewRun("pins apply", version)

	result, err := p.applyFile(ctx, source, report)
	if err != nil {
		outcome.Failed(run, declaration.Explain(err))
		outcome.Record(ctx, run)

		return nil, outcome.Err(run)
	}

	receive(run, result)
	outcome.Record(ctx, run)

	out := source
	for _, file := range slices.Sorted(maps.Keys(result.Written)) {
		out = out.WithNewFile(file, result.Written[file])
	}

	return appliedOf(run, result, out.Changes(source))
}

// applyFile returns what moving source's pins as the file report says does.
func (p *Pins) applyFile(
	ctx context.Context, source *dagger.Directory, report *dagger.File,
) (*pinsapply.Result, error) {
	text, err := report.Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the report: %w", err)
	}

	return p.applyReport(ctx, source, text)
}

// applyReport returns what moving source's pins as report says does.
func (p *Pins) applyReport(
	ctx context.Context, source *dagger.Directory, report string,
) (*pinsapply.Result, error) {
	token := ""

	if p.GitHubToken != nil {
		var err error
		if token, err = p.GitHubToken.Plaintext(ctx); err != nil {
			return nil, fmt.Errorf("read the GitHub token: %w", err)
		}
	}

	logins, err := p.logins(ctx)
	if err != nil {
		return nil, err
	}

	tokens, err := p.npmTokens(ctx)
	if err != nil {
		return nil, err
	}

	if ctx, err = p.withGitLogins(ctx); err != nil {
		return nil, err
	}

	if ctx, err = p.withRoots(ctx); err != nil {
		return nil, err
	}

	ctx = settings.With(logins.with(ctx), tokens.Tokens)

	tree := treedirectory.Tree{Directory: source}

	if ctx, err = withRegistries(ctx, tree); err != nil {
		return nil, err
	}

	versions := pinsapply.RegisteredVersions()
	versions[wolfiPackages] = wolfiVersion(tree, func(
		ctx context.Context, names []string,
	) ([]string, error) {
		repository, _ := policy.RegistryFor(ctx, wolfiPackages+"any")

		return wolfi.New().Versions(ctx, names, wolfi.WolfiVersionsOpts{Repository: repository})
	})

	now := time.Now()

	tooNew, err := tooNewAt(ctx, tree, now)
	if err != nil {
		return nil, err
	}

	outside, err := updates.Outside(ctx, tree, now)
	if err != nil {
		return nil, err
	}

	approval, err := updates.Approval(ctx, tree, now)
	if err != nil {
		return nil, err
	}

	skipped, err := updates.Skipped(ctx, tree, now)
	if err != nil {
		return nil, err
	}

	group, oneVersion, err := updates.Groups(
		ctx, tree, now, p.OneVersionGroups, p.AnyVersionGroups)
	if err != nil {
		return nil, err
	}

	verifies := cosignvalidate.New(cosignvalidate.CosignValidateOpts{
		DockerConfig: p.DockerConfig, RegistryCertificates: p.RegistryCertificates,
	})

	return pinsapply.Run(ctx, tree, report, &pinsapply.Lookups{
		Group: group, OneVersion: oneVersion, Approval: approval, Skipped: skipped,
		Outside: outside, TooNew: tooNew, Versions: versions,
		Commit: gitTag, Tags: gitTags, Branch: gitBranch,
		Contains: gitContains, Uses: gitUses, Digest: imageDigest, File: pinsapply.ReleaseFiles(token),
		Rejects: func(ctx context.Context, image string) (string, error) {
			return verifies.ImageRejection(ctx, source, image)
		},
		RejectsFile: func(
			ctx context.Context, file pinsapply.ReleaseFile, digest string,
		) (string, error) {
			return verifies.
				ReleaseFileRejection(ctx, source, file.Repository, file.Tag, file.Name, digest)
		},
		Archives: pinsapply.RegisteredArchives(),
		RejectsArchive: func(ctx context.Context, address string) (string, error) {
			return verifies.ArchiveRejection(ctx, source, address)
		},
	})
}

// gitTag returns the commit tag names in the Git repository at url, and false
// when it has no such tag.
func gitTag(ctx context.Context, url, tag string) (commit string, ok bool, err error) {
	return gitNamed(ctx, url, tag, func(repo *core.GitRepository) ([]string, error) {
		return repo.Tags(ctx, core.GitRepositoryTagsOpts{Patterns: []string{"refs/tags/" + tag}})
	}, func(repo *core.GitRepository) *core.GitRef { return repo.Tag(tag) })
}

// gitNamed returns the commit of the tag or branch wanted of the Git repository at url, which
// at returns, and false when the repository has none of that name among those that list returns.
func gitNamed(
	ctx context.Context, url, wanted string, list func(*core.GitRepository) ([]string, error),
	at func(*core.GitRepository) *core.GitRef,
) (commit string, ok bool, err error) {
	repo, err := gitRepository(ctx, url)
	if err != nil {
		return "", false, err
	}

	names, err := list(repo)
	if err != nil {
		return "", false, unanswered(ctx, fetch.RetryClient, url, err)
	}

	// The pattern that was asked for is a glob, which another name may match.
	if !slices.Contains(names, wanted) {
		return "", false, nil
	}

	commit, err = at(repo).CommitSHA(ctx)

	return commit, err == nil, err
}

// tagsAtOnce is how many tags of a repository are read at a time. The engine lists a
// repository's refs once, so each is an answer from that list.
const tagsAtOnce = 32

// gitTags returns the commit each tag of the Git repository at url names, by tag.
func gitTags(ctx context.Context, url string) (map[string]string, error) {
	repo, err := gitRepository(ctx, url)
	if err != nil {
		return nil, err
	}

	tags, err := repo.Tags(ctx)
	if err != nil {
		return nil, unanswered(ctx, fetch.RetryClient, url, err)
	}

	commits := make([]string, len(tags))

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(tagsAtOnce)

	for i, tag := range tags {
		g.Go(func() (err error) {
			commits[i], err = repo.Tag(tag).CommitSHA(gctx)

			return err
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	out := make(map[string]string, len(tags))
	for i, tag := range tags {
		out[tag] = commits[i]
	}

	return out, nil
}

// gitBranch returns the commit at the head of branch of the Git repository at
// url, and false when it has no such branch.
func gitBranch(ctx context.Context, url, branch string) (commit string, ok bool, err error) {
	return gitNamed(ctx, url, branch, func(repo *core.GitRepository) ([]string, error) {
		return repo.Branches(ctx, core.GitRepositoryBranchesOpts{
			Patterns: []string{"refs/heads/" + branch},
		})
	}, func(repo *core.GitRepository) *core.GitRef { return repo.Branch(branch) })
}

// gitContains reports whether descendant, a commit of the Git repository at url, is
// ancestor or comes after it.
func gitContains(ctx context.Context, url, descendant, ancestor string) (bool, error) {
	repo, err := gitRepository(ctx, url)
	if err != nil {
		return false, err
	}

	return repo.Ref(descendant).Contains(ctx, repo.Ref(ancestor))
}

// used are the files one of which a directory has when it holds what a pin of a commit
// uses: a GitHub Action, or a Dagger module, whose older ones have a dagger.json.
var used = []string{"action.yml", "action.yaml", "dagger-module.toml", "dagger.json"}

// gitUses reports whether the Git repository at url has, at commit, a directory at path
// that holds one of used, or a file there, as a reusable workflow is.
func gitUses(ctx context.Context, url, commit, path string) (bool, error) {
	repo, err := gitRepository(ctx, url)
	if err != nil {
		return false, err
	}

	at := repo.Ref(commit).Tree()

	isFile, err := at.Exists(ctx, path, core.DirectoryExistsOpts{
		ExpectedType: core.ExistsTypeRegularType,
	})
	if err != nil || isFile {
		return isFile, err
	}

	for _, name := range used {
		has, err := at.Exists(ctx, path+"/"+name)
		if err != nil || has {
			return has, err
		}
	}

	return false, nil
}

// imageDigest returns the digest tag names in an image repository, the index's
// for an image of several platforms, and false when it has no such tag.
func imageDigest(ctx context.Context, repository, tag string) (digest string, ok bool, err error) {
	of, err := name.NewRepository(repository)
	if err != nil {
		return "", false, fmt.Errorf("name the repository: %w", err)
	}

	desc, err := remote.Head(of.Tag(tag),
		remote.WithContext(ctx), remote.WithAuthFromKeychain(login.Keychain),
		remote.WithTransport(login.Transport{Registry: of.RegistryStr()}))
	if err == nil {
		return desc.Digest.String(), true, nil
	}

	if refused, isAnswer := errors.AsType[*transport.Error](err); isAnswer &&
		refused.StatusCode == http.StatusNotFound {
		return "", false, nil
	}

	return "", false, fmt.Errorf("look up %s:%s: %w", repository, tag, err)
}

// receive fills run with what result examined and refused, or with why it could
// not judge every pin.
func receive(run *sarif.Run, result *pinsapply.Result) {
	found := make([]finding, len(result.Refused))
	for i, r := range result.Refused {
		found[i] = finding{uri: r.File, rule: r.Rule, message: r.Message}
	}

	outcome.Reported(run, outcome.KindFile, result.Examined...)
	judge(run, found)

	if err := result.Err(); err != nil {
		outcome.Failed(run, err)
	}
}

// appliedOf returns how run ended, beside the pins of result that did not move, and the
// changes it made.
func appliedOf(
	run *sarif.Run, result *pinsapply.Result, changes *dagger.Changeset,
) (*Applied, error) {
	receipt, err := json.Marshal(run)
	if err != nil {
		return nil, fmt.Errorf("write the receipt: %w", err)
	}

	details, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("write the details: %w", err)
	}

	waits := make([]string, len(result.Held))
	for i, h := range result.Held {
		waits[i] = h.File + ": " + h.Message
	}

	a := &Applied{
		Outcome: outcome.Of(run).String(), Held: strings.Join(waits, "\n"),
		Receipt: string(receipt), Details: core.NewFile("details.json", string(details)),
		Changes: changes,
	}
	if err := outcome.Err(run); err != nil {
		a.Reason = err.Error()
	}

	return a, nil
}
