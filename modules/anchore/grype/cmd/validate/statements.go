// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/owenrumney/go-sarif/v3/pkg/report/v210/sarif"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/modules/golang/vuln/pkg/vex"

	"dagger/grype-validate/internal/dagger/clients/govulncheck"
	"dagger/grype-validate/internal/dagger/clients/kustomize"
)

// statementsPath is where the statements about an image's packages are mounted for
// grype to read.
const statementsPath = "/vex.json"

// statementApplied names the note a receipt has for each vulnerability that a
// statement kept from being a finding.
const statementApplied = "statement-applied"

// errNoEntrypoint is why a check could not run for an image that runs no binary.
var errNoEntrypoint = errors.New("its image has no entrypoint")

// statements returns govulncheck's statements about the function's binary, as an
// OpenVEX document of the packages that sbom, the SBOM of f's image, lists. They say
// which known vulnerabilities the binary holds and never reaches. They are for this
// one scan, as vex.AboutPackages says, and go no further.
func statements(
	ctx context.Context, f *kustomize.KustomizeKrmFunction, sbom string, now time.Time,
) (string, error) {
	const binary = "/binary"

	// The entrypoint is where the image holds the binary.
	entrypoint, err := f.Container().Entrypoint(ctx)
	if err != nil {
		return "", err
	}

	if len(entrypoint) == 0 {
		return "", errNoEntrypoint
	}

	// It asks for Go's newest database, so Dagger may not give a later day this one's
	// result.
	stated, err := govulncheck.New().Ctr().
		WithEnvVariable("SCANNED_ON", now.UTC().Format(time.DateOnly)).
		WithMountedFile(binary, f.Binary()).
		WithExec([]string{"-mode", "binary", "-format", "openvex", binary},
			core.ContainerWithExecOpts{UseEntrypoint: true}).
		Stdout(ctx)
	if err != nil {
		return "", fmt.Errorf("govulncheck: %w", err)
	}

	about, err := vex.AboutPackages([]byte(stated), []byte(sbom), entrypoint[0])

	return string(about), err
}

// aliasesIn returns, for each vulnerability that document, grype's JSON of a run, reports,
// the other IDs that grype's database relates to it.
func aliasesIn(document string) (map[string][]string, error) {
	var found struct {
		Matches []struct {
			Vulnerability struct {
				ID string `json:"id"`
			} `json:"vulnerability"`
			Related []struct {
				ID string `json:"id"`
			} `json:"relatedVulnerabilities"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(document), &found); err != nil {
		return nil, fmt.Errorf("read what grype found: %w", err)
	}

	aliases := make(map[string][]string, len(found.Matches))

	for _, match := range found.Matches {
		for _, related := range match.Related {
			id := match.Vulnerability.ID
			aliases[id] = append(aliases[id], related.ID)
		}
	}

	return aliases, nil
}

// noteStatements notes on run each vulnerability that scan, grype's run, left out for a
// statement, by its ID, the package it is in and what the statement says, so that a
// pass shows what it rests on.
func noteStatements(run *sarif.Run, scan *imageScan) error {
	var document struct {
		Ignored []struct {
			Vulnerability struct {
				ID string `json:"id"`
			} `json:"vulnerability"`
			Artifact struct {
				PURL string `json:"purl"`
			} `json:"artifact"`
			Rules []struct {
				Namespace string `json:"namespace"`
				Status    string `json:"vex-status"`
			} `json:"appliedIgnoreRules"`
		} `json:"ignoredMatches"`
	}
	if err := json.Unmarshal([]byte(scan.document), &document); err != nil {
		return fmt.Errorf("read what grype left out: %w", err)
	}

	for _, ignored := range document.Ignored {
		for _, rule := range ignored.Rules {
			// The others are grype's own, such as one without a fix.
			if rule.Namespace != "vex" {
				continue
			}

			run.Invocations[0].AddToolExecutionNotification(sarif.NewNotification().
				WithLevel("note").
				WithDescriptor(sarif.NewReportingDescriptorReference().WithID(statementApplied)).
				WithMessage(sarif.NewTextMessage(fmt.Sprintf("%s in %s: govulncheck states %s",
					ignored.Vulnerability.ID, ignored.Artifact.PURL, rule.Status))))
		}
	}

	return nil
}
