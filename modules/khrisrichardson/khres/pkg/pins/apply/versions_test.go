// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"cmp"
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins"
)

const (
	// scoped is an npm package whose name a purl escapes, and tool an apk one.
	scoped, scopedName = "pkg:npm/%40o/tool", "@o/tool"
	tool, toolName     = "pkg:apk/wolfi/tool", "wolfi/tool"
	// toolSetter is the setter of tool's pins, which orders registers an order for.
	toolSetter = "https://packages.wolfi.dev/os?name=tool"

	npm, apk = "pkg:npm/", "pkg:apk/"

	npmOld, npmNew = "1.2.3", "1.10.0"
	apkOld, apkNew = "1.0-r9", "1.0-r10"

	// withdrawn is a version its publisher withdrew, and gone one its source lacks.
	withdrawn, gone = "3.0.0", "9.9.9"
	whyWithdrawn    = `it says "use 4"`
)

// versionsOf returns lookups of versions, whose source is down when down says so,
// and which the test fails when they are asked of another name than name.
func versionsOf(t *testing.T, name string, down bool) *Lookups {
	t.Helper()

	read := func(_ context.Context, of, version string) (Standing, error) {
		if of != name {
			t.Errorf("the source was asked for %q, want %q", of, name)
		}

		switch {
		case down:
			return Standing{}, errDown
		case version == withdrawn:
			return Standing{Withdrawn: whyWithdrawn}, nil
		case version == gone:
			return Standing{Missing: "it is in no index"}, nil
		}

		return Standing{}, nil
	}

	ask := lookups("")
	ask.Versions = map[string]ReadVersion{npm: read, apk: read}

	return ask
}

// A version alone moves when its source has it in good standing and it comes
// after the pin's by its own kind's order. It never gains a digest.
func TestRunVersions(t *testing.T) {
	pins.RegisterOrder(func(setter string) bool { return setter == toolSetter },
		func(a, b string) (int, error) { return cmp.Compare(len(a), len(b)), nil })

	for title, tt := range map[string]struct {
		purl, name, setter string
		from               string
		offered            offer
		down               bool
		rule, says         string
	}{
		"npm": {purl: scoped, name: scopedName, from: npmOld, offered: offer{npmNew, ""}},
		"an integrity the pin can't hold": {
			purl: scoped, name: scopedName, from: npmOld, offered: offer{npmNew, imageNew},
		},
		"only an integrity": {
			purl: scoped, name: scopedName, from: npmOld, offered: offer{npmOld, imageNew},
		},
		"withdrawn": {
			purl: scoped, name: scopedName, from: npmOld, offered: offer{withdrawn, ""},
			rule: RuleWithdrawn, says: whyWithdrawn,
		},
		"gone": {
			purl: scoped, name: scopedName, from: npmOld, offered: offer{gone, ""},
			rule: RuleMissing, says: "it is in no index",
		},
		"older": {
			purl: scoped, name: scopedName, from: npmNew, offered: offer{"1.9.0", ""},
			rule: RuleDowngrade, says: "1.9.0",
		},
		"a source down": {
			purl: scoped, name: scopedName, from: npmOld, offered: offer{npmNew, ""}, down: true,
			says: errDown.Error(),
		},
		"its own order": {
			purl: tool, name: toolName, setter: toolSetter, from: apkOld, offered: offer{apkNew, ""},
		},
		"older by its own order": {
			purl: tool, name: toolName, setter: toolSetter, from: apkNew, offered: offer{apkOld, ""},
			rule: RuleDowngrade, says: apkOld,
		},
		"the order of the setter its marker implies": {
			purl: tool, name: toolName, from: apkOld, offered: offer{apkNew, ""},
		},
		"older by the order its marker implies": {
			purl: tool, name: toolName, from: apkNew, offered: offer{apkOld, ""},
			rule: RuleDowngrade, says: apkOld,
		},
		"a package of its source's subpath": {
			purl: tool + "#cmd/tool", name: toolName, from: apkOld, offered: offer{apkNew, ""},
		},
		"an apk with no order": {
			purl: "pkg:apk/wolfi/other", name: "wolfi/other", from: "1.0.0-r1",
			offered: offer{"1.0.0-r2", ""},
			rule:    RuleOrder, says: "no order is registered",
		},
		"a tag": {purl: omni, from: was, offered: offer{now, omniNew}},
		"a tag for a package of its repository": {
			purl: omni + "#cmd/omnictl", from: was, offered: offer{now, omniNew},
		},
		"a tag the repository lacks": {
			purl: omni, from: was, offered: offer{missing, omniNew}, rule: RuleMissing, says: missing,
		},
	} {
		t.Run(title, func(t *testing.T) {
			at := func(version string) string {
				line := "a: " + version + " # pin: " + tt.purl
				if tt.setter != "" {
					line += " # kpt-set: ${" + tt.setter + "}"
				}

				return line + "\n"
			}

			got, err := Run(t.Context(), tree.Files{goodFile: at(tt.from)},
				reportOf(dep(t, tt.purl, tt.from, "", tt.offered)), versionsOf(t, tt.name, tt.down))
			if err != nil {
				t.Fatal(err)
			}

			moves := tt.says == "" && tt.offered.value != tt.from

			want := map[string]string{}
			if moves {
				want[goodFile] = at(tt.offered.value)
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %v; want %v", got.Written, want)
			}

			ended(t, got, tt.says == "", tt.rule, tt.says)
		})
	}
}

