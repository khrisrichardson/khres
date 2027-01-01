// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package apply

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/tree"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg/pins/marker"
)

const (
	omni     = "pkg:github/siderolabs/omni"
	omniURL  = "https://github.com/siderolabs/omni"
	omniOld  = "2ffc7193a5bcd69c345f0247207e0d9c4296e329"
	omniNew  = "c70797c53c3f95b091c8395a2908693ac79c6b4c"
	was, now = "v1.14.2", "v1.15.1"

	zot    = "pkg:github/project-zot/zot"
	zotURL = "https://github.com/project-zot/zot"
	zotOld = "39d5bdcf34db54e944facac5cf6e8b03db5e2b99"
	zotNew = "03c9d02098a5a632d6a022bc4efb631bdf271bd4"

	image    = "pkg:oci/x?repository_url=ghcr.io/o/x"
	imageOld = "3d5d3cc018e576651eeaa7e8175bce485baa96d522d17676510d3ec17b8d87b5"

	imageNew = "9d95178c4495e08fa68a55cab610ff35a855cca13a19c3a77f3628c2ceb96da9"

	// imageRepository is the repository of image, unsigned one whose image its
	// rule rejects, for whyUnsigned, and unchecked one whose signature cannot be
	// checked.
	imageRepository = "ghcr.io/o/x"
	unsigned        = "ghcr.io/o/unsigned"
	unchecked       = "ghcr.io/o/unchecked"
	whyUnsigned     = "no valid signature found"

	missing = "v9.9.9"

	// byHand is what a refusal says of a pin that only a person should move.
	byHand = "by hand"

	// newer is a version of image after first, older one before it, and latest and minor are tags of
	// it that name no one release.
	first, newer, older, latest, minor = "v1.0.0", "v1.1.0", "v0.9.0", "latest", "3.20"

	// fileRepository releases files. It lists another checksum for that of
	// doubted, its rule rejects that of unsignedTag, and the signature of
	// uncheckedTag's cannot be checked; bundle is a tag with a name before its
	// version, whose file, fixedFile, has no version in its name.
	fileRepository                     = "o/r"
	doubted, unsignedTag, uncheckedTag = "v2.0.0", "v3.0.0", "v4.0.0"
	bundle, fixedFile                  = "r-bundle-v1.1.0", "r-linux.zip"

	omniFile, zotFile, goFile = "omni/env.yaml", "zot/env.yaml", "a/pins.go"
)

// fakeReport is a report in the shape of Renovate's report.json. It is not a
// captured file: its fields are those a trial run of Renovate logged for this
// workspace's pins, under the names Renovate's source gives a report. Only the
// package's name differs, which was not a purl there. Other fields a report
// holds are left in a few places, to be ignored.
const fakeReport = `{
  "problems": [],
  "repositories": {
    "local": {
      "problems": [],
      "branches": [],
      "packageFiles": {
        "jsonata": [
          {
            "packageFile": "pins.json",
            "deps": [DEPS]
          }
        ]
      }
    }
  }
}`

// offer is one update of a fakeReport.
type offer struct{ value, digest string }

// held is an offer the lookup holds back.
func held(t *testing.T, entry string) string {
	t.Helper()

	return edited(t, entry, `"newDigest"`, `"pendingChecks":true,"newDigest"`)
}

// edited returns entry, one dependency of a fakeReport, with old as now.
func edited(t *testing.T, entry, old, now string) string {
	t.Helper()

	if !strings.Contains(entry, old) {
		t.Fatalf("%s does not hold %s", entry, old)
	}

	return strings.ReplaceAll(entry, old, now)
}

// dep returns one dependency of a fakeReport.
func dep(t *testing.T, purl, version, digest string, offers ...offer) string {
	t.Helper()

	updates := make([]map[string]any, 0, len(offers))
	for _, o := range offers {
		updates = append(updates, map[string]any{
			"bucket": "non-major", "newVersion": o.value, "newValue": o.value, "newDigest": o.digest,
			"updateType": "minor", "isBreaking": false,
		})
	}

	out, err := json.Marshal(map[string]any{
		"depName": purl, "currentValue": version, "currentDigest": digest,
		"currentVersion": version,
		"datasource":     "github-tags", "versioning": "semver-coerced", "updates": updates,
		"warnings": []any{},
	})
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}

// of returns entry, one dependency of a fakeReport, about the pins of file alone.
func of(t *testing.T, file, entry string) string {
	t.Helper()

	return edited(t, entry, `"depName"`, `"depType":"`+file+`","depName"`)
}

// reportOf returns a fakeReport of deps.
func reportOf(deps ...string) string {
	return strings.Replace(fakeReport, "DEPS", strings.Join(deps, ","), 1)
}

// workspace returns a tree with a pin of omni and one of zot, each in a file.
func workspace() tree.Files {
	return tree.Files{
		omniFile: "# Built from source: unsigned.\nOMNI: " + was + "@sha1:" + omniOld + " # pin: " +
			omni + "\nOTHER: " + was + "\n",
		zotFile: "ZOT: v2.1.23@sha1:" + zotOld + " # pin: " + zot + "\n",
	}
}

// zotMoves is the entry of a zot that moves, which each test's other pins must
// not stop, and zotMoved its file then.
func zotMoves(t *testing.T) string {
	t.Helper()

	return dep(t, zot, "v2.1.23", zotOld, offer{"v2.1.24", zotNew})
}

