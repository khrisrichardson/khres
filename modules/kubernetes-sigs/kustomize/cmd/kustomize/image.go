// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	imgname "github.com/google/go-containerregistry/pkg/name"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"dagger/kustomize/internal/dagger"
)

// canonical returns img in the form a function's image is published in, which
// depends only on img's configuration and the files of its layers: an OCI
// image, each layer compressed again with gzip, and no history.
//
// The image Dagger exports holds more. Its history names each layer by the
// description the engine's cache holds for it, which depends on what the cache
// holds: a layer built in this run is described by the operation that made it,
// such as "withfile …", and one the engine found on disk when it started is
// "rehydrated persisted snapshot". And a layer's compressed blob may be one
// the cache already held. So the same files gave two image digests, as the
// cache stood. The diff IDs, which identify a layer's files, are kept.
func canonical(img ggcrv1.Image) (ggcrv1.Image, error) {
	cfg, err := img.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("read the image's configuration: %w", err)
	}

	layers, err := img.Layers()
	if err != nil {
		return nil, fmt.Errorf("read the image's layers: %w", err)
	}

	adds := make([]mutate.Addendum, 0, len(layers))

	for i, l := range layers {
		// Compressed once, when its digest is taken, and not again as it is
		// pushed.
		layer, compressErr := tarball.LayerFromOpener(l.Uncompressed,
			tarball.WithMediaType(types.OCILayer),
			tarball.WithCompressionLevel(gzip.DefaultCompression),
			tarball.WithCompressedCaching)
		if compressErr != nil {
			return nil, fmt.Errorf("compress layer %d: %w", i+1, compressErr)
		}

		adds = append(adds, mutate.Addendum{Layer: layer})
	}

	base := mutate.ConfigMediaType(mutate.MediaType(empty.Image, types.OCIManifestSchema1),
		types.OCIConfigJSON)

	out, err := mutate.Append(base, adds...)
	if err != nil {
		return nil, fmt.Errorf("append the layers: %w", err)
	}

	appended, err := out.ConfigFile()
	if err != nil {
		return nil, fmt.Errorf("read the image's configuration: %w", err)
	}

	cfg = cfg.DeepCopy()
	cfg.RootFS = appended.RootFS
	cfg.History = nil

	configured, err := mutate.ConfigFile(out, cfg)
	if err != nil {
		return nil, fmt.Errorf("set the image's configuration: %w", err)
	}

	return configured, nil
}

// withCanonical calls use with the canonical form of ctr's image, as canonical
// gives it, read from the image Dagger exports with its timestamps fixed to
// sourceDateEpoch.
func withCanonical(
	ctx context.Context, ctr *dagger.Container, use func(ggcrv1.Image) error,
) (err error) {
	dir, err := os.MkdirTemp("", "image")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	file := filepath.Join(dir, "image.tar")

	_, err = ctr.AsTarball(dagger.ContainerAsTarballOpts{SourceDateEpoch: sourceDateEpoch}).
		Export(ctx, file)
	if err != nil {
		return err
	}

	exported, err := tarball.ImageFromPath(file, nil)
	if err != nil {
		return fmt.Errorf("read the exported image: %w", err)
	}

	img, err := canonical(exported)
	if err != nil {
		return err
	}

	return use(img)
}

// canonicalDigest returns the digest of the canonical form of ctr's image.
func canonicalDigest(ctx context.Context, ctr *dagger.Container) (string, error) {
	var digest string

	err := withCanonical(ctx, ctr, func(img ggcrv1.Image) error {
		d, digestErr := img.Digest()
		if digestErr != nil {
			return fmt.Errorf("take the image's digest: %w", digestErr)
		}

		digest = d.String()

		return nil
	})

	return digest, err
}

// push pushes the canonical form of ctr's image to address, and returns its
// reference by digest, unless address's tag is a release tag that already
// names it, as written finds; a release tag that names another image fails.
// It pushes as registryUsername, given registryPassword, and otherwise
// anonymously.
func push(
	ctx context.Context, ctr *dagger.Container, address, registryUsername string,
	registryPassword *dagger.Secret,
) (ref string, err error) {
	tag, err := imgname.NewTag(address)
	if err != nil {
		return "", fmt.Errorf("%q is not an image reference by tag: %w", address, err)
	}

	auth, err := authenticator(ctx, registryUsername, registryPassword)
	if err != nil {
		return "", err
	}

	err = withCanonical(ctx, ctr, func(img ggcrv1.Image) error {
		want, digestErr := img.Digest()
		if digestErr != nil {
			return fmt.Errorf("take the image's digest: %w", digestErr)
		}

		var writtenErr error

		ref, writtenErr = written(ctx, address, want.String(), auth)
		if writtenErr != nil || ref != "" {
			return writtenErr
		}

		pushErr := remote.Write(tag, img, remote.WithContext(ctx), remote.WithAuth(auth))
		if pushErr != nil {
			return fmt.Errorf("push %s: %w", tag, pushErr)
		}
		// Sign the digest, not the tag, which can move.
		ref = tag.Context().Digest(want.String()).String()

		return nil
	})

	return ref, err
}
