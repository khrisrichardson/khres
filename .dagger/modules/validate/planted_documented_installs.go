// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"

	"dagger/validate/documented"
)

// documentedInstallsCheck is the check of the installs that documents show, by DAG link.
const documentedInstallsCheck = "dag://#Validate.documentedInstalls"

// documentedInstallsControls returns the controls of check, which reads Markdown files.
func documentedInstallsControls(check workspaceCheck) []control.Control {
	const (
		file   = "planted.md"
		source = "```toml\n[modules.planted]\nsource = \"github.com/khrisrichardson/khres/modules/a/b"
	)

	return []control.Control{
		{
			Check: documentedInstallsCheck, Input: "a dagger.toml's source with no commit",
			Want: outcome.Findings, At: file, Says: documented.RuleUnpinned,
			Run: check.on(map[string]string{file: source + "\"\n```\n"}),
		},
		{
			Check: documentedInstallsCheck, Input: "a dagger install with no commit",
			Want: outcome.Findings, At: file, Says: documented.RuleUnpinned,
			Run: check.on(map[string]string{file: "```bash\ndagger install \"$at/a/b\"\n```\n"}),
		},
		{
			Check: documentedInstallsCheck, Input: "a source and an install at a commit",
			Want: outcome.Clean, At: file,
			Run: check.on(map[string]string{
				file: source + "@0123456789abcdef0123456789abcdef01234567\"\n```\n\n" +
					"```bash\ndagger install \"$at/a/b@$COMMIT\"\n```\n",
			}),
		},
		{
			Check: documentedInstallsCheck, Input: "no document that shows an install",
			Want: outcome.CouldNotRun, Says: "examined nothing",
			Run: check.on(map[string]string{file: "# Planted\n"}),
		},
	}
}