const zotMoved = "ZOT: v2.1.24@sha1:" + zotNew + " # pin: " + zot + "\n"

// errDown is why a repository cannot be reached, and errNoLog why a signature
// cannot be checked.
var (
	errDown  = errors.New("connection refused")
	errNoLog = errors.New("the transparency log did not answer")
)

// lookups returns Lookups that know the tags of omni, zot and image, and reject
// no image but those of unsigned, and cannot reach the repository at down.
func lookups(down string) *Lookups {
	commits := map[string]string{
		omniURL + " " + now:       omniNew,
		omniURL + " v1.14.1":      omniOld,
		zotURL + " v2.1.24":       zotNew,
		omniURL + " v1.15.0-rc.1": omniNew,
	}
	digests := map[string]string{
		imageRepository + " " + newer:  "sha256:" + imageNew,
		imageRepository + " v1.0.0":    "sha256:" + imageNew,
		imageRepository + " " + latest: "sha256:" + imageNew,
		imageRepository + " " + minor:  "sha256:" + imageNew,
		unsigned + " " + newer:         "sha256:" + imageNew,
		unchecked + " " + newer:        "sha256:" + imageNew,
	}

	find := func(known map[string]string) func(context.Context, string, string) (string, bool, error) {
		return func(_ context.Context, from, tag string) (string, bool, error) {
			if from == down {
				return "", false, errDown
			}

			found, ok := known[from+" "+tag]

			return found, ok, nil
		}
	}

	return &Lookups{
		Commit: find(commits), Digest: find(digests),
		Branch: func(context.Context, string, string) (string, bool, error) {
			return "", false, nil
		},
		Rejects: func(_ context.Context, ref string) (string, error) {
			switch ref {
			case unsigned + ":" + newer + "@sha256:" + imageNew:
				return whyUnsigned, nil
			case unchecked + ":" + newer + "@sha256:" + imageNew:
				return "", errNoLog
			}

			return "", nil
		},
		File: func(_ context.Context, file ReleaseFile) (Sums, bool, error) {
			if file.Repository == down {
				return Sums{}, false, errDown
			}

			sums, ok := releaseFiles[file]

			return sums, ok, nil
		},
		RejectsFile: func(_ context.Context, file ReleaseFile, digest string) (string, error) {
			switch {
			case digest != releaseFiles[file].Digest:
				return "", errors.New("asked of another digest")
			case file.Tag == unsignedTag:
				return whyUnsigned, nil
			case file.Tag == uncheckedTag:
				return "", errNoLog
			}

			return "", nil
		},
	}
}

// A pin moves in every file that holds it, in YAML and in Go, version and
// commit together, and every other byte stays: the same package at another
// version, and what is not a pin.
func TestRunMoves(t *testing.T) {
	src := workspace()
	src[goFile] = "package a\n\n// The " + was + " release.\nconst omni = \"" + was + "@sha1:" +
		omniOld + "\" // pin: " + omni + "\n"
	src["c/env.yaml"] = "A: v1.13.0@sha1:" + zotOld + " # pin: " + omni + "\n"

	got, err := Run(t.Context(), src, reportOf(
		dep(t, omni, was, omniOld, offer{now, omniNew}),
		dep(t, omni, "v1.13.0", zotOld),
		zotMoves(t),
	), lookups(""))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		omniFile: "# Built from source: unsigned.\nOMNI: " + now + "@sha1:" + omniNew + " # pin: " +
			omni + "\nOTHER: " + was + "\n",
		goFile: "package a\n\n// The " + was + " release.\nconst omni = \"" + now + "@sha1:" +
			omniNew + "\" // pin: " + omni + "\n",
		zotFile: zotMoved,
	}
	if !maps.Equal(got.Written, want) || got.Err() != nil || len(got.Refused) > 0 {
		t.Errorf("Run = %+v; want %+v", got, want)
	}

	if want := []string{goFile, "c/env.yaml", omniFile, zotFile}; !slices.Equal(got.Examined, want) {
		t.Errorf("Examined = %v; want %v", got.Examined, want)
	}
}

// A pin of a repository on another host than GitHub moves as one there does, held to the
// commit its own host says the tag names.
func TestRunMovesOnAnyHost(t *testing.T) {
	const (
		address = "https://git.example/o/r"
		purl    = "pkg:generic/r?vcs_url=git+" + address
	)

	for commit, moves := range map[string]bool{omniNew: true, zotNew: false} {
		ask := lookups("")
		ask.Commit = func(_ context.Context, url, tag string) (string, bool, error) {
			return omniNew, url == address && tag == now, nil
		}

		got, err := Run(t.Context(), tree.Files{
			omniFile: "R: " + was + "@sha1:" + omniOld + " # pin: " + purl + "\n",
		}, reportOf(dep(t, purl, was, omniOld, offer{now, commit})), ask)
		if err != nil {
			t.Fatal(err)
		}

		if _, moved := got.Written[omniFile]; moved != moves || got.Err() != nil ||
			!moves && (len(got.Refused) != 1 || got.Refused[0].Rule != RuleCommit) {
			t.Errorf("at %s: Run = %+v; want it to move: %t", commit, got, moves)
		}
	}
}

