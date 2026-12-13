// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Command transform is the KRM function that keeps CodeRabbit CLI release pins
// current: the version and the sha256 digest of an archive, read from where
// CodeRabbit serves its releases. With a directory argument it updates that
// package in place; without one it reads a ResourceList on stdin and writes it to
// stdout, as kustomize and kpt run it.
package main

import (
	"k8s.io/klog/v2"

	"github.com/khrisrichardson/khres/toolchains/coderabbitai/coderabbit/internal/transform"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
)

func main() {
	if err := krm.Main(transform.NewKind()); err != nil {
		klog.Exit(err)
	}
}
