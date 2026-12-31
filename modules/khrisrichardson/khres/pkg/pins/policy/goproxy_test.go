// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package policy_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/policy"
)

const (
	mirror = "https://go.example.com/mirror"
	second = "http://127.0.0.1:3000"
	// secret is a password, which no error may repeat.
	secret = "planted"
)

// The entries are the go command's: a comma asks the next one when one has no such module,
// a bar after any failure, and nothing is asked after direct or off.
func TestModuleProxies(t *testing.T) {
	first := policy.ModuleProxy{Address: mirror}
	direct, off := policy.ModuleProxy{Direct: true}, policy.ModuleProxy{}

	for value, want := range map[string][]policy.ModuleProxy{
		mirror:                           {first},
		mirror + "/":                     {first},
		" " + mirror + " ,, direct":      {first, direct},
		mirror + "|" + second + ",off":   {{Address: mirror, AnyError: true}, {Address: second}, off},
		mirror + ",direct," + second:     {first, direct},
		"off," + mirror:                  {off},
		"direct":                         {direct},
		"go.example.com/mirror,direct":   {first, direct},
		"direct,https://" + secret + "/": {direct},
	} {
		if got, err := policy.ModuleProxies(value); err != nil || !slices.Equal(got, want) {
			t.Errorf("ModuleProxies(%q) = %+v, %v; want %+v", value, got, err, want)
		}
	}
}

// What the go command could not read, and an address with a login, is refused, and the
// error names no value, since one may be a password.
func TestReadModuleProxies(t *testing.T) {
	const (
		login    = "it has a user or a password"
		noProxy  = "entry 1 is neither"
		noSumDB  = "it is no checksum database"
		goProxy  = "env: {GOPROXY: '"
		goSumDB  = "env: {GOSUMDB: '"
		inQuotes = "'}"
	)

	for contents, want := range map[string]string{
		goProxy + "https://reader:" + secret + "@go.example.com":             login,
		goProxy + "https://" + secret + "@go.example.com,direct":             login,
		goProxy + mirror + ",reader:" + secret + "@go.example.com":           login,
		goProxy + "direct,https://reader:" + secret + "@go.example.com":      login,
		goProxy + "ftp://go.example.com/" + secret:                           noProxy,
		goProxy + "https:///" + secret:                                       noProxy,
		goProxy + mirror + "?token=" + secret:                                noProxy,
		goProxy + mirror + "#" + secret:                                      noProxy,
		goProxy + secret:                                                     noProxy,
		goProxy + mirror + "," + secret:                                      "entry 2 is neither",
		goProxy + ",":                                                        "it has no entry",
		goSumDB + "https://" + secret + ".example.com":                       noSumDB,
		goSumDB + "sum.golang.org https://reader:" + secret + "@example.com": login,
		goSumDB + "sum.golang.org " + secret:                                 noSumDB,
		goSumDB + "sum.golang.org https://a.example " + secret:               noSumDB,
		goSumDB + " ": noSumDB,
	} {
		_, err := policy.Read(contents + inQuotes)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Read(%q) = %v; want an error saying %q", contents, err, want)
		}

		if err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("Read(%q) = %v, which repeats what may be a password", contents, err)
		}
	}
}

// Each form of GOSUMDB is read, and off alone turns the checksum database off.
func TestEnv_SumDBOff(t *testing.T) {
	for value, want := range map[string]bool{
		"off": true, "sum.golang.org": false, "sum.golang.google.cn": false,
		"sum.golang.org https://sum.example.com/db":                       false,
		"sum.example.com+033de0ae+Ac4zctda0e5eza":                         false,
		"sum.example.com+033de0ae+Ac4zctda0e5eza https://sum.example.com": false,
	} {
		p, err := policy.Read("env: {GOSUMDB: '" + value + "'}")
		if err != nil {
			t.Errorf("Read of GOSUMDB %q: %v", value, err)
		} else if got := p.Env.SumDBOff(); got != want {
			t.Errorf("SumDBOff of %q = %t; want %t", value, got, want)
		}
	}

	if p, err := policy.Read(""); err != nil || p.Env.SumDBOff() {
		t.Errorf("without a policy the database is off: %v", err)
	}
}
