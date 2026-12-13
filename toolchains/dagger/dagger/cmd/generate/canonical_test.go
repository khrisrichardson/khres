// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import "testing"

// A scope Config owns is written in one form, after its module's tables, and
// every other table is left as written.
func TestCanonical(t *testing.T) {
	in := `[modules.a]
source = "m/a"
# a comment that belongs to the next table
[modules.a.settings]
x = 1

[sdks.go.scopes."m/b"]
clients = ["./m/a"]
is-module = true
name = "b"

[modules.b]
source = "m/b"

[sdks.go.scopes."m/a"]
is-module = true
name = "a"
clients = ["./m/z", "./m/c"]

[sdks.go.scopes."m/kept"]
# a comment keeps a scope as written
is-module = true
name = "kept"
`

	want := `[modules.a]
source = "m/a"
# a comment that belongs to the next table
[modules.a.settings]
x = 1

[sdks.go.scopes."m/a"]
is-module = true
name = "a"
clients = ["./m/c", "./m/z"]

[modules.b]
source = "m/b"

[sdks.go.scopes."m/b"]
is-module = true
name = "b"
clients = ["./m/a"]

[sdks.go.scopes."m/kept"]
# a comment keeps a scope as written
is-module = true
name = "kept"
`
	if got, err := canonical(in); err != nil || got != want {
		t.Errorf("canonical =\n%s, %v\nwant\n%s", got, err, want)
	}

	if got, err := canonical(want); err != nil || got != want {
		t.Errorf("canonical is not stable:\n%s, %v", got, err)
	}

	if _, err := canonical("[modules"); err == nil {
		t.Error("canonical took a dagger.toml that does not parse")
	}
}