// A pin that must not move is refused by its rule and stays, and another of the
// same report still moves.
func TestRunRefuses(t *testing.T) {
	for name, tt := range map[string]struct {
		offered offer
		rule    string
		says    string
	}{
		"no such tag":     {offer{missing, omniNew}, RuleMissing, missing},
		"another commit":  {offer{now, zotNew}, RuleCommit, omniNew},
		"no commit":       {offer{now, ""}, RuleCommit, omniNew},
		"a moved tag":     {offer{was, omniNew}, RuleMoved, omniNew},
		"a downgrade":     {offer{"v1.14.1", omniOld}, RuleDowngrade, "edit the pin by hand"},
		"no known order":  {offer{"main", omniNew}, RuleOrder, byHand},
		"an equal one":    {offer{was + "+x", omniNew}, RuleDowngrade, "not newer"},
		"a leading v off": {offer{"1.14.1", omniOld}, RuleDowngrade, "1.14.1"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Run(t.Context(), workspace(), reportOf(
				dep(t, omni, was, omniOld, tt.offered), zotMoves(t)), lookups(""))
			if err != nil {
				t.Fatal(err)
			}

			if len(got.Refused) != 1 || got.Refused[0].Rule != tt.rule ||
				got.Refused[0].File != omniFile || !strings.Contains(got.Refused[0].Message, tt.says) {
				t.Errorf("Refused = %+v; want %s, saying %q", got.Refused, tt.rule, tt.says)
			}

			if !maps.Equal(got.Written, map[string]string{zotFile: zotMoved}) || got.Err() != nil {
				t.Errorf("Run = %+v; want zot alone to move", got)
			}
		})
	}
}

// A pin that cannot be judged stays and the run says so, and another of the
// same report still moves.
func TestRunCannotJudge(t *testing.T) {
	const (
		released = "x/env.yaml"
		file     = "pkg:generic/x.zip?download_url=https://x.dev/x.zip"
	)

	skipped := func(field string) string {
		return strings.Replace(dep(t, omni, was, omniOld), `"warnings":[]`, field, 1)
	}

	for name, tt := range map[string]struct {
		dep, down, says string
		file            bool
	}{
		"unreachable": {
			dep: dep(t, omni, was, omniOld, offer{now, omniNew}), down: omniURL, says: errDown.Error(),
		},
		"a kind not moved": {
			dep:  dep(t, file, "v1", "sha256:"+imageOld, offer{"v2", "sha256:" + imageOld}),
			says: "pkg:generic pins", file: true,
		},
		"a failed lookup": {
			dep: skipped(`"warnings":[{"topic":"x","message":"no-result"}]`), says: "no-result",
		},
		"held, and a failed lookup": {
			dep: edited(t, held(t, dep(t, omni, was, omniOld, offer{now, omniNew})),
				`"warnings":[]`, `"warnings":[{"message":"no-result"}]`),
			says: "no-result",
		},
		"a skipped one": {
			dep: skipped(`"skipReason":"invalid-version"`), says: "invalid-version",
		},
	} {
		t.Run(name, func(t *testing.T) {
			src := workspace()
			deps := []string{tt.dep, zotMoves(t)}

			if tt.file {
				src[released] = "X: v1@sha256:" + imageOld + " # pin: " + file + "\n"

				deps = append(deps, dep(t, omni, was, omniOld))
			}

			got, err := Run(t.Context(), src, reportOf(deps...), lookups(tt.down))
			if err != nil {
				t.Fatal(err)
			}

			if len(got.Unjudged) != 1 || !strings.Contains(got.Err().Error(), tt.says) {
				t.Errorf("Unjudged = %q; want one saying %q", got.Unjudged, tt.says)
			}

			if !maps.Equal(got.Written, map[string]string{zotFile: zotMoved}) || len(got.Refused) > 0 {
				t.Errorf("Run = %+v; want zot alone to move", got)
			}
		})
	}
}

// A run with a pin refused, one that could not be judged and one that moves
// writes the last, and its error names the other two.
func TestRunMixed(t *testing.T) {
	const downFile, down = "d/env.yaml", "https://github.com/o/down"

	src := workspace()
	src[downFile] = "D: v1.0.0@sha1:" + zotOld + " # pin: pkg:github/o/down\n"

	got, err := Run(t.Context(), src, reportOf(
		dep(t, omni, was, omniOld, offer{missing, omniNew}),
		dep(t, "pkg:github/o/down", "v1.0.0", zotOld, offer{newer, zotNew}),
		zotMoves(t),
	), lookups(down))
	if err != nil {
		t.Fatal(err)
	}

	if !maps.Equal(got.Written, map[string]string{zotFile: zotMoved}) {
		t.Errorf("Written = %v; want zot alone", got.Written)
	}

	err = got.Err()
	if err == nil {
		t.Fatal("Err = nil; want the pin that could not be judged")
	}

	for _, want := range []string{
		"pkg:github/o/down at v1.0.0", errDown.Error(), RuleMissing, omniFile,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Err = %v; want it to say %q", err, want)
		}
	}
}

