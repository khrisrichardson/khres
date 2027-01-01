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
	"iter"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
)

const (
	// Repo is the Talos repository.
	Repo = "https://github.com/siderolabs/talos"
	// Machinery is the module of Repo whose packages answer.
	Machinery = "pkg/machinery"
	// Dir is where a program is written inside Machinery to be built.
	Dir = "cmd/kubernetes-compat"
	// Image is the repository of the Talos image, and the setter that pins it.
	Image = "ghcr.io/siderolabs/talos"
	// TalosctlPackage is the setter of talosctl's Wolfi package, whose versions
	// are Talos's own.
	TalosctlPackage = hosts.WolfiRepository + "?name=talosctl"

	// installer is the repository of the image that installs Talos, and factory starts
	// those of the images Image Factory builds.
	installer = "ghcr.io/siderolabs/installer"
	factory   = "factory.talos.dev/"
)

// Releases returns the Talos releases that pins, each a setter and the version
// it pins, name, sorted and each once: the tags of the Talos repository, as
// clusters and a talosctl built from source pin it, or, where there are none,
// the release of the talosctl binary they pin. So the releases stay known when
// talosctl moves between a binary and a build from source.
func Releases(pins iter.Seq2[string, string]) []string {
	var tags, binaries []string

	for setter, version := range pins {
		if setter == Repo+".git" {
			tags = append(tags, version)
		} else if release, ok := Talosctl(setter, version); ok {
			binaries = append(binaries, release)
		}
	}

	if len(tags) == 0 {
		tags = binaries
	}

	slices.Sort(tags)

	return slices.Compact(tags)
}

// Talosctl returns the Talos release of the talosctl binary that setter pins at
// version: a file of the Talos repository's releases, or Wolfi's package, whose
// 1.14.8-r0 is v1.14.8. It is false for any other setter.
func Talosctl(setter, version string) (release string, ok bool) {
	switch {
	case strings.HasPrefix(setter, Repo+"/releases/"):
		return version, true
	case setter == TalosctlPackage:
		upstream, _, _ := strings.Cut(version, "-r")

		return "v" + upstream, true
	default:
		return "", false
	}
}

// Runs returns the Talos release that setter pins at version, as the files of a cluster
// name the Talos it runs: by a tag of the Talos repository, talosctl's binary, or an image
// a machine boots or installs, Talos's own or one Image Factory builds. It is false for any
// other setter.
func Runs(setter, version string) (release string, ok bool) {
	switch {
	case setter == Repo+".git", setter == Image, setter == installer,
		strings.HasPrefix(setter, factory):
		return version, true
	default:
		return Talosctl(setter, version)
	}
}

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