// goodFile is the file of TestRunVersions' one pin.
const goodFile = "a.yaml"

func TestRegisteredVersions(t *testing.T) {
	registered := versionReaders

	t.Cleanup(func() { versionReaders = registered })

	versionReaders = nil
	read := func(_ context.Context, name, version string) (Standing, error) {
		return Standing{Missing: name + " " + version}, nil
	}

	RegisterVersions(npm, read)
	RegisterVersions(apk, read)
	RegisterVersions(apk, read)

	got := RegisteredVersions()
	if len(got) != 2 {
		t.Fatalf("%d kinds are registered, want 2", len(got))
	}

	if s, err := got[npm](t.Context(), "a", "1"); err != nil || s.Missing != "a 1" {
		t.Errorf("npm's reader = %+v, %v, want what the registered one says", s, err)
	}

	if _, err := got[apk](t.Context(), "a", "1"); err == nil || !strings.Contains(err.Error(), apk) {
		t.Errorf("a kind two packages register = %v, want an error naming it", err)
	}
}

// A pin that has a digest is no version alone: moved as one, it would lose what
// fixes its content.
func TestRunVersionsLeavesADigest(t *testing.T) {
	src := tree.Files{goodFile: "a: " + npmOld + "@sha256:" + imageOld + " # pin: " + scoped + "\n"}

	got, err := Run(t.Context(), src, reportOf(
		dep(t, scoped, npmOld, imageOld, offer{npmNew, imageNew})), versionsOf(t, scopedName, false))
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Written) > 0 {
		t.Errorf("Written = %v; want nothing", got.Written)
	}

	ended(t, got, false, "", "pkg:npm pins")
}

// A version alone whose source gave no version, not even the pin's own, was not
// looked up, though the report says nothing went wrong. Held or skipped, it was.
func TestRunFindsNoVersion(t *testing.T) {
	none := func(entry string) string {
		return edited(t, entry, `"currentVersion":"`+npmOld+`",`, "")
	}

	const says = "found no version"

	for name, tt := range map[string]struct{ entry, says string }{
		"none":    {none(dep(t, scoped, npmOld, "")), says},
		"its own": {dep(t, scoped, npmOld, ""), ""},
		"held":    {none(held(t, dep(t, scoped, npmOld, "", offer{npmNew, ""}))), ""},
		"disabled": {
			edited(t, none(dep(t, scoped, npmOld, "")), `"warnings":[]`, `"skipReason":"disabled"`), "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			src := tree.Files{goodFile: "a: " + npmOld + " # pin: " + scoped + "\n"}

			got, err := Run(t.Context(), src, reportOf(tt.entry), versionsOf(t, scopedName, false))
			if err != nil {
				t.Fatal(err)
			}

			if len(got.Written) > 0 {
				t.Errorf("Written = %v; want nothing", got.Written)
			}

			ended(t, got, tt.says == "", "", tt.says)
		})
	}
}
