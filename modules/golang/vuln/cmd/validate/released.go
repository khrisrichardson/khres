// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"dagger.io/dagger/core"
	intoto "github.com/in-toto/attestation/go/v1"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/khrisrichardson/khres/modules/cli/cli/pkg/releases"

	"dagger/vuln-validate/internal/dagger"
	"dagger/vuln-validate/internal/dagger/clients/govulncheck"
)

// provenanceSuffix ends the name of a release's file that holds the provenance of
// what it ships, as SLSA names one.
const provenanceSuffix = ".intoto.jsonl"

// Reasons a scan of a release's images could not run, each a release that gives it
// nothing to examine, which is never a pass.
var (
	errNoRelease    = errors.New("no such release")
	errNoProvenance = errors.New("the release has no provenance, *" + provenanceSuffix +
		", to name its images")
	errNoSubject = errors.New("the provenance names no image by its digest")
	errNoBinary  = errors.New("the image holds no Go binary")
	errNotGo     = errors.New("the image holds executables that are no Go binary, " +
		"which govulncheck can't read")
)

// ReleasedImages are the images a published release ships.
type ReleasedImages struct {
	// Release is the release's tag.
	Release string
	// Images are the images, sorted, each by its digest.
	Images []string
	// Database is the vulnerability database to scan them with, or nil for vuln.go.dev.
	// +private
	Database *dagger.Directory
}

// ImageVulnerability is a vulnerability a binary of Image reaches, with the module and
// version that fix it, as a Fix has them. Both are empty when no tagged release does.
type ImageVulnerability struct {
	Image         string
	Vulnerability string
	Module        string
	Version       string
}

// ReleasedImages returns the images a published release ships, whose reached says which
// vulnerabilities they reach.
//
// The images are the subjects of the provenance the release carries. It fails when there
// is no such release, and when the release names no image. It pulls none of them, so it
// says nothing of whether their registry still has them.
//
// It runs once a session, since the release may change with no change here.
// +cache="session"
func (v *VulnValidate) ReleasedImages(
	ctx context.Context,
	// The GitHub repository that publishes the release, as owner/name.
	repository string,
	// The release's tag, or the latest release when it is empty.
	// +optional
	tag string,
	// A GitHub token to read the release with. Without one GitHub limits how often
	// an address may ask.
	// +optional
	token *dagger.Secret,
) (*ReleasedImages, error) {
	var plain string

	if token != nil {
		var err error
		if plain, err = token.Plaintext(ctx); err != nil {
			return nil, fmt.Errorf("read the GitHub token: %w", err)
		}
	}

	release, err := releaseOf(ctx, nil, repository, tag, plain)
	if err != nil {
		return nil, err
	}

	images, err := imagesOf(ctx, &release)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", repository, release.TagName, err)
	}

	return &ReleasedImages{Release: release.TagName, Images: images, Database: v.Database}, nil
}

// Reached returns the vulnerabilities the images reach, as Fixes and Unfixed find a
// binary's.
//
// It fails when an image holds no Go binary, or an executable that is no Go binary.
// govulncheck reads Go binaries alone, so it is enough only for an image whose every
// executable is one. The image's other files, such as its CA certificates, are data,
// which no scan reads.
//
// The checks scan what the workspace builds now, so once it has a fix they no longer
// tell of the images a release published without it. This reads those, pulled by digest,
// and govulncheck -mode binary reads each Go binary in them.
//
// It is no check, since nothing changes a published image: only a release built with
// the fix clears what it finds.
//
// It runs once a session, since the vulnerability database changes with no change here.
// +cache="session"
func (r *ReleasedImages) Reached(ctx context.Context) ([]ImageVulnerability, error) {
	return scanImages(ctx, r.Database, r.Images)
}

// releaseOf returns the release of repository at tag, or its latest when tag is empty,
// read with client.
func releaseOf(
	ctx context.Context, client *http.Client, repository, tag, token string,
) (r releases.Release, err error) {
	var found bool

	name := tag
	if tag == "" {
		name = "latest"
		r, found, err = releases.Latest(ctx, client, repository, token)
	} else {
		r, found, err = releases.ByTag(ctx, client, repository, tag, token)
	}

	if err != nil {
		return r, fmt.Errorf("read the release %s of %s: %w", name, repository, err)
	}

	if !found {
		return r, fmt.Errorf("%s of %s: %w", name, repository, errNoRelease)
	}

	return r, nil
}

// imagesOf returns the images r published, sorted, each by its digest: the subjects of
// each provenance among its files, which it reads at the digest GitHub gives.
func imagesOf(ctx context.Context, r *releases.Release) ([]string, error) {
	files, err := provenanceOf(r)
	if err != nil {
		return nil, err
	}

	var images []string

	for i := range files {
		contents, err := core.HTTP(files[i].URL, core.HTTPOpts{Checksum: files[i].Digest}).
			Contents(ctx)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", files[i].Name, err)
		}

		named, err := subjects(contents)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", files[i].Name, err)
		}

		images = append(images, named...)
	}

	slices.Sort(images)

	return slices.Compact(images), nil
}

