// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package outcome

import (
	"slices"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"
)

// Examined is the property of an artifact that says how the run knows its tool
// examined it, Reported or Given. A reader counts as examined only the
// artifacts that have it: SARIF lets a run list others.
const Examined = "examined"

// The values of Examined.
const (
	// ExaminedReported is an input the tool's own output names.
	ExaminedReported = "reported"
	// ExaminedGiven is an input the tool was handed, and does not say whether
	// it read.
	ExaminedGiven = "given"
)

// kindProperty is the property of an artifact that says what it is, when it is
// neither a file nor a directory.
const kindProperty = "kind"

// Kind is what an input is.
type Kind string

// The kinds of input. A file or a directory is named by its path from the
// workspace's root. SARIF takes an artifact for a file and has a role for a
// directory, so the others say what they are in a property.
const (
	KindFile      Kind = "file"
	KindDirectory Kind = "directory"
	// KindGoPackage is a Go package, named by its import path.
	KindGoPackage Kind = "go-package"
	// KindGitCommits are the commits of a range, or one commit, named git: and the
	// range or the commit.
	KindGitCommits Kind = "git-commits"
	// KindContainerImage is a container image.
	KindContainerImage Kind = "container-image"
	// KindPackage is a package, named by its package URL.
	KindPackage Kind = "package"
	// KindDownload is what a host serves, named by its URL.
	KindDownload Kind = "download"
	// KindGitRefs are the refs of a repository, named by the namespace they are
	// in, as refs/tags.
	KindGitRefs Kind = "git-refs"
	// KindDaggerFunction is a function of a Dagger module that the check called,
	// or the service it returned, named by its DAG link.
	KindDaggerFunction Kind = "dagger-function"
)

// The roles SARIF gives an artifact (§3.24.6): one the tool was instructed to
// scan, which does not say that it did, and one that is a directory.
const (
	targetRole    = "analysisTarget"
	directoryRole = "directory"
)

// Given lists in run each of names, inputs of kind, as one its tool was handed.
// It is for a tool that does not say what it read: one that skips an input
// without a word leaves it listed all the same. An input that was only within
// the tool's reach, as each file of a directory it searches for its own, was not
// handed to it: list one with the run's AddDistinctArtifact, or not at all.
func Given(run *sarif.Run, kind Kind, names ...string) {
	for _, n := range names {
		artifact := examined(run, kind, n, ExaminedGiven)
		if !slices.Contains(artifact.Roles, targetRole) {
			artifact.AddRole(targetRole)
		}
	}
}

// Reported lists in run each of names, inputs of kind, as one its tool's own
// output names. The names come from that output, never from what the check asked
// for, or an input the tool skipped would look examined.
//
// A check that judges by its own code is its own tool. It names each input it
// read and judged, never the list it set out to read.
func Reported(run *sarif.Run, kind Kind, names ...string) {
	for _, n := range names {
		examined(run, kind, n, ExaminedReported)
	}
}

// examined returns the artifact of run at uri, an input of kind, which it adds
// when run has none, with how as its Examined property.
func examined(run *sarif.Run, kind Kind, uri, how string) *sarif.Artifact {
	artifact := run.AddDistinctArtifact(uri)

	if artifact.Properties == nil {
		artifact.Properties = sarif.NewPropertyBag()
	}

	artifact.Properties.Add(Examined, how)

	if kind == KindDirectory && !slices.Contains(artifact.Roles, directoryRole) {
		artifact.AddRole(directoryRole)
	}

	if kind != KindFile && kind != KindDirectory {
		artifact.Properties.Add(kindProperty, string(kind))
	}

	return artifact
}
