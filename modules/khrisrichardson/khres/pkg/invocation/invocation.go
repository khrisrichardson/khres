// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package invocation holds a check's receipt: what tool ran, what it examined,
// whether it executed successfully, and what it found, modeled on SARIF 2.1.0's
// invocation object and its run's results, with SARIF's own field names.
//
// A check ends in one of three outcomes, and the receipt alone decides which:
// clean, a successful execution that examined at least one input and found
// nothing; findings, a successful execution with results; and could not run,
// anything else. A run that examined nothing, or whose tool names no version,
// could not run, since a pass from it would say nothing. Both findings and
// could not run block; only the receipt tells them apart.
//
// The receipt flattens a SARIF run that has one invocation: the run's tool,
// artifacts and results sit beside the invocation's executionSuccessful.
// SARIF has no count of what a tool examined, since a run's artifacts may
// list only some of them, so the count goes in the invocation's property bag,
// SARIF's extension point (§3.8). Every field maps to SARIF.
package invocation

import (
	"fmt"
	"strings"
)

// Invocation is the receipt of one run of a tool.
type Invocation struct {
	// Tool is the tool that ran, SARIF's run.tool.
	Tool Tool `json:"tool"`
	// ExecutionSuccessful is true when whatever started the tool knows it
	// succeeded, whatever its exit code, SARIF's
	// run.invocations[].executionSuccessful.
	ExecutionSuccessful bool `json:"executionSuccessful"`
	// Properties extend the invocation, SARIF's invocation.properties.
	Properties Properties `json:"properties"`
	// Artifacts are the inputs examined, when they are given, SARIF's
	// run.artifacts. They may be fewer than Properties.Examined, never more.
	Artifacts []Artifact `json:"artifacts,omitempty"`
	// Results are what the tool found, SARIF's run.results.
	Results []Result `json:"results,omitempty"`
}

// Properties is the invocation's property bag, SARIF's extension point for
// what it does not define (§3.8).
type Properties struct {
	// Examined counts the inputs the tool examined: files, packages or
	// whatever its unit is. SARIF has no count of them, since a run's
	// artifacts may list only some, so it is a property, properties.examined.
	Examined int `json:"examined"`
}

// Tool is the analysis tool that ran, SARIF's tool object.
type Tool struct {
	// Driver is the tool's primary executable, SARIF's tool.driver.
	Driver ToolComponent `json:"driver"`
}

// ToolComponent is one component of a tool, SARIF's toolComponent object.
type ToolComponent struct {
	// Name is the component's name, SARIF's toolComponent.name.
	Name string `json:"name"`
	// Version is the component's version in its own format, SARIF's
	// toolComponent.version.
	Version string `json:"version,omitempty"`
}

// Artifact is an input the tool examined, SARIF's artifact object.
type Artifact struct {
	// Location is where the artifact is, SARIF's artifact.location.
	Location ArtifactLocation `json:"location"`
}

// ArtifactLocation names an artifact, SARIF's artifactLocation object.
type ArtifactLocation struct {
	// URI is the artifact's path or URI, SARIF's artifactLocation.uri.
	URI string `json:"uri"`
}

// Result is one thing the tool found, SARIF's result object.
type Result struct {
	// RuleID names the rule the result breaks, SARIF's result.ruleId.
	RuleID string `json:"ruleId,omitempty"`
	// Message says what was found, SARIF's result.message.
	Message Message `json:"message"`
	// Locations are where it was found, SARIF's result.locations.
	Locations []Location `json:"locations,omitempty"`
}

// Message is text for a reader, SARIF's message object.
type Message struct {
	// Text is the message's plain text, SARIF's message.text.
	Text string `json:"text"`
}

// Location is where a result was found, SARIF's location object.
type Location struct {
	// PhysicalLocation is the place in an artifact, SARIF's
	// location.physicalLocation.
	PhysicalLocation PhysicalLocation `json:"physicalLocation"`
}

// PhysicalLocation is a place in an artifact, SARIF's physicalLocation object.
type PhysicalLocation struct {
	// ArtifactLocation names the artifact, SARIF's
	// physicalLocation.artifactLocation.
	ArtifactLocation ArtifactLocation `json:"artifactLocation"`
	// Region is the part of the artifact, SARIF's physicalLocation.region.
	Region Region `json:"region,omitzero"`
}

// Region is a part of an artifact, SARIF's region object.
type Region struct {
	// StartLine is the region's first line, counted from 1, SARIF's
	// region.startLine.
	StartLine int `json:"startLine,omitempty"`
}

// Outcome is how a check ended. Its zero value is CouldNotRun, so an outcome
// never decided blocks.
type Outcome int

// The outcomes of a check, as the decision a check proves it ran and that it
// can fail names them.
const (
	// CouldNotRun is a run that proves nothing: the tool failed, is unnamed or
	// has no version, examined nothing, or its receipt contradicts itself.
	CouldNotRun Outcome = iota
	// Findings is a successful run with results.
	Findings
	// Clean is a successful run that examined at least one input and found
	// nothing.
	Clean
)

func (o Outcome) String() string {
	switch o {
	case CouldNotRun:
		return "could not run"
	case Findings:
		return "findings"
	case Clean:
		return "clean"
	default:
		return fmt.Sprintf("Outcome(%d)", int(o))
	}
}

// Outcome decides how the run ended, from the receipt and nothing else.
func (i *Invocation) Outcome() Outcome {
	outcome, _ := i.judge()

	return outcome
}

// Err returns nil for a clean run, and otherwise an error that names the
// outcome and the tool, for a check to return.
func (i *Invocation) Err() error {
	outcome, reason := i.judge()
	switch outcome {
	case Clean:
		return nil
	case Findings:
		return fmt.Errorf("%s: %s: %d results", i.Tool.name(), outcome, len(i.Results))
	case CouldNotRun:
		return fmt.Errorf("%s: %s: %s", i.Tool.name(), outcome, reason)
	default:
		return fmt.Errorf("%s: %s", i.Tool.name(), outcome)
	}
}

// judge decides the outcome, and for CouldNotRun says why.
func (i *Invocation) judge() (outcome Outcome, reason string) {
	switch {
	case strings.TrimSpace(i.Tool.Driver.Name) == "":
		return CouldNotRun, "the tool is unnamed"
	case strings.TrimSpace(i.Tool.Driver.Version) == "":
		return CouldNotRun, "the tool has no version"
	case !i.ExecutionSuccessful:
		return CouldNotRun, "the tool did not execute successfully"
	case i.Properties.Examined < len(i.Artifacts):
		return CouldNotRun, fmt.Sprintf(
			"it examined %d inputs but lists %d", i.Properties.Examined, len(i.Artifacts))
	case len(i.Results) > 0:
		return Findings, ""
	case i.Properties.Examined == 0:
		return CouldNotRun, "it examined nothing"
	default:
		return Clean, ""
	}
}

// name is the tool's name and version, as an error names it.
func (t Tool) name() string {
	name := t.Driver.Name
	if strings.TrimSpace(name) == "" {
		name = "unnamed tool"
	}

	if t.Driver.Version == "" {
		return name
	}

	return name + " " + t.Driver.Version
}