// provenanceOf returns the files of r that hold provenance, of which there must be one,
// each with a digest.
func provenanceOf(r *releases.Release) ([]releases.Asset, error) {
	var files []releases.Asset

	for _, a := range r.Assets {
		if !strings.HasSuffix(a.Name, provenanceSuffix) {
			continue
		}

		if !releases.ValidDigest(a.Digest) {
			return nil, fmt.Errorf("%s: GitHub gives no digest of it", a.Name)
		}

		files = append(files, a)
	}

	if len(files) == 0 {
		return nil, errNoProvenance
	}

	return files, nil
}

// subjects returns what the provenance in contents is of, each as name@sha256:<hex>.
// contents holds a Sigstore bundle to a line, each with an in-toto statement in its
// envelope. A line that names no subject, or one with no digest, is an error.
func subjects(contents string) ([]string, error) {
	var named []string

	for line := range strings.Lines(contents) {
		if strings.TrimSpace(line) == "" {
			continue
		}

		var bundle struct {
			Envelope struct {
				// Payload is base64 in JSON, which a []byte is read from.
				Payload []byte `json:"payload"`
			} `json:"dsseEnvelope"`
		}
		if err := json.Unmarshal([]byte(line), &bundle); err != nil {
			return nil, fmt.Errorf("read a Sigstore bundle: %w", err)
		}

		var statement intoto.Statement

		read := protojson.UnmarshalOptions{DiscardUnknown: true}
		if err := read.Unmarshal(bundle.Envelope.Payload, &statement); err != nil {
			return nil, fmt.Errorf("read an in-toto statement: %w", err)
		}

		if err := statement.Validate(); err != nil {
			return nil, fmt.Errorf("read an in-toto statement: %w", err)
		}

		for _, s := range statement.GetSubject() {
			digest := "sha256:" + s.GetDigest()["sha256"]
			if s.GetName() == "" || !releases.ValidDigest(digest) {
				return nil, errNoSubject
			}

			named = append(named, s.GetName()+"@"+digest)
		}
	}

	if len(named) == 0 {
		return nil, errNoSubject
	}

	return named, nil
}

// listOthers prints each executable that is no Go binary, told apart as scan does. Its
// arguments are a directory, and a file that lists paths in it, one to a line.
const listOthers = `while read -r p; do
  f="$1/$p"
  [ -f "$f" ] && [ -x "$f" ] || continue
  case "$(go version "$f" 2>/dev/null)" in "$f: go"*) ;; *) echo "/$p" ;; esac
done < "$2"`

// scanImages returns what each Go binary of images reaches, scanning with database, or
// vuln.go.dev when that is nil.
func scanImages(
	ctx context.Context, database *dagger.Directory, images []string,
) ([]ImageVulnerability, error) {
	ctr, args, err := withDatabase(ctx, govulncheck.New().Ctr(), database, time.Now())
	if err != nil {
		return nil, err
	}

	found := make([][]ImageVulnerability, len(images))

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(scansAtOnce)

	for i, image := range images {
		g.Go(func() error {
			var err error
			if found[i], err = scanImage(gctx, ctr, args, image); err != nil {
				return fmt.Errorf("scan %s: %w", image, err)
			}

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return nil, err
	}

	return slices.Concat(found...), nil
}

// scanImage returns what each Go binary of image reaches, and fails when it holds another
// executable. ctr runs govulncheck with args.
func scanImage(
	ctx context.Context, ctr *core.Container, args []string, image string,
) ([]ImageVulnerability, error) {
	root := core.NewContainer().From(image).Rootfs()

	paths, err := root.Glob(ctx, "**/*")
	if err != nil {
		return nil, err
	}

	t := target{root: root, paths: paths}

	others, err := t.mounted(ctr).
		WithExec([]string{"sh", "-c", listOthers, "list", "/target", "/target.list"}).
		Stdout(ctx)
	if err != nil {
		return nil, fmt.Errorf("list its executables: %w", err)
	}

	if others = strings.TrimSpace(others); others != "" {
		return nil, fmt.Errorf("%w: %s", errNotGo, strings.ReplaceAll(others, "\n", ", "))
	}

	out, err := scanTarget(ctx, ctr, args, t)
	if err != nil {
		return nil, err
	}

	return imageReaches(image, out)
}

// imageReaches returns what out, the scan's output, says the binaries of image reach,
// each once: what a tagged release fixes, then what none does. A scan that read no
// binary examined nothing, so it is an error.
func imageReaches(image, out string) ([]ImageVulnerability, error) {
	scanned := split(out)
	if len(scanned) == 0 {
		return nil, errNoBinary
	}

	var fixed, unfixed []ImageVulnerability

	for _, s := range scanned {
		fixes, err := fixesIn(strings.NewReader(s.stream))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.binary, err)
		}

		for _, f := range fixes {
			fixed = append(fixed, ImageVulnerability{image, f.Vulnerability, f.Module, f.Version})
		}

		ids, err := unfixedIn(strings.NewReader(s.stream))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.binary, err)
		}

		for _, id := range ids {
			unfixed = append(unfixed, ImageVulnerability{Image: image, Vulnerability: id})
		}
	}

	return unique(slices.Concat(fixed, unfixed)), nil
}

// unique returns all without its repeats, in its order.
func unique(all []ImageVulnerability) []ImageVulnerability {
	var once []ImageVulnerability

	for _, v := range all {
		if !slices.Contains(once, v) {
			once = append(once, v)
		}
	}

	return once
}
