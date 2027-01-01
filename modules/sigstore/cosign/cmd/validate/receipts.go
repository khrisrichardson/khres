// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	"github.com/khrisrichardson/khres/modules/sigstore/cosign/pkg/policy"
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
	// ruleArchiveSkip is a file outside GitHub's releases whose rule does not
	// skip it, though no Sigstore bundle is looked for beside it.
	ruleArchiveSkip = "archive-rule-does-not-skip"
	// ruleNoPolicy is a node that names images and has no rule for any.
	ruleNoPolicy = "node-has-no-policy"
)

// A finding is what Signatures found by rule, at uri: a package URL, a URL,
// or a file of the workspace.
type finding struct {
	uri, rule, message string
}

// An input is something Signatures verified, by what it is, or, with the policy files that skip
// it, something it took as it is pinned.
type input struct {
	kind      outcome.Kind
	uri       string
	skippedBy []string
}

// A noRuleError says that no rule governs what was verified.
type noRuleError struct {
	message string
}

// Error returns e's message.
func (e noRuleError) Error() string { return e.message }

// errTrustedRoot marks a failure to fetch Sigstore's trusted root.
var errTrustedRoot = errors.New("fetch Sigstore's trusted root")

// receipt returns the receipt of check, which judges by this module's own code:
// fill fills the run, and its error is why it could not run.
func receipt(ctx context.Context, check string, fill func(run *sarif.Run) error) *sarif.Run {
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

	return run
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

// note adds notes to run. When a rule skips some of pinned, one says how many are held to a
// signature, and one for each that isn't names it and the policy file that skips it. One for each
// of nodes that names images says how many of them its policy holds to a signature, and one for
// each of unkept how many of its rules match no pin, and the comment that has them dropped.
func note(run *sarif.Run, pinned []input, nodes []node, unkept []idle) {
	add := func(id, message string) {
		run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().WithLevel("note").
			WithDescriptor(sarif.NewReportingDescriptorReference().WithID(id)).
			WithMessage(sarif.NewTextMessage(message)))
	}

	skipped := slices.DeleteFunc(slices.Clone(pinned), func(p input) bool {
		return len(p.skippedBy) == 0
	})
	if len(skipped) > 0 {
		add("pins-held", fmt.Sprintf("%d of %d pins are held to a signature",
			len(pinned)-len(skipped), len(pinned)))
	}

	for _, p := range skipped {
		add("pin-skipped", fmt.Sprintf("%s: no signature is asked for, by a rule of %s",
			p.uri, strings.Join(p.skippedBy, " and ")))
	}

	for _, n := range nodes {
		if n.images == 0 {
			continue
		}

		add("images-held", fmt.Sprintf(
			"%s: %d of %d images are held to a signature", n.file, n.held, n.images))
	}

	for _, u := range unkept {
		add("rules-unused", fmt.Sprintf("%s: %d of its rules match no pin here, and stay: "+
			"they are dropped once the comment at the top of the file has the line %q",
			u.file, u.rules, policy.KeptLine))
	}
}

// unreachable reports whether err holds, among all it joins and wraps, a host
// that could not be reached, a registry, a release's host or Sigstore's trusted
// root, or that answered with any error but that it has no such thing, or whose
// answer was cut short. Each is a verification that could not run, not one that
// failed: a host that refuses to say, by a rate limit or for want of a login, may
// hold the very signature that was asked for.
func unreachable(err error) bool {
	var (
		unanswered net.Error
		joined     interface{ Unwrap() []error }
		status     *fetch.StatusError
		registry   *transport.Error
	)

	switch {
	case errors.Is(err, errTrustedRoot), errors.Is(err, io.ErrUnexpectedEOF),
		errors.As(err, &unanswered), errors.As(err, &status):
		return true
	case errors.As(err, &joined):
		// errors.As finds only the first of a kind, and it takes any one of these.
		return slices.ContainsFunc(joined.Unwrap(), unreachable)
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
