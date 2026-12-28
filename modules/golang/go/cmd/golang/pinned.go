// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

const (
	goPin = "1.27.5-r0" // pin: pkg:apk/wolfi/go-1.27
	// git, which the go command runs for VCS stamping and direct module fetches. gcc
	// and the glibc headers, for the race detector's cgo, come with the wolfi
	// module's build-base layer.
	gitPin = "2.98.0-r0" // pin: pkg:apk/wolfi/git
)
