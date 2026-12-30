// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/validate/elsewhere"
)

// elsewhereCheck is the check of each CLI's build for other hosts, by DAG link.
const elsewhereCheck = "dag://#Validate.elsewhere"

// elsewhereControls returns the controls of check, which reads each tool module's
// record and its pins.
func elsewhereControls(check workspaceCheck) []control.Control {
	const commitSize = 40

	on := func(ref, pins string) map[string]string {
		return map[string]string{
			plantedRecord: cobraRecord("flag: {}") + "    elsewhere:\n      ref: " + ref +
				"\n      commit: " + strings.Repeat("a", commitSize) + "\n      module: .\n      main: .\n",
			plantedPinned: pins,
		}
	}

	return []control.Control{
		{
			Check: elsewhereCheck, Input: "a build of an earlier release than the package pinned",
			Want: outcome.Findings, At: plantedRecord, Says: elsewhere.Rule,
			Run: check.on(on("v1.2.0", cobraPins())),
		},
		{
			Check: elsewhereCheck, Input: "a build of the release the package pinned ships",
			Want: outcome.Clean, At: plantedRecord, Run: check.on(on("v1.3.0", cobraPins())),
		},
		{
			Check: elsewhereCheck, Input: "a build beside no pin of its package",
			Want: outcome.CouldNotRun, Says: plantedRecord,
			Run: check.on(on("v1.3.0", "package main\n")),
		},
	}
}
