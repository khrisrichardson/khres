// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package compat asks a Talos release which Kubernetes versions it supports, with
// Talos's own compatibility package, and which images a node of it runs at the
// Kubernetes version, with Talos's own configuration generator, so nothing here
// restates either.
//
// Each question is a small program built inside Talos's machinery module at the
// Talos tag in question, the module that holds the answer for that release.
package compat

import (
	"fmt"
	"strings"

	"golang.org/x/mod/semver"
)

const (
	// Repo is the Talos repository.
	Repo = "https://github.com/siderolabs/talos"
	// Machinery is the module of Repo whose packages answer.
	Machinery = "pkg/machinery"
	// Dir is where a program is written inside Machinery to be built.
	Dir = "cmd/kubernetes-compat"
)

// CheckProgram exits non-zero, with Talos's own explanation, when Kubernetes
// version os.Args[2] is not supported by Talos version os.Args[1].
const CheckProgram = `package main

import (
	"fmt"
	"os"

	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/compatibility"
)

func main() {
	talos, err := compatibility.ParseTalosVersion(&machine.VersionInfo{Tag: os.Args[1]})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Talos version:", err)
		os.Exit(1)
	}
	kubernetes, err := compatibility.ParseKubernetesVersion(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, "Kubernetes version:", err)
		os.Exit(1)
	}
	if err := kubernetes.SupportedWith(talos); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
`

// KubernetesProgram returns a program that answers, for Talos release tag, what
// it says of Kubernetes. Its first line is the oldest Kubernetes version the
// release supports and the bound its newest stays below, as Talos compares
// them: the version core only, from the release's own compatibility package,
// such as talos114 for v1.14.7. Each line after it is an image a node of the
// release runs at the Kubernetes version, such as
// registry.k8s.io/kube-apiserver: the images Talos's own configuration
// generator tags with the release's default Kubernetes version, for a control
// plane node and a worker, so an image Talos adds is found without a list here.
func KubernetesProgram(tag string) (string, error) {
	if !semver.IsValid(tag) {
		return "", fmt.Errorf("tag %q of Talos is not a SemVer version", tag)
	}

	majorMinor := strings.TrimPrefix(semver.MajorMinor(tag), "v")
	pkg := "talos" + strings.ReplaceAll(majorMinor, ".", "")

	return `package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"

	release "github.com/siderolabs/talos/pkg/machinery/compatibility/` + pkg + `"
	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	"github.com/siderolabs/talos/pkg/machinery/config/generate"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

func main() {
	fmt.Println(release.MinimumKubernetesVersion, release.MaximumKubernetesVersion)

	version := constants.DefaultKubernetesVersion
	tagged := regexp.MustCompile("([^\\s\"']+):v" + regexp.QuoteMeta(version) +
		"(?:[^0-9A-Za-z.+-]|$)")
	in, err := generate.NewInput("talos-default", "https://127.0.0.1:6443", version)
	if err != nil {
		fmt.Fprintln(os.Stderr, "generate:", err)
		os.Exit(1)
	}
	var images []string
	for _, t := range []machine.Type{machine.TypeControlPlane, machine.TypeWorker} {
		cfg, err := in.Config(t)
		if err != nil {
			fmt.Fprintln(os.Stderr, "generate:", err)
			os.Exit(1)
		}
		out, err := cfg.EncodeBytes(encoder.WithComments(encoder.CommentsDisabled))
		if err != nil {
			fmt.Fprintln(os.Stderr, "encode:", err)
			os.Exit(1)
		}
		for _, m := range tagged.FindAllStringSubmatch(string(out), -1) {
			if !slices.Contains(images, m[1]) {
				images = append(images, m[1])
			}
		}
	}
	slices.Sort(images)
	for _, image := range images {
		fmt.Println(image)
	}
}
`, nil
}
