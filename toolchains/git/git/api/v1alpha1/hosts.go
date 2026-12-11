// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

// Hosts are the hosts this transformer's setters may name, the one list of
// them: a setter that names one must be in its form, or the run fails.
var Hosts = []string{
	"git.savannah.gnu.org",
	"github.com",
	"gitlab.com",
	"gitlab.labs.nic.cz",
	"salsa.debian.org",
}
