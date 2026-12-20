// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/crane"
	imgname "github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"dagger/kustomize/internal/dagger"
)

// releaseTag is a release's version, as release plan gives it, such as v0.2.0:
// a tag Publish writes once and never moves.
var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// written returns the reference by digest of the image a release tag of
// address already names, when it is want, the image Publish would push: a
// rerun of a release, which has nothing left to push. It returns "" when the
// tag names no image yet, or address's tag is no release tag, and fails when
// the tag names another image. It reads the registry as auth.
func written(ctx context.Context, address, want string, auth authn.Authenticator) (string, error) {
	tag, err := imgname.NewTag(address)
	if err != nil {
		return "", fmt.Errorf("%q is not an image reference by tag: %w", address, err)
	}

	if !releaseTag.MatchString(tag.TagStr()) {
		return "", nil
	}

	have, err := tagged(ctx, tag, auth)
	if err != nil {
		return "", err
	}

	return writeOnce(tag, have, want)
}

// writeOnce returns the reference by digest of want when the tag already names
// it, have, "" when it names nothing, and fails when it names another image.
func writeOnce(tag imgname.Tag, have, want string) (string, error) {
	switch have {
	case "":
		return "", nil
	case want:
		return tag.Context().Digest(want).String(), nil
	}

	return "", fmt.Errorf("%s already names %s, not the %s this build gives: "+
		"a release tag is written once", tag, have, want)
}

// authenticator returns the credentials of registryUsername, given
// registryPassword, and otherwise anonymous access.
func authenticator(
	ctx context.Context, registryUsername string, registryPassword *dagger.Secret,
) (authn.Authenticator, error) {
	if registryPassword == nil {
		return authn.Anonymous, nil
	}

	password, err := registryPassword.Plaintext(ctx)
	if err != nil {
		return nil, err
	}

	return &authn.Basic{Username: registryUsername, Password: password}, nil
}

// tagged returns the digest tag names in its registry, read as auth, or ""
// when it names none. go-containerregistry's crane answers whichever
// challenge the registry sends, Basic or Bearer.
func tagged(ctx context.Context, tag imgname.Tag, auth authn.Authenticator) (string, error) {
	digest, err := crane.Digest(tag.String(), crane.WithContext(ctx), crane.WithAuth(auth))

	var terr *transport.Error
	if errors.As(err, &terr) && terr.StatusCode == http.StatusNotFound {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("read %s: %w", tag, err)
	}

	return digest, nil
}

// candidateTag is the tag PublishAll publishes an image under before it writes
// the release tag: version, the build's own, unless it is empty or a release
// tag itself, and otherwise the release tag with -candidate after it.
func candidateTag(tag, version string) string {
	// A tag holds no +, which a Go version's build metadata starts with.
	candidate := strings.ReplaceAll(version, "+", "-")
	if candidate == "" || releaseTag.MatchString(candidate) {
		return tag + "-candidate"
	}

	return candidate
}

// tagRelease writes the release tag to each function's image, refs, which
// PublishAll has published under the candidate tag. It writes none until it
// finds every release tag free or already naming its image, and fails when
// one names another image, or when a push gives another digest than refs.
func tagRelease(
	ctx context.Context, functions []*KrmFunction, refs []string, tag, registryUsername string,
	registryPassword *dagger.Secret,
) error {
	auth, authErr := authenticator(ctx, registryUsername, registryPassword)
	if authErr != nil {
		return authErr
	}

	addresses := make([]string, len(functions))
	wants := make([]string, len(functions))
	have := make([]bool, len(functions))

	err := each(functions, func(i int, _ *KrmFunction) error {
		digest, err := imgname.NewDigest(refs[i])
		if err != nil {
			return fmt.Errorf("published %q is not an image by digest: %w", refs[i], err)
		}

		addresses[i] = digest.Context().Tag(tag).String()
		wants[i] = digest.DigestStr()

		ref, err := written(ctx, addresses[i], wants[i], auth)
		have[i] = ref != ""

		return err
	})
	if err != nil {
		return err
	}
	// The image is reproducible and its layers are in the registry, so a push
	// under the release tag only writes the tag to the same manifest.
	return each(functions, func(i int, f *KrmFunction) error {
		if have[i] {
			return nil
		}

		ctr, err := f.Container(ctx, nil)
		if err != nil {
			return err
		}

		ref, err := push(ctx, ctr, addresses[i], registryUsername, registryPassword)
		if err != nil {
			return err
		}

		if ref != refs[i] {
			return fmt.Errorf("%s names %s, not the %s published", addresses[i], ref, refs[i])
		}

		return nil
	})
}
