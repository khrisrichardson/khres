// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"strings"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
)

// signaturesCheck is the check that Planted controls, by DAG link.
const signaturesCheck = "dag://#CosignValidate.signatures"

const (
	// plantedImage is an image Sidero Labs signed keylessly, and plantedRef a release of
	// it, which never needs to move: its digest fixes what was signed.
	plantedImage  = "ghcr.io/siderolabs/talos"
	plantedRef    = plantedImage + plantedDigest
	plantedDigest = "@sha256:07e884678628418eb209d0345b7163bc71613cfc174ee3efd0fa36ba3608373d"
	// plantedSigner matches who signed it, and plantedStranger no one who did.
	plantedSigner   = `^releasemgr-svc@talos-production\.iam\.gserviceaccount\.com$|@siderolabs\.com$`
	plantedStranger = `^planted@example\.com$`
	// plantedFile is where a file outside GitHub's releases is said to be. Nothing reads it.
	plantedFile = "https://planted.example.com/tool.zip"
)

// Planted fails when a check of this module misses a planted problem.
//
// It fails too when one reports a planted input with no problem, or passes one it
// cannot judge.
//
// A change to how signatures are read or a rule is matched could have the check
// accept any image, which reads as pins that are all signed. So this runs it over
// planted workspaces that pin one released image, which is signed: under a rule
// that names another signer, under one that names its own, beside a file that no rule
// governs, and with an image written as no rule can govern it or with nothing pinned,
// which must end could not run. It does not read the workspace, so it says nothing
// of whom the workspace's own rules name.
//
// It asks the image's registry for its signature and Sigstore for its trusted root,
// as the check does, so it fails too when either cannot be reached.
//
// Its receipt examines each check, and finds each control that did not end as it
// must.
// +check
func (v *CosignValidate) Planted(ctx context.Context) error {
	version, err := module.Version(ctx)

	return control.Check(ctx, "cosign-validate planted", version, err, v.controls()...)
}

// controls returns the controls of each check of this module.
func (v *CosignValidate) controls() []control.Control {
	on := func(dir *core.Directory) func(context.Context) error {
		return func(ctx context.Context) error { return v.Signatures(ctx, dir.AsWorkspace()) }
	}
	examined := imagePURL(plantedImage, plantedRef)

	return []control.Control{
		{
			Check: signaturesCheck, Input: "an image its rule says another signs",
			Want: outcome.Findings, At: examined, Says: ruleRejects,
			Run: on(pinnedBy(plantedStranger)),
		},
		{
			Check: signaturesCheck, Input: "an image signed by whom its rule names",
			Want: outcome.Clean, At: examined,
			Run: on(pinnedBy(plantedSigner)),
		},
		{
			Check: signaturesCheck, Input: "a file outside GitHub that no rule governs",
			Want: outcome.Findings, At: plantedFile, Says: ruleNoRule,
			Run: on(pinnedBy(plantedSigner).WithNewFile("file.yaml", plantedFilePin)),
		},
		{
			Check: signaturesCheck, Input: "an image whose purl says no registry",
			Want: outcome.CouldNotRun, Says: "pkg:docker/library/planted says no registry",
			Run: on(pinnedBy(plantedSigner).WithNewFile("docker.yaml", "PLANTED: v1"+
				plantedDigest+marks+"pkg:docker/library/planted\n")),
		},
		{
			Check: signaturesCheck, Input: "a workspace that pins a file and no image",
			Want: outcome.Clean, At: plantedFile,
			Run: on(core.NewDirectory().WithNewFile("file.yaml", plantedFilePin).
				WithNewFile("policy.yaml", "apiVersion: "+policy.APIVersion+"\nkind: "+policy.Kind+
					"\nrules:\n- image: "+strings.TrimPrefix(plantedFile, "https://")+
					"\n  skip: true\n")),
		},
		{
			Check: signaturesCheck, Input: "a workspace that pins nothing",
			Want: outcome.CouldNotRun, Says: "no image or file is pinned",
			Run: on(core.NewDirectory().WithNewFile("planted.yaml", "planted: true\n")),
		},
	}
}

// marks starts the comment of a pin. It is written in two parts, so that no search
// for this repository's own pins takes a planted one for one of them.
const marks = " # " + "pin: "

// plantedFilePin is a file that pins plantedFile by the digest of plantedRef.
const plantedFilePin = "PLANTED: v1" + plantedDigest + marks +
	"pkg:generic/tool.zip?download_url=" + plantedFile + "\n"

// pinnedBy returns a workspace that pins plantedRef, with a rule that who, a
// regular expression, matches its signer.
func pinnedBy(who string) *core.Directory {
	const marker = marks + "pkg:oci/talos?repository_url=" + plantedImage +
		" # " + "kpt-set: ${" + plantedImage + "}\n"

	return core.NewDirectory().
		WithNewFile("env.yaml", "PLANTED: v1.15.0"+plantedDigest+marker).
		WithNewFile("policy.yaml", "apiVersion: "+policy.APIVersion+"\nkind: "+policy.Kind+
			"\nrules:\n- image: "+plantedImage+"\n  keyless:\n"+
			"    issuer: https://accounts.google.com\n    subjectRegex: "+who+"\n")
}
