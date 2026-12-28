// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

const (
	wolfiBasePin = "latest@sha256:0832f44406b8c9adac5783a829e2cae1daa7a7f32f56e61135f13151995385fc" // pin: pkg:oci/wolfi-base?repository_url=cgr.dev/chainguard/wolfi-base

	// Wolfi's C toolchain (gcc, the glibc headers, binutils, make), the layer every
	// toolchain that compiles C builds on.
	buildBasePin = "1-r11" // pin: pkg:apk/wolfi/build-base
)
