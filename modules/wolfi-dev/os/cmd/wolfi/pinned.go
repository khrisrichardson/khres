// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

const (
	wolfiBasePin = "latest@sha256:b21adfae7b9dbb0d111b082ad484b38ec007d86b3bdc5b67b2bdeafbeebb82d1" // pin: pkg:oci/wolfi-base?repository_url=cgr.dev/chainguard/wolfi-base

	// Wolfi's C toolchain (gcc, the glibc headers, binutils, make), the layer every
	// toolchain that compiles C builds on.
	buildBasePin = "1-r11" // pin: pkg:apk/wolfi/build-base
)
