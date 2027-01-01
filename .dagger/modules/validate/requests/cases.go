// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requests

import (
	"slices"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
)

// Where the cases find what they run on: the workspace whose modules they call, the two
// planted workspaces, one that says which modules are private and one that does not, the
// directory of a repository for each check that loads packages, and the private modules, with
// and without the version all those workspaces require.
const (
	Modules  = "/khres"
	Listed   = "/listed"
	Unlisted = "/unlisted"
	Loaded   = "/loaded"
	Released = "/released"
	Lacking  = "/lacking"
)

const (
	// notFound is what Go says when the private modules' own host has none, as the proxy
	// answers for it.
	notFound = "https://" + Library + "?go-get=1: 404 Not Found"
	// report is where one case leaves the lookup report that the next applies.
	report = "/tmp/report.json"

	// The public module's versions, two of them, and what a patch that moves it says.
	list     = "/" + Public + "/@v/list"
	required = "/" + Public + "/@v/" + PublicVersion
	next     = "/" + Public + "/@v/" + PublicNext
	moved    = "+\t" + Public + " v"

	// The commands, as a case's name has them.
	testing    = "go-validate test"
	moving     = "go-generate move-to"
	updating   = "go-generate update"
	lookingUp  = "pins lookup-requirements"
	reporting  = "pins lookup-requirements, its report"
	applying   = "pins apply-requirements"
	advisories = "pins advisories"
)

// Cases returns the cases, in the order they run: each command told which modules are
// private, then each told nothing. A module that one downloaded is not asked for again, so
// the first downloads the version required, and the next one moves to another. Each check
// that loads packages requires a version of its own.
func Cases() []Case {
	return slices.Concat(told(), loadsTold(), untold(), loadsUntold())
}

// load is a check that loads the packages of a workspace, and so those of the modules it
// requires.
type load struct {
	// name is the check's, and the name of its workspace's directory.
	name string
	// module and function are what to call: a directory of the workspace under test, and
	// its function.
	module, function string
	// public is the version of Public its workspace requires, and sum that version's go.sum.
	public, sum string
	// passes is what it prints once it has passed, and names what it says of the private
	// module when it could not load it.
	passes, names string
}

// loads are the checks that load packages, but for go-validate's.
var loads = []load{
	{
		name: "exp-validate exported-api", module: "modules/golang/exp/cmd/validate",
		function: "exported-api", public: "v0.21.0",
		sum: "h1:c5qV36ajHpdj4Qi0GnE0jUc/yuo33OLFaa0d+crTD5s=", passes: clean, names: notFound,
	},
	{
		name: "tools-validate unreachable", module: "modules/golang/tools/cmd/validate",
		function: "unreachable", public: "v0.22.0",
		sum: "h1:UtK5yLUzilVrkjMAZAZ34DXGpASN8i8pj8g+O+yd10g=", passes: clean, names: notFound,
	},
	{
		name: "importvet-validate imports", module: "modules/siderolabs/importvet/cmd/validate",
		function: "imports", public: "v0.23.0",
		sum: "h1:HseQ7c2OpPKTPVzNjG5fwJsOTCiiwS4QdsYi5XU6H68=", passes: clean, names: notFound,
	},
	{
		name: "codeql-action-validate go", module: "modules/github/codeql-action/cmd/validate",
		function: "go", public: "v0.24.0",
		sum:    "h1:AN7zRgVsbvmTfNyqIbbOraYL8mSwcKncEj8ofjgzcMQ=",
		passes: "Interpreting results.", names: "no required module provides package " + Library,
	},
}

// workspace returns the directory of the workspace that l runs on.
func (l *load) workspace() string { return Loaded + "/" + l.function }

// call returns the arguments that call l with settings.
func (l *load) call(settings ...string) []string {
	return call(l.workspace(), l.module, append(settings, l.function)...)
}

// loadsTold returns two cases of each of loads that is told which modules are private: one
// with a directory of them, and one where that lacks the version required.
func loadsTold() []Case {
	cases := make([]Case, 0, len(loads)+len(loads))

	for i := range loads {
		l := &loads[i]
		cases = append(cases,
			Case{
				Name: l.name, Args: l.call(private, released), Says: l.passes,
				Host: hosts.GoProxy, About: "/" + Public + "/@v/" + l.public,
			},
			Case{
				Name: l.name + without, Args: l.call(private, lacking),
				Fails: true, Says: l.names, Host: Private, About: Library,
			})
	}

	return cases
}

// loadsUntold returns a case of each of loads that is told nothing of private modules.
func loadsUntold() []Case {
	cases := make([]Case, len(loads))

	for i := range loads {
		cases[i] = Case{
			Name: loads[i].name + noneSaid, Args: loads[i].call(),
			Fails: true, Says: loads[i].names, Host: hosts.GoProxy, About: Library, Unlisted: true,
		}
	}

	return cases
}

