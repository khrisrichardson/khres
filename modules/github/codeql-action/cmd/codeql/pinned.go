// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

const (
	// The bundles of one release, each at its SHA-256.
	actionsPin = "codeql-bundle-v2.27.7@sha256:c6adcfa0f826514a1540ab4b04a0e0f9ce5a8a202f4de239469e89f1bc1a773e" // pin: pkg:github/github/codeql-action?file_name=codeql-bundle-actions-linux64.tar.zst
	goPin      = "codeql-bundle-v2.27.7@sha256:2061b1a25d8584518de74adc79b5e37c60a68da2c428428596fd8c2784bcb168" // pin: pkg:github/github/codeql-action?file_name=codeql-bundle-go-linux64.tar.zst
	// zstd, to unpack a bundle, which Wolfi's tar cannot read.
	zstdPin = "1.6.0-r0" // pin: pkg:apk/wolfi/zstd
)