// A pin the report has no entry for could not be judged, and is named once
// however many files hold it; another that the report lists still moves.
func TestRunUnlisted(t *testing.T) {
	src := workspace()
	src["b/env.yaml"] = "A: " + was + "@sha1:" + omniOld + " # pin: " + omni + "\n"

	got, err := Run(t.Context(), src, reportOf(zotMoves(t)), lookups(""))
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Unjudged) != 1 || !strings.Contains(got.Unjudged[0], omni+" at "+was) ||
		!strings.Contains(got.Unjudged[0], "no entry") {
		t.Errorf("Unjudged = %q; want omni alone, with no entry", got.Unjudged)
	}

	if !maps.Equal(got.Written, map[string]string{zotFile: zotMoved}) || got.Err() == nil {
		t.Errorf("Run = %+v; want zot to move and an error", got)
	}
}

// An entry about a file says nothing of the same pin in another, which could not be
// judged, and each other file is named.
func TestRunUnlistedFile(t *testing.T) {
	src := workspace()
	for _, file := range []string{"b/env.yaml", "c/env.yaml"} {
		src[file] = "A: " + was + "@sha1:" + omniOld + " # pin: " + omni + "\n"
	}

	src["b/env.yaml"] += "B" + src["b/env.yaml"]

	got, err := Run(t.Context(), src, reportOf(zotMoves(t),
		of(t, omniFile, dep(t, omni, was, omniOld, offer{now, omniNew}))), lookups(""))
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Unjudged) != 2 || !strings.Contains(got.Unjudged[0], " in b/env.yaml: ") ||
		!strings.Contains(got.Unjudged[1], " in c/env.yaml: ") {
		t.Errorf("Unjudged = %q; want one for each file with no entry", got.Unjudged)
	}

	if moved := slices.Sorted(maps.Keys(got.Written)); !slices.Equal(moved,
		[]string{omniFile, zotFile}) {
		t.Errorf("Written = %v; want omni's file and zot's", moved)
	}
}

// Nothing to do is no refusal: a package with no update, one whose update is
// what it is pinned at, and one the configuration holds.
func TestRunStays(t *testing.T) {
	for name, entry := range map[string]string{
		"no update": dep(t, omni, was, omniOld),
		"the same":  dep(t, omni, was, omniOld, offer{was, omniOld}),
		"disabled": strings.Replace(dep(t, omni, was, omniOld), `"warnings":[]`,
			`"skipReason":"disabled"`, 1),
		"held": held(t, dep(t, omni, was, omniOld, offer{now, omniNew})),
		"two held": held(t, dep(t, omni, was, omniOld, offer{now, omniNew},
			offer{doubted, zotNew})),
		// An image's latest is no version, so Renovate names none for it.
		"no version": edited(t, dep(t, omni, was, omniOld), `"currentVersion":"`+was+`",`, ""),
	} {
		got, err := Run(t.Context(), workspace(), reportOf(entry, dep(t, zot, "v2.1.23", zotOld)),
			lookups(omniURL))
		if err != nil || len(got.Written)+len(got.Refused) > 0 || got.Err() != nil ||
			!slices.Equal(got.Examined, []string{omniFile, zotFile}) {
			t.Errorf("%s: Run = %+v, %v; want both examined and nothing moved", name, got, err)
		}
	}
}

// A version the report offers moves the pin though it holds a newer one back.
// While it holds the only newer one, what the pin's own tag names now is still
// judged.
func TestRunHeldBeside(t *testing.T) {
	pending := `{"newValue":"` + doubted + `","newDigest":"` + zotNew + `","pendingChecks":true}`

	for name, tt := range map[string]struct {
		offered offer
		moves   bool
		rule    string
	}{
		"an older one": {offer{now, omniNew}, true, ""},
		"a moved tag":  {offer{was, omniNew}, false, RuleMoved},
	} {
		t.Run(name, func(t *testing.T) {
			entry := edited(t, dep(t, omni, was, omniOld, tt.offered), `"updates":[`,
				`"updates":[`+pending+`,`)

			got, err := Run(t.Context(), workspace(), reportOf(entry, zotMoves(t)), lookups(""))
			if err != nil {
				t.Fatal(err)
			}

			if _, moved := got.Written[omniFile]; moved != tt.moves {
				t.Errorf("Written = %v; want omni moved: %v", got.Written, tt.moves)
			}

			ended(t, got, tt.moves, tt.rule, "")
		})
	}
}

// What a report says went wrong may be of any pin, so the run could not run,
// saying it once, and the pins it offers still move.
func TestRunProblems(t *testing.T) {
	const why = "rate limited"

	listed := `"problems": [{"level":40,"msg":"` + why + `"},{"level":40}]`

	report := reportOf(dep(t, omni, was, omniOld), zotMoves(t))
	for name, text := range map[string]string{
		"of the run":        strings.Replace(report, `"problems": []`, listed, 1),
		"of the repository": edited(t, report, "      \"problems\": []", "      "+listed),
		"of both":           edited(t, report, `"problems": []`, listed),
	} {
		got, err := Run(t.Context(), workspace(), text, lookups(""))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if len(got.Unjudged) != 2 || got.Err() == nil ||
			strings.Count(got.Err().Error(), why) != 1 ||
			!strings.Contains(got.Err().Error(), "no message") {
			t.Errorf("%s: Unjudged = %q; want each problem once", name, got.Unjudged)
		}

		if !maps.Equal(got.Written, map[string]string{zotFile: zotMoved}) {
			t.Errorf("%s: Written = %v; want zot moved", name, got.Written)
		}
	}
}

