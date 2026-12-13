// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	imgname "github.com/google/go-containerregistry/pkg/name"

	khcore "github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/core"

	"dagger/kustomize/internal/dagger"
)

// releaseTag is a release's version, as release plan gives it, such as v0.2.0:
// a tag Publish writes once and never moves.
var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// written returns the reference by digest of the image a release tag of
// address already names, when it is want, the image Publish would push: a
// rerun of a release, which has nothing left to push. It returns "" when the
// tag names no image yet, or address's tag is no release tag, and fails when
// the tag names another image.
func written(
	ctx context.Context, address, want, registryUsername string, registryPassword *dagger.Secret,
) (string, error) {
	tag, err := imgname.NewTag(address)
	if err != nil {
		return "", fmt.Errorf("%q is not an image reference by tag: %w", address, err)
	}

	if !releaseTag.MatchString(tag.TagStr()) {
		return "", nil
	}

	have, err := tagged(ctx, tag, registryUsername, registryPassword)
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

// manifestTypes are the media types of an image's manifest or index, any of
// which a release tag may name.
var manifestTypes = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.oci.image.manifest.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.docker.distribution.manifest.v2+json",
}, ",")

// challenge is a Bearer challenge of the WWW-Authenticate header, and its
// parameters.
var challenge = regexp.MustCompile(`(\w+)="([^"]*)"`)

// tagged returns the digest tag names in its registry, read as
// registryUsername, or anonymously without a password, or "" when it names
// none. It asks the registry as the OCI distribution spec says, with a HEAD
// of the manifest and, when the registry asks for one, a bearer token from
// the realm it names.
func tagged(
	ctx context.Context, tag imgname.Tag, registryUsername string, registryPassword *dagger.Secret,
) (string, error) {
	manifest := fmt.Sprintf("%s://%s/v2/%s/manifests/%s",
		tag.Scheme(), tag.RegistryStr(), tag.RepositoryStr(), tag.TagStr())

	status, header, err := head(ctx, manifest, "")
	if err != nil {
		return "", err
	}

	if status == http.StatusUnauthorized {
		token, tokenErr := bearer(ctx, header.Get("WWW-Authenticate"),
			registryUsername, registryPassword)
		if tokenErr != nil {
			return "", fmt.Errorf("read %s: %w", tag, tokenErr)
		}

		if status, header, err = head(ctx, manifest, "Bearer "+token); err != nil {
			return "", err
		}
	}

	switch status {
	case http.StatusOK:
		if digest := header.Get("Docker-Content-Digest"); digest != "" {
			return digest, nil
		}

		return "", fmt.Errorf("read %s: the registry gave no digest", tag)
	case http.StatusNotFound:
		return "", nil
	}

	return "", fmt.Errorf("read %s: %d %s", tag, status, http.StatusText(status))
}

// head sends a HEAD request for the manifest at its URL, manifest, with
// authorization when it is not "", and returns the response's status and
// header.
func head(ctx context.Context, manifest, authorization string) (int, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, manifest, http.NoBody)
	if err != nil {
		return 0, nil, err
	}

	req.Header.Set("Accept", manifestTypes)

	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}

	resp, err := khcore.RetryClient.Do(req)
	if err != nil {
		return 0, nil, err
	}

	defer func() { _ = resp.Body.Close() }()

	return resp.StatusCode, resp.Header, nil
}

// bearer returns a token from the realm a Bearer challenge names, for the
// service and scope it names, as registryUsername when registryPassword is
// given.
func bearer(
	ctx context.Context, header, registryUsername string, registryPassword *dagger.Secret,
) (string, error) {
	scheme, params, _ := strings.Cut(header, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return "", fmt.Errorf("the registry asks for %q, not a bearer token", scheme)
	}

	p := map[string]string{}
	for _, m := range challenge.FindAllStringSubmatch(params, -1) {
		p[m[1]] = m[2]
	}

	if p["realm"] == "" {
		return "", errors.New("the registry's challenge names no realm")
	}

	query := url.Values{}

	for _, k := range []string{"service", "scope"} {
		if p[k] != "" {
			query.Set(k, p[k])
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		p["realm"]+"?"+query.Encode(), http.NoBody)
	if err != nil {
		return "", err
	}

	if registryPassword != nil {
		password, passwordErr := registryPassword.Plaintext(ctx)
		if passwordErr != nil {
			return "", passwordErr
		}

		req.SetBasicAuth(registryUsername, password)
	}

	resp, err := khcore.RetryClient.Do(req)
	if err != nil {
		return "", err
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get a token: %s", resp.Status)
	}

	var t struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&t); err != nil {
		return "", fmt.Errorf("read the token: %w", err)
	}

	if token := cmp.Or(t.Token, t.AccessToken); token != "" {
		return token, nil
	}

	return "", errors.New("the registry gave no token")
}
