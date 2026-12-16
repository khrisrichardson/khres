// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"chainguard.dev/apko/pkg/apk/apk"
	"k8s.io/klog/v2"

	"github.com/khrisrichardson/khres/modules/alpinelinux/apk-tools/api/v1alpha1"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm/fetch"
)

const (
	// alpineMirror serves every Alpine branch and repository.
	alpineMirror = "https://dl-cdn.alpinelinux.org/alpine"
	// wolfiRepository is Wolfi's one repository: it is rolling, with no
	// branches and no sections.
	wolfiRepository = "https://packages.wolfi.dev/os"
)

// keys are the public keys the indexes are signed with, the only keys trusted
// here. Wolfi's is as published both at
// https://packages.wolfi.dev/os/wolfi-signing.rsa.pub and in the wolfi-dev/os
// repository; Alpine's, for every architecture, are those of main/alpine-keys
// in Alpine's aports repository, and match the ones its images ship. Each set
// was compared with its other copy before it was committed.
//
//go:embed keys/wolfi-signing.rsa.pub
var wolfiKeys embed.FS

//go:embed keys/alpine/*.rsa.pub
var alpineKeys embed.FS

// signingKeys returns the keys that sign cfg's index, by file name, which is
// how an index names the key that signed it.
func signingKeys(cfg *v1alpha1.ApkRepository) (map[string][]byte, error) {
	src, root := alpineKeys, "keys/alpine"
	if v1alpha1.IsWolfi(cfg) {
		src, root = wolfiKeys, "keys"
	}

	entries, err := fs.ReadDir(src, root)
	if err != nil {
		return nil, err
	}

	keys := map[string][]byte{}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}

		if keys[e.Name()], err = fs.ReadFile(src, root+"/"+e.Name()); err != nil {
			return nil, err
		}
	}

	return keys, nil
}

// NewRemoteLister returns a lister that reads Wolfi's index from under wolfi,
// Alpine's from under alpine, and trusts only keys, by file name.
func NewRemoteLister(wolfi, alpine string, keys map[string][]byte) *RemoteLister {
	return &RemoteLister{wolfi: wolfi, alpine: alpine, keys: keys}
}

// RemoteLister lists the versions of an APK package in its repository's
// index, which it reads and verifies with apko's implementation of APK, so it
// needs no apk and no distribution to run in.
type RemoteLister struct {
	// wolfi and alpine are the repositories' base URLs, and keys the keys
	// that sign them: empty, wolfiRepository, alpineMirror and signingKeys.
	wolfi, alpine string
	keys          map[string][]byte
}

// List returns every version of package cfg.Name in the index of its
// repository for cfg.Arch, with Arch, Branch, Name and Repo copied from cfg.
// An index whose signature no trusted key verifies is an error, never a
// package with no versions.
func (l *RemoteLister) List(
	ctx context.Context,
	cfg *v1alpha1.ApkRepository,
) ([]*ApkMetadata, error) {
	if cfg.Arch == "" {
		return nil, fmt.Errorf("%s: no architecture to read the index of", cfg.Name)
	}

	repo, err := l.repository(cfg)
	if err != nil {
		return nil, err
	}

	keys := l.keys
	if keys == nil {
		if keys, err = signingKeys(cfg); err != nil {
			return nil, err
		}
	}

	klog.V(2).InfoS("listing apk versions", "name", cfg.Name, "branch", cfg.Branch, "repo", cfg.Repo)

	indexes, err := apk.GetRepositoryIndexes(ctx, []string{repo}, keys, cfg.Arch,
		apk.WithHTTPClient(fetch.RetryClient))
	if err != nil {
		return nil, fmt.Errorf("read the index of %s: %w", repo, err)
	}

	seen := map[string]bool{}

	var items []*ApkMetadata

	for _, index := range indexes {
		if index == nil {
			return nil, errors.New("no index at " + apk.IndexURL(repo, cfg.Arch))
		}

		for _, p := range index.Packages() {
			if p.Name != cfg.Name || seen[p.Version] {
				continue
			}

			seen[p.Version] = true
			items = append(items, &ApkMetadata{
				Version: p.Version,
				Arch:    cfg.Arch,
				Branch:  cfg.Branch,
				Name:    cfg.Name,
				Repo:    cfg.Repo,
				Built:   p.BuildTime,
			})
		}
	}

	return items, nil
}

// repository returns the URL of the repository cfg's package is read from: a
// Wolfi package from Wolfi's, an Alpine one from its branch and section.
func (l *RemoteLister) repository(cfg *v1alpha1.ApkRepository) (string, error) {
	if v1alpha1.IsWolfi(cfg) {
		return cmp.Or(l.wolfi, wolfiRepository), nil
	}

	if cfg.Branch == "" || cfg.Repo == "" {
		return "", fmt.Errorf("%s: an Alpine package needs a branch and a repo", cfg.Name)
	}

	return cmp.Or(l.alpine, alpineMirror) + "/" + cfg.Branch + "/" + cfg.Repo, nil
}