// A report that cannot be trusted stops the run, whatever else it offers.
func TestRunRefusesReport(t *testing.T) {
	const noPackage, twoEntries = "no package", "two entries"

	moves := offer{now, omniNew}

	for name, tt := range map[string]struct{ report, says string }{
		"not JSON":       {"{", "read the report"},
		"no package":     {reportOf(), noPackage},
		"another file":   {`{"components": []}`, noPackage},
		"no purl":        {reportOf(zotMoves(t), dep(t, "siderolabs/omni", was, omniOld)), "no purl"},
		"no pin":         {reportOf(zotMoves(t), dep(t, omni, "v1.0.0", omniOld)), "another tree"},
		"another commit": {reportOf(zotMoves(t), dep(t, omni, was, zotOld)), "another tree"},
		"two digests of a version": {
			reportOf(zotMoves(t), dep(t, omni, was, omniOld, moves, offer{now, zotNew})),
			now + " with two digests",
		},
		twoEntries: {
			reportOf(zotMoves(t), dep(t, omni, was, omniOld, moves), dep(t, omni, was, omniOld)),
			twoEntries,
		},
		"two entries for a file": {
			reportOf(of(t, omniFile, dep(t, omni, was, omniOld, moves)),
				of(t, omniFile, dep(t, omni, was, omniOld))),
			twoEntries + " for " + omni + " at " + was + "@" + omniOld + " in " + omniFile,
		},
		"a file's after every file's": {
			reportOf(dep(t, omni, was, omniOld), of(t, omniFile, dep(t, omni, was, omniOld, moves))),
			twoEntries,
		},
		"every file's after a file's": {
			reportOf(of(t, omniFile, dep(t, omni, was, omniOld, moves)), dep(t, omni, was, omniOld)),
			twoEntries,
		},
		"a file without the pin": {
			reportOf(zotMoves(t), of(t, zotFile, dep(t, omni, was, omniOld, moves))),
			omniOld + " in " + zotFile + ", so the report is of another tree",
		},
	} {
		got, err := Run(t.Context(), workspace(), tt.report, lookups(""))
		if err == nil || got != nil || !strings.Contains(err.Error(), tt.says) {
			t.Errorf("%s: Run = %+v, %v; want an error saying %q", name, got, err, tt.says)
		}
	}
}

// Each kind of pin apply does not move is named by what it is.
func TestRunNamesKinds(t *testing.T) {
	for purl, tt := range map[string]struct{ value, version, digest, says string }{
		"pkg:github/o/r": {
			now + "@sha256:" + imageOld, now, imageOld, "file without its digest",
		},
		"pkg:github/o/r?file_name=x": {"v1", "v1", "", "file without its digest"},
		"pkg:pypi/x":                 {"3.10.3", "3.10.3", "", "no package registers"},
		"pkg:oci/x?repository_url=example.com/x": {
			"example.com/x:1.27", "1.27", "", "image without its digest: write it after the tag",
		},
	} {
		src := tree.Files{"a.yaml": "a: " + tt.value + " # pin: " + purl + "\n"}

		got, err := Run(t.Context(), src,
			reportOf(dep(t, purl, tt.version, tt.digest, offer{"v2", omniNew})), lookups(""))
		if err != nil || len(got.Written) > 0 || got.Err() == nil ||
			!strings.Contains(got.Err().Error(), tt.says) {
			t.Errorf("%s: Run = %+v, %v; want it unjudged, saying %q", purl, got, err, tt.says)
		}
	}
}

// imageAt returns the line of a pin of the image of repository, at tag and hex.
func imageAt(repository, tag, hex string) string {
	name := repository[strings.LastIndex(repository, "/")+1:]

	return "X: " + tag + "@sha256:" + hex + " # pin: pkg:oci/" + name + "?repository_url=" +
		repository + "\n"
}

// An image moves with its digest, as an image of a newer version or as what a
// floating tag names now, and one that must not is refused by its rule or, when
// that is not known, not judged.
func TestRunImages(t *testing.T) {
	const imageFile = "x/env.yaml"

	for name, tt := range map[string]struct {
		repository, tag string
		offers          []offer
		down            string
		// moves is the tag the image moves to, or empty when it stays, by rule or
		// because it was not judged; says is what the run says of it then.
		moves, rule, says string
	}{
		"a newer version": {offers: []offer{{newer, imageNew}}, moves: newer},
		"a rebuilt version": {
			offers: []offer{{first, imageNew}}, rule: RuleMoved, says: byHand,
		},
		"rebuilt, and a newer version": {
			offers: []offer{{newer, imageNew}, {first, imageNew}}, moves: newer,
		},
		"a name":      {tag: latest, offers: []offer{{latest, imageNew}}, moves: latest},
		"a minor tag": {tag: minor, offers: []offer{{minor, imageNew}}, moves: minor},
		"a date": {
			tag: "20261212", offers: []offer{{"20261212", imageNew}}, rule: RuleMoved, says: "20261212",
		},
		"latest, since moved on": {
			tag: latest, offers: []offer{{latest, zotNew}}, rule: RuleDigest, says: imageNew,
		},
		"no such tag": {offers: []offer{{missing, imageNew}}, rule: RuleMissing, says: missing},
		"another digest": {
			offers: []offer{{newer, imageOld}}, rule: RuleDigest, says: imageNew,
		},
		"a downgrade": {offers: []offer{{older, imageNew}}, rule: RuleDowngrade, says: older},
		"unsigned": {
			repository: unsigned, offers: []offer{{newer, imageNew}},
			rule: RuleSignature, says: whyUnsigned,
		},
		"an unchecked signature": {
			repository: unchecked, offers: []offer{{newer, imageNew}}, says: errNoLog.Error(),
		},
		"unreachable": {
			offers: []offer{{newer, imageNew}}, down: imageRepository, says: errDown.Error(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			repository, tag := cmp.Or(tt.repository, imageRepository), cmp.Or(tt.tag, first)
			line := imageAt(repository, tag, imageOld)
			_, purl, _ := strings.Cut(strings.TrimSpace(line), "# pin: ")

			for i := range tt.offers {
				tt.offers[i].digest = "sha256:" + tt.offers[i].digest
			}

			got, err := Run(t.Context(), tree.Files{imageFile: line, zotFile: workspace()[zotFile]},
				reportOf(dep(t, purl, tag, "sha256:"+imageOld, tt.offers...), zotMoves(t)),
				lookups(tt.down))
			if err != nil {
				t.Fatal(err)
			}

			want := map[string]string{zotFile: zotMoved}
			if tt.moves != "" {
				want[imageFile] = imageAt(repository, tt.moves, imageNew)
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %v; want %v", got.Written, want)
			}

			ended(t, got, tt.moves != "", tt.rule, tt.says)
		})
	}
}

