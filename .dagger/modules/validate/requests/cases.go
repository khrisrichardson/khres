// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package requests

// Where the cases find what they run on: the workspace whose modules they call, the two
// planted workspaces, one that says which modules are private and one that does not, and
// the private modules, with and without the version those workspaces require.
const (
	Modules  = "/khres"
	Listed   = "/listed"
	Unlisted = "/unlisted"
	Released = "/released"
	Lacking  = "/lacking"
)

const (
	// goProxy and osv are the public hosts the commands ask.
	goProxy = "proxy.golang.org"
	osv     = "api.osv.dev"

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
	lookingUp  = "transform lookup-requirements"
	reporting  = "transform lookup-requirements, its report"
	applying   = "transform apply-requirements"
	advisories = "transform advisories"
)

// Cases returns the cases, in the order they run: each command told which modules are
// private, then each told nothing. A module that one downloaded is not asked for again, so
// the first downloads the version required, and the next one moves to another.
func Cases() []Case {
	return append(told(), untold()...)
}

// told returns the cases of each command that is told which modules are private, and, of
// each that takes a directory of them, one more where that lacks the version required.
func told() []Case {
	const (
		private  = "--private=" + Private
		released = "--private-modules=" + Released
		lacking  = "--private-modules=" + Lacking
		without  = " without the version required"
	)

	return []Case{
		{
			Name: testing, Args: goTest(Listed, private, released),
			Says: `clean: examined 1 ["` + Module + `"]`, Host: goProxy, About: required,
		},
		{
			Name: testing + without, Args: goTest(Listed, private, lacking),
			Fails: true, Says: notFound, Host: Private, About: Library,
		},
		{
			Name: moving, Args: moveTo(Listed, released),
			Says: moved, Host: goProxy, About: next,
		},
		{
			Name: moving + without, Args: moveTo(Listed, lacking),
			Fails: true, Says: notFound, Host: Private, About: Library,
		},
		{
			Name: updating, Args: update(Listed, released),
			Says: moved, Host: goProxy, About: list,
		},
		{
			Name: updating + without, Args: update(Listed, lacking),
			Fails: true, Says: notFound, Host: Private, About: Library,
		},
		{
			Name: lookingUp, Args: transform(Listed, lookup, "outcome"),
			Says: "clean", Host: goProxy, About: list,
		},
		{
			Name: reporting, Args: transform(Listed, lookup, "report", "export", "--path="+report),
			Says: report, Host: goProxy, About: list,
		},
		{
			Name: applying, Args: transform(Listed, released, apply, "--report="+report,
				"changes", "as-patch", "contents"),
			Says: moved, Host: goProxy, About: list,
		},
		{
			Name: advisories, Args: transform(Listed, "advisories", "changeset", "as-patch", "contents"),
			Says: "advisories.json", Host: osv, About: Public,
		},
	}
}

// untold returns the cases of each command that is told nothing of private modules, and
// so sends their names: go-validate's private setting, or the update policy's own, is left
// out. The generators get no directory of private modules, which they would refuse.
func untold() []Case {
	cases := []Case{
		{Name: testing, Args: goTest(Unlisted), Fails: true, Says: notFound, Host: goProxy},
		{Name: moving, Args: moveTo(Unlisted), Fails: true, Says: notFound, Host: goProxy},
		{Name: updating, Args: update(Unlisted), Fails: true, Says: notFound, Host: goProxy},
		{
			Name: lookingUp, Args: transform(Unlisted, lookup, "outcome"),
			Says: "could not run", Host: goProxy,
		},
		{
			Name: reporting, Args: transform(Unlisted, lookup, "report", "export", "--path="+report),
			Says: report, Host: goProxy,
		},
		{
			Name: applying, Args: transform(Unlisted, apply, "--report="+report, "reason"),
			Fails: true, Says: notFound, Host: goProxy,
		},
		{
			Name: advisories, Args: transform(Unlisted, "advisories", "changeset", "as-patch", "contents"),
			Fails: true, Says: "https://" + osv + "/v1/querybatch: 404 Not Found", Host: osv,
		},
	}

	for i := range cases {
		cases[i].Name += ", with none said to be private"
		cases[i].About, cases[i].Unlisted = Library, true
	}

	return cases
}

// The functions of transform that more than one case calls.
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

func transform(workspace string, args ...string) []string {
	return call(workspace, ".dagger/modules/transform", args...)
}
