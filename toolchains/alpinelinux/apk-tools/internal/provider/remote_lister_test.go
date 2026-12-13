// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"reflect"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/toolchains/alpinelinux/apk-tools/api/v1alpha1"
)

func TestListAlpineWithoutBranchFails(t *testing.T) {
	cfg := &v1alpha1.ApkRepository{Repo: repoMain, Name: pkgGit, Arch: archX8664}
	if _, err := (&RemoteLister{}).List(context.Background(), cfg); err == nil {
		t.Error("List read an Alpine package with no branch")
	}
}

func TestListWithoutArchFails(t *testing.T) {
	cfg := &v1alpha1.ApkRepository{Branch: branchV323, Repo: repoMain, Name: pkgGit}
	if _, err := (&RemoteLister{}).List(context.Background(), cfg); err == nil {
		t.Error("List read an index with no architecture")
	}
}

func TestGetMetadata(t *testing.T) {
	m := &ApkMetadata{
		Version: gitV24710, Arch: archX8664, Branch: branchV323, Name: pkgGit, Repo: repoMain,
	}

	want := map[string]string{
		"?arch": archX8664, "?branch": branchV323, "?name": pkgGit, "?repo": repoMain,
		"?version": gitV24710,
	}
	if got := m.GetMetadata(); !reflect.DeepEqual(got, want) {
		t.Errorf("GetMetadata = %v, want %v", got, want)
	}
}

// Each repository trusts only its own keys, each a PEM public key named as its
// file, which is how an index names the key that signed it.
func TestSigningKeys(t *testing.T) {
	for _, tt := range []struct {
		cfg  *v1alpha1.ApkRepository
		keys int
	}{
		{&v1alpha1.ApkRepository{URL: "https://" + v1alpha1.WolfiHost + "/os"}, 1},
		{&v1alpha1.ApkRepository{Branch: branchV323, Repo: repoMain}, 18},
	} {
		keys, err := signingKeys(tt.cfg)
		if err != nil {
			t.Fatal(err)
		}

		if len(keys) != tt.keys {
			t.Errorf("%+v: %d keys, want %d", tt.cfg, len(keys), tt.keys)
		}

		for name, key := range keys {
			block, _ := pem.Decode(key)
			if !strings.HasSuffix(name, ".rsa.pub") || block == nil || block.Type != "PUBLIC KEY" {
				t.Fatalf("%s is not a PEM public key file", name)
			}

			if _, err := x509.ParsePKIXPublicKey(block.Bytes); err != nil {
				t.Fatalf("%s does not parse: %v", name, err)
			}
		}
	}
}