// ended fails t unless got says of the one pin that is not zot's what it should:
// nothing when it moves, or else that it is refused by rule, or not judged when
// rule is empty, for a reason that holds says.
func ended(t *testing.T, got *Result, moves bool, rule, says string) {
	t.Helper()

	refused, unjudged := "", strings.Join(got.Unjudged, "")
	if len(got.Refused) == 1 && got.Refused[0].Rule == rule {
		refused = got.Refused[0].Message
	}

	switch {
	case rule != "":
		if refused == "" || !strings.Contains(refused, says) || unjudged != "" {
			t.Errorf("Run = %+v; want it refused by %s, saying %q", got, rule, says)
		}
	case !strings.Contains(unjudged, says) || (unjudged == "") != moves || len(got.Refused) > 0:
		t.Errorf("Run = %+v; want it to say %q", got, says)
	}
}

// A Git tag that moved is refused whatever its name, since a tool is built from
// the commit it names.
func TestRunRefusesMovedName(t *testing.T) {
	src := tree.Files{omniFile: "OMNI: " + latest + "@sha1:" + omniOld + " # pin: " + omni + "\n"}

	got, err := Run(t.Context(), src,
		reportOf(dep(t, omni, latest, omniOld, offer{latest, omniNew})), lookups(""))
	if err != nil || len(got.Refused) != 1 || got.Refused[0].Rule != RuleMoved {
		t.Errorf("Run = %+v, %v; want it refused by %s", got, err, RuleMoved)
	}
}

// A pin whose setter names a file is refused, whatever its kind, and names the
// file to change; one with no update is examined as any other.
func TestRunFollows(t *testing.T) {
	const (
		engineFile, engine = "e/env.yaml", "registry.dagger.io/engine"
		purl               = "pkg:oci/engine?repository_url=" + engine
		cli                = "pkg:github/dagger/dagger?file_name=x.tar.gz"
	)

	src := tree.Files{
		engineFile: "image: " + engine + ":v1.0.0@sha256:" + imageOld + " # pin: " + purl +
			" # kpt-set: " + engine + ":${dagger.toml}@${dagger.toml@digest}\n" +
			"cli: v1.0.0@sha256:" + imageOld + " # pin: " + cli +
			" # kpt-set: ${dagger.toml}@${dagger.toml@linux/amd64}\n",
		zotFile: workspace()[zotFile],
	}

	got, err := Run(t.Context(), src, reportOf(
		dep(t, purl, first, imageOld, offer{newer, imageNew}),
		dep(t, cli, first, imageOld, offer{newer, imageNew}),
		zotMoves(t),
	), lookups(engine))
	if err != nil {
		t.Fatal(err)
	}

	if !maps.Equal(got.Written, map[string]string{zotFile: zotMoved}) || got.Err() != nil ||
		len(got.Refused) != 2 {
		t.Fatalf("Run = %+v; want zot alone to move and two refused", got)
	}

	for _, r := range got.Refused {
		if r.Rule != RuleFollows || r.File != engineFile || !strings.Contains(r.Message, "dagger.toml") {
			t.Errorf("Refused = %+v; want %s, naming dagger.toml", r, RuleFollows)
		}
	}

	got, err = Run(t.Context(), src, reportOf(dep(t, purl, first, imageOld),
		dep(t, cli, first, imageOld), dep(t, zot, "v2.1.23", zotOld)), lookups(engine))
	if err != nil || len(got.Refused)+len(got.Written) > 0 || got.Err() != nil {
		t.Errorf("Run = %+v, %v; want nothing to do", got, err)
	}
}

