// Package main is a Dagger module that runs Renovate, which looks up what is newer
// than the packages a source tree depends on, with no account and no server.
//
// Renovate runs from its own image, pinned in pinned.go, on its local platform: it
// reads the directory it is given and never writes to it.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dagger.io/dagger/core"

	"dagger/renovate/internal/dagger"
)

const (
	// command is the program run.
	command = "renovate"
	// image is Renovate's repository.
	image = "ghcr.io/renovatebot/renovate"
	// mount is where the source directory is mounted, and the working directory, which is
	// the repository of Renovate's local platform.
	mount = "/mnt"
	// reportFile and logFile are where Renovate writes, outside the source.
	reportFile = "/tmp/renovate/report.json"
	logFile    = "/tmp/renovate/log.json"
)

// Renovate runs Renovate on a source directory.
type Renovate struct {
	// The container with Renovate and the source.
	Ctr *dagger.Container

	// +private
	HostRules *dagger.Secret
}

// LookedUp is what one lookup wrote.
type LookedUp struct {
	// Renovate's report.json: each package it read, and the versions newer than it.
	Report *dagger.File
	// Its log, a JSON object a line. The line "Repository finished" has a result when
	// Renovate did not look every package up, as when a registry refused it, and is
	// missing when Renovate did not end by itself.
	Log *dagger.File

	// +private
	Done *dagger.Container
}

// ExitCode returns the code Renovate exited with: 0 when it logged no error.
func (l *LookedUp) ExitCode(ctx context.Context) (int, error) {
	code, err := l.Done.ExitCode(ctx)
	if err != nil {
		return 0, fmt.Errorf("read renovate's exit code: %w", err)
	}

	return code, nil
}

// New returns Renovate with source as the repository it reads.
func New(
	// The source directory, with Renovate's configuration where Renovate looks for a
	// repository's: renovate.json, .github/renovate.json5 and the like.
	source *dagger.Directory,
) *Renovate {
	return &Renovate{Ctr: core.NewContainer().
		From(image+":"+renovatePin).
		WithMountedDirectory(mount, source).
		WithWorkdir(mount)}
}

// Pinned returns the release of Renovate pinned in pinned.go, for a module that must
// build against the same one.
func (*Renovate) Pinned() string {
	tag, _, _ := strings.Cut(renovatePin, "@")

	return tag
}

// WithCtr returns a Renovate running in ctr.
func (*Renovate) WithCtr(ctr *dagger.Container) *Renovate {
	return &Renovate{Ctr: ctr}
}

// WithGitHubToken returns a Renovate that reads GitHub's API with token, since GitHub
// allows 60 reads an hour without one. The token needs no permission.
func (m *Renovate) WithGitHubToken(
	// The token.
	token *dagger.Secret,
) *Renovate {
	out := *m
	out.Ctr = m.Ctr.WithSecretVariable("GITHUB_COM_TOKEN", token)

	return &out
}

// Lookup looks up what is newer than each package Renovate reads in the source.
//
// Renovate exits with 0 when a registry refuses it, and then its report holds no
// package at all. It exits with 1 when it logged an error about one package, as when a Git
// server refuses, and then its report holds the others. So its exit code fails nothing
// here: read the end of its log before the report.
//
// Each session asks anew. Dagger would answer a later one with what an earlier one found,
// since nothing Renovate is given says that a registry has a newer version.
// +cache="session"
func (m *Renovate) Lookup() *LookedUp {
	done := m.Ctr.
		WithEnvVariable("LOG_LEVEL", "info").
		WithEnvVariable("LOG_FORMAT", "json").
		WithEnvVariable("ASKED_AT", time.Now().UTC().Format(time.RFC3339Nano)).
		WithExec([]string{
			command,
			"--platform=local",
			"--dry-run=lookup",
			"--onboarding=false",
			"--report-type=file",
			"--report-path=" + reportFile,
		}, dagger.ContainerWithExecOpts{
			UseEntrypoint: true, RedirectStdout: logFile, Expect: core.ReturnTypeAny,
		})

	return &LookedUp{Report: done.File(reportFile), Log: done.File(logFile), Done: done}
}
