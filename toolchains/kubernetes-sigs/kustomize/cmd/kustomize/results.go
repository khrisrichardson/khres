// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"net/url"
	"strings"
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
	// it: newest, floor, vulnerability, follows or held-floor. Empty for a
	// result that is not about a pin.
	Reason string `json:"reason"`
	// Detail says more of Reason, such as which release the floor passed over.
	Detail string `json:"detail"`
	// Source is the source whose pins moved or held, as their setters name it.
	Source string `json:"source"`
	// Version is what the pin moved to, empty when it held.
	Version string `json:"version"`
}

// ResultSummary counts and lists the results of a KRM function run.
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
		case "error":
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