// releaseFiles are the files of releases that lookups know.
var releaseFiles = map[ReleaseFile]Sums{
	{fileRepository, "v1.1.0", "r-v1.1.0.zip"}: {
		Digest: "sha256:" + imageNew, Listed: []Listed{{"GitHub", "sha256:" + imageNew}},
	},
	{fileRepository, first, "r-v1.0.0.zip"}: {Digest: "sha256:" + imageNew},
	{fileRepository, doubted, "r-v2.0.0.zip"}: {
		Digest: "sha256:" + imageNew,
		Listed: []Listed{{"GitHub", "sha256:" + imageNew}, {"SHA256SUMS", "sha256:" + imageOld}},
	},
	{fileRepository, unsignedTag, "r-v3.0.0.zip"}:      {Digest: "sha256:" + imageNew},
	{fileRepository, uncheckedTag, "r-v4.0.0.zip"}:     {Digest: "sha256:" + imageNew},
	{fileRepository, bundle, fixedFile}:                {Digest: "sha256:" + imageNew},
	{fileRepository, "other-bundle-v2.0.0", fixedFile}: {Digest: "sha256:" + imageNew},
}

// A file of a release moves to the digest of its bytes, which the report may
// leave out, and the value that holds its name moves with it, in whichever file
// holds that. One that must not move is refused by its rule or, when that is not
// known, not judged, and then its name stays too.
func TestRunFiles(t *testing.T) {
	const (
		pinFile, nameFile = "r/env.yaml", "r/name.yaml"
		setter            = "https://github.com/o/r/releases/latest/download/"
		pattern           = "r-*.zip"
	)

	at := func(pattern, tag, hex string) string {
		return "R: " + tag + "@sha256:" + hex + " # pin: pkg:github/o/r?file_name=" + pattern +
			" # kpt-set: ${" + setter + pattern + "}\n"
	}
	named := func(name string) string {
		return "NAME: " + name + " # kpt-set: ${" + setter + pattern + "?asset}\n" +
			"OTHER: s-v1.0.0.zip # kpt-set: ${" + setter + "s-*.zip?asset}\n"
	}

	for name, tt := range map[string]struct {
		pattern, tag, down string
		offered            offer
		moves, rule, says  string
	}{
		"a newer version":    {offered: offer{newer, "sha256:" + imageNew}, moves: newer},
		"no digest reported": {offered: offer{newer, ""}, moves: newer},
		"a name before it": {
			pattern: fixedFile, tag: "r-bundle-v1.0.0", offered: offer{bundle, imageNew},
			moves: bundle,
		},
		"another name before it": {
			pattern: fixedFile, tag: "r-bundle-v1.0.0", offered: offer{"other-bundle-v2.0.0", imageNew},
			rule: RuleOrder, says: byHand,
		},
		"another digest reported": {
			offered: offer{newer, imageOld}, rule: RuleDigest, says: imageNew,
		},
		"another checksum listed": {
			offered: offer{doubted, imageNew}, rule: RuleChecksum,
			says: "SHA256SUMS lists sha256:" + imageOld,
		},
		"no such file": {offered: offer{missing, imageNew}, rule: RuleMissing, says: "r-v9.9.9.zip"},
		"a replaced file": {
			offered: offer{first, imageNew}, rule: RuleMoved, says: byHand,
		},
		"an older version": {offered: offer{older, imageNew}, rule: RuleDowngrade, says: older},
		"unsigned": {
			offered: offer{unsignedTag, imageNew}, rule: RuleSignature, says: whyUnsigned,
		},
		"an unchecked signature": {
			offered: offer{uncheckedTag, imageNew}, says: errNoLog.Error(),
		},
		"a repository down": {
			offered: offer{newer, imageNew}, down: fileRepository, says: errDown.Error(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			pattern, tag := cmp.Or(tt.pattern, pattern), cmp.Or(tt.tag, first)
			src := tree.Files{
				pinFile: at(pattern, tag, imageOld), nameFile: named("r-v1.0.0.zip"),
				zotFile: workspace()[zotFile],
			}
			purl := "pkg:github/o/r?file_name=" + marker.FileName(pattern, tag)

			got, err := Run(t.Context(), src, reportOf(
				dep(t, purl, tag, "sha256:"+imageOld, tt.offered), zotMoves(t)), lookups(tt.down))
			if err != nil {
				t.Fatal(err)
			}

			want := map[string]string{zotFile: zotMoved}
			if tt.moves != "" {
				want[pinFile] = at(pattern, tt.moves, imageNew)
			}

			if tt.moves == newer {
				want[nameFile] = named("r-v1.1.0.zip")
			}

			if !maps.Equal(got.Written, want) {
				t.Errorf("Written = %v; want %v", got.Written, want)
			}

			ended(t, got, tt.moves != "", tt.rule, tt.says)
		})
	}
}

// The value that holds a file's name may stand in the file of its pin.
func TestRunRenamesBesideThePin(t *testing.T) {
	const (
		envFile = "r/env.yaml"
		setter  = "https://github.com/o/r/releases/latest/download/r-*.zip"
	)

	at := func(tag, hex string) string {
		return "R: " + tag + "@sha256:" + hex + " # pin: pkg:github/o/r?file_name=r-*.zip # kpt-set: ${" +
			setter + "}\nR_NAME: r-" + tag + ".zip # kpt-set: ${" + setter + "?asset}\n"
	}

	got, err := Run(t.Context(), tree.Files{envFile: at(first, imageOld)}, reportOf(
		dep(t, "pkg:github/o/r?file_name=r-v1.0.0.zip", first, imageOld, offer{newer, imageNew}),
	), lookups(""))
	if err != nil || got.Err() != nil || got.Written[envFile] != at(newer, imageNew) {
		t.Errorf("Run = %+v, %v; want the pin and the name moved", got, err)
	}
}

