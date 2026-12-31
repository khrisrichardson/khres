// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/hosts"
)

// The go command's variables for where it reads modules, and for the checksum database it
// checks them by.
const (
	GoProxy  = "GOPROXY"
	GoSumDB  = "GOSUMDB"
	goDirect = "direct"
	goOff    = "off"
)

// The checksum databases that Go knows the key of, by name.
var knownSumDBs = []string{hosts.GoChecksumDatabase, "sum.golang.google.cn"}

// ModuleProxy is an entry of GOPROXY.
type ModuleProxy struct {
	// Address is the module proxy's, with no slash at its end, and empty for the entries
	// direct and off.
	Address string
	// Direct is true of the entry direct, by which Go reads a module from its own host.
	Direct bool
	// AnyError is true when the next entry is asked whatever this one answered. Otherwise it
	// is asked only when this one has no such module or version, by a 404 or a 410.
	AnyError bool
}

var (
	errLogin = errors.New("it has a user or a password, or another @, and this file is " +
		"committed: leave it out")
	errNoProxies = errors.New("it has no entry")
	errNoSumDB   = errors.New("it is no checksum database: want off, " +
		hosts.GoChecksumDatabase + ", or a database's key, with its address after a space " +
		"where that is another")
)

// ModuleProxies returns the entries of value, one of GOPROXY, as the go command reads them:
// none after direct or off, which end the list, and off as an entry with no address. An
// error names an entry by its place and never repeats it, since it may hold a password.
func ModuleProxies(value string) ([]ModuleProxy, error) {
	if strings.Contains(value, "@") {
		return nil, errLogin
	}

	var proxies []ModuleProxy

	for i, rest := 1, value; rest != ""; i++ {
		entry, separator := rest, byte(',')
		if end := strings.IndexAny(rest, ",|"); end >= 0 {
			entry, separator, rest = rest[:end], rest[end], rest[end+1:]
		} else {
			rest = ""
		}

		switch entry = strings.TrimSpace(entry); entry {
		case "":
			continue
		case goOff, goDirect:
			return append(proxies, ModuleProxy{Direct: entry == goDirect}), nil
		}

		// As the go command does, for a host with no scheme.
		if strings.ContainsAny(entry, ".:/") && !strings.Contains(entry, ":/") {
			entry = "https://" + entry
		}

		if !isWeb(entry) {
			return nil, fmt.Errorf("entry %d is neither the https address of a module proxy, "+
				"nor direct or off", i)
		}

		proxies = append(proxies, ModuleProxy{
			Address: strings.TrimSuffix(entry, "/"), AnyError: separator == '|',
		})
	}

	if len(proxies) == 0 {
		return nil, errNoProxies
	}

	return proxies, nil
}

// SumDBOff reports whether e has the go command check no module by a checksum database.
func (e *Env) SumDBOff() bool { return e.GoSumDB == goOff }

// checkModules returns what is wrong with where e has Go read modules and check them.
func (e *Env) checkModules() []error {
	var errs []error

	if e.GoProxy != "" {
		if _, err := ModuleProxies(e.GoProxy); err != nil {
			errs = append(errs, fmt.Errorf("env: %s: %w", GoProxy, err))
		}
	}

	if e.GoSumDB != "" {
		if err := checkSumDB(e.GoSumDB); err != nil {
			errs = append(errs, fmt.Errorf("env: %s: %w", GoSumDB, err))
		}
	}

	return errs
}

// checkSumDB returns why value, one of GOSUMDB, names no checksum database, or nil.
func checkSumDB(value string) error {
	if strings.Contains(value, "@") {
		return errLogin
	}

	fields := strings.Fields(value)

	switch {
	case value == goOff:
		return nil
	case len(fields) == 0, len(fields) > 2,
		// A key is name+hash+key.
		!slices.Contains(knownSumDBs, fields[0]) && strings.Count(fields[0], "+") < 2,
		len(fields) == 2 && !isWeb(fields[1]):
		return errNoSumDB
	}

	return nil
}

// isWeb reports whether address is one of https or http, with a host and no query.
func isWeb(address string) bool {
	u, err := url.Parse(address)

	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" &&
		u.RawQuery == "" && u.Fragment == ""
}
