// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/dagger/module"
	"github.com/khrisrichardson/khres/modules/golang/go/pkg/fetch"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
)

// Rules of the results Signatures finds.
const (
	// ruleNoRule is an image, release asset or archive no rule governs.
	ruleNoRule = "no-rule-governs"
	// ruleNoDigest is an image pinned by no digest, so its pin is not
	// immutable.
	ruleNoDigest = "pin-has-no-digest"
	// ruleRejects is a pin or a node's image the rule that governs it denies,
	// or whose signature does not verify against it.
	ruleRejects = "rule-rejects"
	// ruleArchiveSkip is a release archive whose rule does not skip it,
	// though its host publishes no Sigstore bundle beside it.
	ruleArchiveSkip = "archive-rule-does-not-skip"
)

// A finding is what Signatures found by rule, at uri: a package URL, a URL,
// or a file of the workspace.
type finding struct {
	uri, rule, message string
}

// An input is something Signatures verified, by what it is.
type input struct {
	kind outcome.Kind
	uri  string
}

// A noRuleError says that no rule governs what was verified.
type noRuleError struct {
	message string
}

// Error returns e's message.
func (e noRuleError) Error() string { return e.message }

// errTrustedRoot marks a failure to fetch Sigstore's trusted root.
var errTrustedRoot = errors.New("fetch Sigstore's trusted root")

// keep returns the error of the receipt of check, which judges by this
// module's own code: fill fills the run, and its error is why it could not run.
func keep(ctx context.Context, check string, fill func(run *sarif.Run) error) error {
	version, err := module.Version(ctx)
	run := outcome.NewRun(check, version)

	if err == nil {
		err = fill(run)
	}

	if err != nil {
		// A guard's error path is never a pass: what failed is why it could
		// not run, and the receipt says so.
		outcome.Failed(run, declaration.Explain(err))
	}

	outcome.Record(ctx, run)

	return outcome.Err(run)
}

// judge fills run with found, what Signatures found, a result each, at its uri.
func judge(run *sarif.Run, found []finding) {
	run.Results = []*sarif.Result{}

	for _, f := range found {
		run.Results = append(run.Results, sarif.NewRuleResult(f.rule).
			WithMessage(sarif.NewTextMessage(f.message)).
			WithLocations([]*sarif.Location{sarif.NewLocationWithPhysicalLocation(
				sarif.NewPhysicalLocation().
					WithArtifactLocation(sarif.NewSimpleArtifactLocation(f.uri)))}))
	}

	run.Invocations[0].WithExecutionSuccessful(true)
}

// unreachable reports whether err holds, among all it joins and wraps, a host
// that could not be reached, a registry, a release's host or Sigstore's trusted
// root; a release's host that failed to answer, with a server error; or a
// registry that answered with any error but that it has no such thing. Each is a
// verification that could not run, not one that failed: a registry that refuses
// to say, by a rate limit or for want of a login, may hold the very signature
// that was asked for. A release's host that refuses is a finding.
func unreachable(err error) bool {
	var (
		unanswered net.Error
		joined     interface{ Unwrap() []error }
		status     *fetch.StatusError
		registry   *transport.Error
	)

	switch {
	case errors.Is(err, errTrustedRoot), errors.As(err, &unanswered):
		return true
	case errors.As(err, &joined):
		// errors.As finds only the first of a kind, and it takes any one of these.
		return slices.ContainsFunc(joined.Unwrap(), unreachable)
	case errors.As(err, &status):
		return status.ServerError()
	case errors.As(err, &registry):
		return registry.StatusCode != http.StatusNotFound
	default:
		return false
	}
}

// sorted returns what verifying something at uri returned as a finding at
// uri: nothing for nil, by ruleNoRule when no rule governs it, and by
// otherwise when the rule that governs it rejects it. An unreachable host is
// why the check could not run, its error.
func sorted(uri, otherwise string, err error) ([]finding, error) {
	var none noRuleError

	switch {
	case err == nil:
		return nil, nil
	case unreachable(err):
		return nil, err
	case errors.As(err, &none):
		return []finding{{uri, ruleNoRule, err.Error()}}, nil
	}

	return []finding{{uri, otherwise, err.Error()}}, nil
}

// imagePURL returns the package URL of image, a repository, at the digest of
// ref, its reference by digest, or with no version when ref is "", as the
// purl spec writes an OCI image: pkg:oci/<name>@<digest>?repository_url=<repository>.
func imagePURL(image, ref string) string {
	purl := "pkg:oci/" + path.Base(image)
	if _, digest, ok := strings.Cut(ref, "@"); ok {
		purl += "@" + digest
	}

	return purl + "?repository_url=" + image
}