// Each value that holds a file's name moves with the pin whose file it names, so
// of one file pinned at two versions the name of the pin that stays does too. Where
// a name can't be told to be of a pin, or one setter would write two, the pins of
// that file could not be judged, and stay.
func TestRunPairsNamesWithPins(t *testing.T) {
	const (
		setter = "https://github.com/o/r/releases/latest/download/r-*.zip"
		one    = "one/env.yaml"
		two    = "two/env.yaml"
	)

	pin := func(tag, hex string) string {
		return "R: " + tag + "@sha256:" + hex + " # pin: pkg:github/o/r?file_name=r-*.zip # kpt-set: ${" +
			setter + "}\n"
	}
	name := func(tag string) string {
		return "R_NAME: r-" + tag + ".zip # kpt-set: ${" + setter + "?asset}\n"
	}
	again := func(tag string) string { return "AGAIN: " + strings.TrimPrefix(name(tag), "R_NAME: ") }

	// byTag returns text with another setter that names the same file.
	byTag := func(text string) string {
		return strings.ReplaceAll(text, "latest/download", "download")
	}

	for title, tt := range map[string]struct {
		source, want tree.Files
		says         string
	}{
		"two versions, one moves": {
			source: tree.Files{
				one: pin(first, imageOld) + name(first), two: pin(older, imageOld) + name(older),
			},
			want: tree.Files{one: pin(newer, imageNew) + name(newer)},
		},
		"a name of no pin": {
			source: tree.Files{one: pin(first, imageOld), two: name(missing)},
			says:   "R_NAME of two/env.yaml names r-" + missing + ".zip, which is the file of no pin",
		},
		"a name of another repository's pin": {
			source: tree.Files{
				one: pin(first, imageOld),
				two: strings.ReplaceAll(pin(missing, imageOld), "/o/r", "/o/other") + name(missing),
			},
			says: "R_NAME of two/env.yaml names r-" + missing + ".zip, which is the file of no pin",
		},
		"two setters, two names": {
			source: tree.Files{
				one: pin(first, imageOld) + name(first) + byTag(again(older)), two: pin(older, imageOld),
			},
			want: tree.Files{one: pin(newer, imageNew) + name(newer) + byTag(again(older))},
		},
		"one setter, two names": {
			source: tree.Files{
				one: pin(first, imageOld) + name(first) + again(older), two: pin(older, imageOld),
			},
			says: "one/env.yaml names the file at two versions by one setter",
		},
		"one setter, one name twice": {
			source: tree.Files{one: pin(first, imageOld) + name(first) + again(first)},
			want:   tree.Files{one: pin(newer, imageNew) + name(newer) + again(newer)},
		},
	} {
		t.Run(title, func(t *testing.T) {
			deps := []string{
				dep(t, "pkg:github/o/r?file_name=r-"+first+".zip", first, imageOld, offer{newer, imageNew}),
			}
			if strings.Contains(tt.source[one]+tt.source[two], pin(older, imageOld)) {
				deps = append(deps, dep(t, "pkg:github/o/r?file_name=r-"+older+".zip", older, imageOld))
			}

			got, err := Run(t.Context(), tt.source, reportOf(deps...), lookups(""))
			if err != nil {
				t.Fatal(err)
			}

			if !maps.Equal(got.Written, tt.want) {
				t.Errorf("Written = %v; want %v", got.Written, tt.want)
			}

			ended(t, got, tt.says == "", "", tt.says)
		})
	}
}

// Where the report tells the pins of one file at one version apart, each name moves
// with the pin in its own file. One in a file with no such pin has none to follow, so
// none of them could be judged.
func TestRunNamesFileByFile(t *testing.T) {
	const (
		setter          = "https://github.com/o/r/releases/latest/download/r-*.zip"
		one, two, alone = "one/env.yaml", "two/env.yaml", "three/name.yaml"
		purl            = "pkg:github/o/r?file_name=r-v1.0.0.zip"
	)

	named := func(tag string) string {
		return "R_NAME: r-" + tag + ".zip # kpt-set: ${" + setter + "?asset}\n"
	}
	at := func(tag, hex string) string {
		return "R: " + tag + "@sha256:" + hex + " # pin: pkg:github/o/r?file_name=r-*.zip # kpt-set: ${" +
			setter + "}\n" + named(tag)
	}
	text := reportOf(of(t, one, dep(t, purl, first, imageOld, offer{newer, imageNew})),
		of(t, two, dep(t, purl, first, imageOld)))
	src := tree.Files{one: at(first, imageOld), two: at(first, imageOld)}

	got, err := Run(t.Context(), src, text, lookups(""))
	if err != nil || got.Err() != nil ||
		!maps.Equal(got.Written, map[string]string{one: at(newer, imageNew)}) {
		t.Errorf("Run = %+v, %v; want %s alone to move, with its name", got, err, one)
	}

	src[alone] = named(first)

	got, err = Run(t.Context(), src, text, lookups(""))
	if err != nil {
		t.Fatal(err)
	}

	ended(t, got, false, "", "R_NAME of "+alone+" names r-v1.0.0.zip, which other files pin")
}
