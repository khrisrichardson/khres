// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"net/url"
	"strings"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
)

// ANSI escape sequences for the terminal summary.
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
	colorBold   = "\033[1m"
)

// maxColumnWidth caps the width of the path and repository columns.
const maxColumnWidth = 50

// ResourceRef identifies the resource a result refers to.
type ResourceRef struct {
	Name      string `json:"name"                yaml:"name"`
	Namespace string `json:"namespace,omitempty" yaml:"namespace,omitempty"`
}

// Result is one KRM framework result.
type Result struct {
	Message     string      `json:"message"`
	Severity    string      `json:"severity"`
	File        string      `json:"file"`
	URL         string      `json:"url"`
	ResourceRef ResourceRef `json:"resourceRef"`
	// Reason says why a pin moved or held, as a pin transformer's engine tags
	// it: newest, floor, vulnerability, follows, held-floor, held-undated,
	// held-policy or held-all-withdrawn, current for a pin that stays where it is, or
	// unreadable for one nothing could be learned of. Empty for a result that is not
	// about a pin.
	Reason string `json:"reason"`
	// Detail says more of Reason, such as which release the floor passed over.
	Detail string `json:"detail"`
	// Source is the source of the pins it is about.
	Source string `json:"source"`
	// Setter is the name the setters of those pins give: their source, or the
	// Transformer they name.
	Setter string `json:"setter"`
	// Version is what the pin moved to or is current at, empty when it held.
	Version string `json:"version"`
	// Young is the newest version the release-age floor passed over or, for a pin that
	// is held-policy, the one its update rule does not allow. Published is when it was
	// published, as RFC 3339, empty when that is unknown. Both are empty when there is
	// none.
	Young     string `json:"young"`
	Published string `json:"published"`
}

// severityError is the Severity of a result that fails its run.
const severityError = string(framework.Error)

// ResultSummary counts and lists the results of a KRM function run. Updated leaves
// out the pins reported current, which nothing changed.
type ResultSummary struct {
	Updated int      `json:"updated"`
	Errors  int      `json:"errors"`
	Results []Result `json:"results"`
}

// Log prints the results as a color-coded table.
func (s *ResultSummary) Log() {
	if len(s.Results) == 0 {
		fmt.Printf("\n%s✨ No changes detected.%s\n\n", colorGreen, colorReset)

		return
	}

	maxPathWidth, maxRepoWidth := 0, 0

	type row struct {
		path string
		repo string
		res  Result
	}

	rows := make([]row, len(s.Results))

	for i := range s.Results {
		res := &s.Results[i]

		displayPath := res.File
		if displayPath == "" {
			displayPath = "global/policy"
		}

		displayRepo := res.ResourceRef.Name
		if displayRepo == "" {
			displayRepo = res.URL
		}

		// Show only owner/repo for URLs.
		if u, err := url.Parse(displayRepo); err == nil && u.Host != "" {
			displayRepo = strings.TrimPrefix(u.Path, "/")
			displayRepo = strings.TrimSuffix(displayRepo, ".git")
		}

		pStr, rStr := fmt.Sprintf("[%s]", displayPath), fmt.Sprintf("[%s]", displayRepo)

		if len(pStr) > maxPathWidth {
			maxPathWidth = len(pStr)
		}

		if len(rStr) > maxRepoWidth {
			maxRepoWidth = len(rStr)
		}

		rows[i] = row{path: pStr, repo: rStr, res: *res}
	}

	if maxPathWidth > maxColumnWidth {
		maxPathWidth = maxColumnWidth
	}

	if maxRepoWidth > maxColumnWidth {
		maxRepoWidth = maxColumnWidth
	}

	fmt.Printf("\n%s--- %sKRM Execution Summary%s %s---%s\n",
		colorBold, colorCyan, colorReset, colorBold, colorReset)

	for i := range rows {
		r := &rows[i]
		icon, color := "✅", colorGreen

		switch r.res.Severity {
		case severityError:
			icon, color = "❌", colorRed
		case "warning":
			icon, color = "⚠️", colorYellow
		}

		fmt.Printf("%s%s %-*s %s %s->%s %-*s %s%s%s%s\n",
			color,
			icon,
			maxPathWidth,
			r.path,
			colorReset,
			colorBold,
			colorReset,
			maxRepoWidth,
			r.repo,
			colorBold,
			colorCyan,
			r.res.Message,
			colorReset,
		)
	}

	fmt.Printf("%s------------------------------%s\n\n", colorBold, colorReset)
}
