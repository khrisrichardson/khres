// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome/control"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"

	"dagger/validate/addresses"
)

// hostnamesCheck is the check of who names a public host, by DAG link.
const hostnamesCheck = "dag://#Validate.hostnames"

// hostnamesControls returns the controls of check, which reads the strings of Go files. Each
// has the files that may name a host, since the check fails without them.
func hostnamesControls(check workspaceCheck) []control.Control {
	const file = "planted.go"

	naming := func(names ...string) string {
		return "package planted\n\nconst planted = \"https://" + strings.Join(names, " ") + "\"\n"
	}

	with := func(file, contents string) map[string]string {
		files := map[string]string{}
		for _, exception := range addresses.Exceptions {
			files[exception.File] = naming(exception.Hosts...)
		}

		files[file] = contents

		return files
	}

	excepted := addresses.Exceptions[0].File

	var controls []control.Control
	for _, host := range hosts.All() {
		controls = append(controls, control.Control{
			Check: hostnamesCheck, Input: "a string that names " + host,
			Want: outcome.Findings, At: file, Says: addresses.RuleNamed,
			Run: check.on(with(file, naming(host))),
		})
	}

	return append(controls,
		control.Control{
			Check: hostnamesCheck, Input: "a host in a comment alone",
			Want: outcome.Clean, At: file,
			Run: check.on(with(file, "// Package planted asks "+hosts.Npm+".\npackage planted\n")),
		},
		control.Control{
			Check: hostnamesCheck, Input: "an exception for a file that names no host",
			Want: outcome.Findings, At: excepted, Says: addresses.RuleUnused,
			Run: check.on(with(excepted, "package planted\n")),
		},
		control.Control{
			Check: hostnamesCheck, Input: "a file that names a host and is not Go",
			Want: outcome.CouldNotRun, Says: file, Run: check.on(with(file, hosts.Npm+"\n")),
		},
	)
}
