// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/go/pkg/roots"
	treedirectory "github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree/directory"

	"dagger/renovate/internal/dagger"
)

const (
	// configFile is where the configuration of Renovate's own is, which it takes no other
	// repository's word for, and certificatesDir where that reads the root certificates.
	configFile      = "/etc/renovate/config.js"
	certificatesDir = "/etc/renovate/certs.d"
	// rootFile is what the root certificates of a host are in, in its folder.
	rootFile = "ca.crt"
)

// trusting is the configuration that has Renovate trust the root certificates of each folder
// of certificatesDir for the host that it names. Renovate trusts those a rule names and no
// other, so each has the usual ones too: a registry may redirect to a public host. Together
// they are longer than a variable of the environment may be, which the other rules are in.
//
// It is the same whatever it reads, and takes nothing it reads as code.
const trusting = `"use strict";

const { readFileSync, readdirSync } = require("node:fs");
const { rootCertificates } = require("node:tls");

const folders = "` + certificatesDir + `";

module.exports = {
  hostRules: readdirSync(folders).map((host) => ({
    matchHost: new URL("https://" + host + "/").href,
    httpsCertificateAuthority: [
      ...rootCertificates,
      readFileSync(folders + "/" + host + "/` + rootFile + `", "utf8"),
    ].join("\n"),
  })),
};
`

// WithRegistryCertificates returns a Renovate that trusts the root certificates of
// registries whose own no public authority signed, and no others it was given before.
//
// Each counts for the one host that its folder names, beside the public ones, and for a host
// that a registry there redirects to, since Renovate asks both by one rule. A registry that
// has another host issue its tokens needs a folder for that host too. Git reads none of them.
// A registry whose certificate is refused has no result, and Renovate's log says why, for
// debugging.
func (m *Renovate) WithRegistryCertificates(
	ctx context.Context,
	// The certificates, laid out as Docker's certs.d: a folder for each host, with its port
	// if it has one, as registry.example.com:5000/ca.crt. A client's is refused.
	certificates *dagger.Directory,
) (*Renovate, error) {
	trusted, err := roots.Read(ctx, treedirectory.Tree{Directory: certificates})
	if err != nil {
		return nil, err
	}

	folders := core.NewDirectory()
	for host, pem := range trusted.ByHost() {
		folders = folders.WithNewFile(host+"/"+rootFile, pem)
	}

	out := *m
	out.Ctr = m.Ctr.
		WithMountedDirectory(certificatesDir, folders).
		WithNewFile(configFile, trusting).
		WithEnvVariable("RENOVATE_CONFIG_FILE", configFile)

	return &out, nil
}
