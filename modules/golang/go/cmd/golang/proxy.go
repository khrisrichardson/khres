// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"strings"
)

const (
	// goProxy says where the go command reads modules.
	goProxy = "GOPROXY"
	// goSumDB names the database it checks a module by that go.sum does not have yet.
	goSumDB = "GOSUMDB"
)

// errProxyLogin is why an address with a login is refused. It does not repeat it.
var errProxyLogin = errors.New("the module proxy or the checksum database has a user or a " +
	"password, or another @: this value is kept and shown, so leave it out")

// WithModuleProxy has every command that follows read modules as proxy says, a value of
// GOPROXY, and check those that go.sum does not have yet by checksumDatabase, a value of
// GOSUMDB. Each keeps the meaning Go gives it, and the public host where it is empty.
//
// A module proxy may serve the checksum database too. Go asks it first, and the database's
// own host when it does not, so a workspace that can't reach that host names another.
//
// It fails when either has a user or a password.
func (m *Golang) WithModuleProxy(
	// Where modules are read, as GOPROXY says it, such as
	// https://go.example.com/mirror,direct.
	// +optional
	proxy string,
	// The checksum database, as GOSUMDB names it, or off for none.
	// +optional
	checksumDatabase string,
) (*Golang, error) {
	if strings.Contains(proxy+checksumDatabase, "@") {
		return nil, errProxyLogin
	}

	out := *m
	out.ModuleProxy, out.ChecksumDatabase = proxy, checksumDatabase

	if proxy != "" {
		out.Ctr = out.Ctr.WithEnvVariable(goProxy, proxy)
	}

	if checksumDatabase != "" {
		out.Ctr = out.Ctr.WithEnvVariable(goSumDB, checksumDatabase)
	}

	return &out, nil
}