const (
	// clean is what a check's receipt says when it passed.
	clean = ": clean: "

	// The settings that say which modules are private, and where they are.
	private  = "--private=" + Private
	released = "--private-modules=" + Released
	lacking  = "--private-modules=" + Lacking

	// What the name of a case ends in when the directory of private modules lacks the
	// version required, and when the command is told of none.
	without  = " without the version required"
	noneSaid = ", with none said to be private"
)

// told returns the cases of each command that is told which modules are private, and, of
// each that takes a directory of them, one more where that lacks the version required.
func told() []Case {
	return []Case{
		{
			Name: testing, Args: goTest(Listed, private, released),
			Says: `clean: examined 1 ["` + Module + `"]`, Host: hosts.GoProxy, About: required,
		},
		{
			Name: testing + without, Args: goTest(Listed, private, lacking),
			Fails: true, Says: notFound, Host: Private, About: Library,
		},
		{
			Name: moving, Args: moveTo(Listed, released),
			Says: moved, Host: hosts.GoProxy, About: next,
		},
		{
			Name: moving + without, Args: moveTo(Listed, lacking),
			Fails: true, Says: notFound, Host: Private, About: Library,
		},
		{
			Name: updating, Args: update(Listed, released),
			Says: moved, Host: hosts.GoProxy, About: list,
		},
		{
			Name: updating + without, Args: update(Listed, lacking),
			Fails: true, Says: notFound, Host: Private, About: Library,
		},
		{
			Name: lookingUp, Args: pins(Listed, lookup, "outcome"),
			Says: "clean", Host: hosts.GoProxy, About: list,
		},
		{
			Name: reporting, Args: pins(Listed, lookup, "report", "export", "--path="+report),
			Says: report, Host: hosts.GoProxy, About: list,
		},
		{
			Name: applying, Args: pins(Listed, released, apply, "--report="+report,
				"changes", "as-patch", "contents"),
			Says: moved, Host: hosts.GoProxy, About: list,
		},
		{
			Name: advisories, Args: pins(Listed, "advisories", "changeset", "as-patch", "contents"),
			Says: "advisories.json", Host: hosts.OSV, About: Public,
		},
	}
}

// untold returns the cases of each command that is told nothing of private modules, and
// so sends their names: go-validate's private setting, or the update policy's own, is left
// out. The generators get no directory of private modules, which they would refuse.
func untold() []Case {
	cases := []Case{
		{Name: testing, Args: goTest(Unlisted), Fails: true, Says: notFound, Host: hosts.GoProxy},
		{Name: moving, Args: moveTo(Unlisted), Fails: true, Says: notFound, Host: hosts.GoProxy},
		{Name: updating, Args: update(Unlisted), Fails: true, Says: notFound, Host: hosts.GoProxy},
		{
			Name: lookingUp, Args: pins(Unlisted, lookup, "outcome"),
			Says: "could not run", Host: hosts.GoProxy,
		},
		{
			Name: reporting, Args: pins(Unlisted, lookup, "report", "export", "--path="+report),
			Says: report, Host: hosts.GoProxy,
		},
		{
			Name: applying, Args: pins(Unlisted, apply, "--report="+report, "reason"),
			Fails: true, Says: notFound, Host: hosts.GoProxy,
		},
		{
			Name: advisories, Args: pins(Unlisted, "advisories", "changeset", "as-patch", "contents"),
			Fails: true, Says: "https://" + hosts.OSV + "/v1/querybatch: osv.dev has no such record",
			Host: hosts.OSV,
		},
	}

	for i := range cases {
		cases[i].Name += noneSaid
		cases[i].About, cases[i].Unlisted = Library, true
	}

	return cases
}

// The functions of pins that more than one case calls.
const (
	lookup = "lookup-requirements"
	apply  = "apply-requirements"
)

// call returns the arguments that call a function of module, a directory of the workspace
// under test, on workspace.
func call(workspace, module string, args ...string) []string {
	return append([]string{"call", "-W", workspace, "-m", Modules + "/" + module}, args...)
}

func goTest(workspace string, settings ...string) []string {
	return call(workspace, "modules/golang/go/cmd/validate",
		append(settings, "modules", "get", "--key="+Dir, "test")...)
}

func moveTo(workspace string, settings ...string) []string {
	return call(workspace, "modules/golang/go/cmd/generate",
		append(settings, "move-to", "--source="+workspace,
			"--moves="+Dir+" "+Public+"@"+PublicNext, "as-patch", "contents")...)
}

func update(workspace string, settings ...string) []string {
	return call(workspace, "modules/golang/go/cmd/generate",
		append(settings, "update", "changeset", "as-patch", "contents")...)
}

func pins(workspace string, args ...string) []string {
	return call(workspace, "modules/khrisrichardson/khres/cmd/pins", args...)
}
