// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Command transform is the KRM function that keeps crate version pins current. With a
// directory argument it updates that package in place; without one it reads a ResourceList
// on stdin and writes it to stdout, as kustomize and kpt run it.
package main

import (
	"k8s.io/klog/v2"

	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/rust-lang/cargo/internal/transform"
)

func main() {
	if err := krm.Main(transform.NewKind()); err != nil {
		klog.Exit(err)
	}
}
