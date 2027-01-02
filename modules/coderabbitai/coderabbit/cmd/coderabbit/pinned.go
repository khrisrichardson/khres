// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

const (
	// The archives of one release of the CLI, each at its SHA-256.
	amd64Pin = "1.20261221.1@sha256:a0dcae953eda9c555f9ceba8fc97f2096b51a3bb47d7a8021de07b96867d2dad" // pin: pkg:generic/coderabbit-linux-x64.zip?download_url=https://cli.coderabbit.ai/releases/latest/coderabbit-linux-x64.zip
	arm64Pin = "1.20261221.1@sha256:ce4b2f85f30c948e620c1ab7539ef0094b474073136bc158ad99f3a6950cdfcf" // pin: pkg:generic/coderabbit-linux-arm64.zip?download_url=https://cli.coderabbit.ai/releases/latest/coderabbit-linux-arm64.zip
	// git, for coderabbit to read the changes it reviews.
	gitPin = "2.98.0-r1" // pin: pkg:apk/wolfi/git
)
