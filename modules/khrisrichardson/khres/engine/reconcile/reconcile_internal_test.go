// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/ownership"
)

// The files most tests' generators read and write: a test changes inFile to
// affect them, and copiedOnce is inFile's contents, 1, copied once with a +.
const (
	inFile     = "in"
	outFile    = "out"
	copiedOnce = "1+"
	// readyGen writes isReady to the file another generator fails without.
	readyGen = "b/ready"
	isReady  = "yes"
	// ranBefore is how the log names a Network generator whose input changed after its run.
	ranBefore = "ran before what it reads last changed"
)

// Generators of the tests that run x/first, then x/second.
const (
	firstGen  = "x/first"
	secondGen = "x/second"
)

// delta is a change of the fake workspace: each file's new contents.
type delta map[string]string

// fake is a workspace of files whose generators are Go functions.
type fake struct {
	files map[string]string
	// gens returns the generators of files, each with what it does.
	gens func(files map[string]string) map[string]fakeGen
	mu   sync.Mutex
	ran  []string
}

// fakeGen is a generator of the fake workspace.
type fakeGen struct {
	Generator

	do func(files map[string]string) delta
	// fail, when set, is the generator's own failure on files, or nil; a
	// failure that is a failed is one of its own, any other one its
	// declaration's.
	fail func(files map[string]string) error
}

// match reports whether pattern matches file, with ** standing for any
// directories, as the engine matches.
func match(pattern, file string) bool {
	if rest, ok := strings.CutPrefix(pattern, "**/"); ok {
		for f := file; ; {
			if match(rest, f) {
				return true
			}

			_, after, ok := strings.Cut(f, "/")
			if !ok {
				return false
			}

			f = after
		}
	}

	if pattern == "**" {
		return true
	}

	ok, _ := path.Match(pattern, file)

	return ok
}

func matchesAny(patterns []string, file string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool { return match(p, file) })
}

func (f *fake) Generators(context.Context) (map[string]Generator, error) {
	out := map[string]Generator{}

	gens := f.gens(f.files)
	for name := range gens {
		out[name] = gens[name].Generator
	}

	return out, nil
}

func (f *fake) Matching(_ context.Context, patterns []string) ([]string, error) {
	var out []string

	for _, file := range slices.Sorted(maps.Keys(f.files)) {
		if matchesAny(patterns, file) {
			out = append(out, file)
		}
	}

	return out, nil
}

func (f *fake) Written(
	_ context.Context, files model.Files, among func(string) bool,
) ([]ownership.Write, error) {
	var out []ownership.Write

	for _, o := range files.Outputs {
		// As ownership.Written, it leaves out a claim that yields to every
		// other, which orders nothing.
		if o.Kind == model.Shared && o.Part.Normalizes() {
			continue
		}

		for _, file := range slices.Sorted(maps.Keys(f.files)) {
			if matchesAny(o.Paths, file) && among(file) {
				out = append(out, ownership.Write{File: file, Whole: o.Kind == model.Exclusive})
			}
		}
	}

	return out, nil
}

func (f *fake) Run(_ context.Context, name string, _ ownership.Declarations) (delta, error) {
	f.mu.Lock()
	f.ran = append(f.ran, name)
	f.mu.Unlock()

	g := f.gens(f.files)[name]
	if g.fail != nil {
		if err := g.fail(maps.Clone(f.files)); err != nil {
			return nil, err
		}
	}

	out := delta{}

	for file, contents := range g.do(maps.Clone(f.files)) {
		if f.files[file] != contents {
			out[file] = contents
		}
	}

	return out, nil
}

func (f *fake) Digest(context.Context) (string, error) {
	var b strings.Builder
	for _, file := range slices.Sorted(maps.Keys(f.files)) {
		fmt.Fprintf(&b, "%q=%q\n", file, f.files[file])
	}

	return b.String(), nil
}

func (f *fake) Apply(d delta) {
	maps.Copy(f.files, d)
}

func (*fake) Changed(_ context.Context, d delta) ([]string, error) {
	return slices.Sorted(maps.Keys(d)), nil
}

func (f *fake) Declares(ctx context.Context, d delta) (bool, error) {
	return f.Affects(ctx, d, model.ModuleFiles)
}

func (*fake) Affects(_ context.Context, d delta, patterns []string) (bool, error) {
	if patterns == nil {
		return len(d) > 0, nil
	}

	for file := range d {
		if matchesAny(patterns, file) {
			return true, nil
		}
	}

	return false, nil
}

// copies returns a generator that reads from and writes to, whole, the
// contents of from with suffix added.
func copies(from, to, suffix string) fakeGen {
	return fakeGen{
		Files: model.Files{
			Inputs:  []string{from},
			Outputs: []model.Output{{Kind: model.Exclusive, Paths: []string{to}}},
		},
		do: func(files map[string]string) delta { return delta{to: files[from] + suffix} },
	}
}

// A change affects the generators that read it, whose changes affect the next,
// and no other.
func TestReconcileChain(t *testing.T) {
	const other = "other"

	f := &fake{
		files: map[string]string{inFile: "1", "mid": "", outFile: "", other: ""},
		gens: func(map[string]string) map[string]fakeGen {
			return map[string]fakeGen{
				firstGen:  copies(inFile, "mid", "+"),
				secondGen: copies("mid", outFile, "+"),
				"x/apart": copies(other, "apart", "+"),
			}
		},
	}
	if err := Settle[delta](context.Background(), f, delta{inFile: "1"}, Options{}); err != nil {
		t.Fatal(err)
	}

	ran := f.settled(t, firstGen, secondGen)
	if f.files[outFile] != "1++" || !slices.Equal(ran, []string{firstGen, secondGen}) {
		t.Errorf("out = %q after %v, want 1++ after x/first, x/second", f.files[outFile], f.ran)
	}
}

// A generator that writes into another's code runs first, whatever their
// names.
func TestReconcileOrder(t *testing.T) {
	f := &fake{
		files: map[string]string{inFile: "1", "b/main.go": "", "b.out": ""},
		gens: func(map[string]string) map[string]fakeGen {
			b := copies(inFile, "b.out", "")
			b.Code = []string{"b/*.go"}
			b.do = func(files map[string]string) delta {
				return delta{"b.out": files[inFile] + files["b/main.go"]}
			}

			return map[string]fakeGen{
				"a/b":     b,
				"z/coder": copies(inFile, "b/main.go", "code"),
			}
		},
	}
	if err := Settle[delta](context.Background(), f, nil, Options{All: true}); err != nil {
		t.Fatal(err)
	}

	ran := f.settled(t, "a/b", "z/coder")
	if !slices.Equal(ran, []string{"z/coder", "a/b"}) || f.files["b.out"] != "11code" {
		t.Errorf("ran %v giving %q, want z/coder then a/b giving 11code", f.ran, f.files["b.out"])
	}
}

// A generator that fails runs again when a change affects it, and the reconcile
// fails only when its last run did.
func TestReconcileRequeues(t *testing.T) {
	const buildGen = "a/build"

	for _, fixed := range []bool{true, false} {
		f := &fake{
			files: map[string]string{inFile: "1", "ready": "", outFile: ""},
			gens: func(map[string]string) map[string]fakeGen {
				build := copies(inFile, outFile, "+")
				build.Files.Inputs = append(build.Files.Inputs, "ready")
				build.fail = func(files map[string]string) error {
					if files["ready"] != isReady {
						return GeneratorError{Err: errors.New("not ready")}
					}

					return nil
				}

				ready := isReady
				if !fixed {
					ready = "still no"
				}
				// Each reads what the other writes, so neither orders the
				// other, and build runs first by name.
				check := copies(inFile, "ready", "")
				check.writeOnly("ready", ready)
				check.Files.Inputs = append(check.Files.Inputs, outFile)

				return map[string]fakeGen{buildGen: build, readyGen: check}
			},
		}
		err := Settle[delta](context.Background(), f, delta{inFile: "1"}, Options{})

		want := []string{buildGen, readyGen, buildGen}
		ran := f.ran

		if fixed {
			want = append(want, readyGen) // affected by what build wrote
			ran = f.settled(t, buildGen)
		}

		if !slices.Equal(ran, want) {
			t.Errorf("fixed %v: ran %v, want %v", fixed, f.ran, want)
		}

		switch {
		case fixed && (err != nil || f.files[outFile] != copiedOnce):
			t.Errorf("reconcile = %v giving %q, want 1+", err, f.files[outFile])
		case !fixed && (err == nil || !strings.Contains(err.Error(), "a/build: not ready")):
			t.Errorf("reconcile = %v, want a/build's failure", err)
		}
	}
}

// A change a generator's declaration does not allow fails the reconcile at
// once.
func TestReconcileDeclarationFails(t *testing.T) {
	f := &fake{
		files: map[string]string{inFile: "1"},
		gens: func(map[string]string) map[string]fakeGen {
			bad := copies(inFile, "a.out", "")
			bad.fail = func(map[string]string) error { return errors.New("changes what it does not own") }

			return map[string]fakeGen{"a/bad": bad, "b/good": copies(inFile, "b.out", "")}
		},
	}

	err := Settle[delta](context.Background(), f, nil, Options{All: true})
	if err == nil || !strings.Contains(err.Error(), "does not own") {
		t.Errorf("reconcile = %v, want a/bad's error", err)
	}

	if _, ok := f.files["b.out"]; ok {
		t.Error("reconcile applied b/good's change, which ran beside a/bad")
	}
}

// sortedBatches returns ran with the runs from i to j, which ran beside each
// other in one batch, in no order, sorted.
func sortedBatches(ran []string, i, j int) []string {
	out := slices.Clone(ran)
	if j <= len(out) {
		slices.Sort(out[i:j])
	}

	return out
}

// settled returns what f ran until nothing was left to run, and fails the test unless it then
// ran again, which are those whose last run had changed the workspace, in the order of names.
func (f *fake) settled(t *testing.T, again ...string) []string {
	t.Helper()

	at := max(len(f.ran)-len(again), 0)
	if last := sortedBatches(f.ran, at, len(f.ran))[at:]; !slices.Equal(last, again) {
		t.Errorf("ran %v, want %v again at the end", f.ran, again)
	}

	return f.ran[:at]
}

// writeOnly makes g write contents to file, whatever it reads.
func (g *fakeGen) writeOnly(file, contents string) {
	g.Files.Outputs = []model.Output{{Kind: model.Exclusive, Paths: []string{file}}}
	g.do = func(map[string]string) delta { return delta{file: contents} }
}

// The log tells of each run, in turn, and, indented, of the reconcile's own
// steps.
func TestReconcileLog(t *testing.T) {
	f := &fake{
		files: map[string]string{inFile: "1", "mid": "", outFile: copiedOnce},
		gens: func(map[string]string) map[string]fakeGen {
			return map[string]fakeGen{
				firstGen:  copies(inFile, "mid", ""),
				secondGen: copies(inFile, outFile, "+"),
			}
		},
	}

	var log strings.Builder
	if err := Settle[delta](context.Background(), f, nil, Options{All: true, Log: &log}); err != nil {
		t.Fatal(err)
	}

	var lines []string

	for line := range strings.Lines(log.String()) {
		if !strings.HasPrefix(line, " ") {
			lines = append(lines, line)
		}
	}

	if len(lines) != 2 || !strings.HasPrefix(lines[0], "x/first: changed the workspace, in ") ||
		!strings.HasPrefix(lines[1], "x/second: changed nothing, in ") {
		t.Errorf("log = %q", log.String())
	}
}

// A Network generator runs only on request, and on request with no change to
// affect it.
func TestReconcileNetwork(t *testing.T) {
	for _, all := range []bool{false, true} {
		for _, network := range []bool{false, true} {
			f := &fake{
				files: map[string]string{inFile: "1"},
				gens: func(map[string]string) map[string]fakeGen {
					pins := copies(inFile, "pins", "+")
					pins.Files.Network = true

					return map[string]fakeGen{"x/pins": pins}
				},
			}

			err := Settle[delta](context.Background(), f, nil, Options{All: all, Network: network})
			if err != nil {
				t.Fatal(err)
			}

			if ran := len(f.ran) == 1; ran != network {
				t.Errorf("with All %v and Network %v, ran %v", all, network, f.ran)
			}
		}
	}
}

// A Network generator that declares OnChange runs, without Network, when a
// change affects it, and only then.
func TestReconcileOnChange(t *testing.T) {
	for _, start := range []delta{nil, {inFile: "1"}} {
		f := &fake{
			files: map[string]string{inFile: "0"},
			gens: func(map[string]string) map[string]fakeGen {
				accepted := copies(inFile, "accepted", "+")
				accepted.Files.Network = true
				accepted.Files.OnChange = true

				return map[string]fakeGen{"x/accepted": accepted}
			},
		}

		if err := Settle[delta](context.Background(), f, start, Options{}); err != nil {
			t.Fatal(err)
		}

		if ran := len(f.ran) == 1; ran != (start != nil) {
			t.Errorf("with the change %v, ran %v", start, f.ran)
		}
	}
}

// A Network generator runs at most once a reconcile, so two that affect each
// other, each writing something new, settle where they would never settle
// otherwise. The log names the one whose input the other then changed.
func TestReconcileNetworkOnce(t *testing.T) {
	f := &fake{
		files: map[string]string{inFile: "0", "accepted": "0"},
		gens: func(map[string]string) map[string]fakeGen {
			upgrade := copies("accepted", inFile, "+")
			upgrade.Files.Network = true
			accepted := copies(inFile, "accepted", "+")
			accepted.Files.Network = true
			accepted.Files.OnChange = true

			return map[string]fakeGen{"x/upgrade": upgrade, "y/accepted": accepted}
		},
	}

	var log strings.Builder

	err := Settle[delta](context.Background(), f, nil, Options{Network: true, Log: &log})
	if err != nil {
		t.Fatal(err)
	}

	if len(f.ran) != 2 {
		t.Errorf("ran %v, want each once", f.ran)
	}

	if !strings.Contains(log.String(), "\nx/upgrade: "+ranBefore) ||
		strings.Contains(log.String(), "y/accepted: "+ranBefore) {
		t.Errorf("log = %q, want x/upgrade alone to have run before a change", log.String())
	}
}

// A Network generator that failed runs again once what it waited for is there,
// as any other does, and no more once it succeeded.
func TestReconcileNetworkFailed(t *testing.T) {
	const pinGen = "a/pin"

	f := &fake{
		files: map[string]string{inFile: "1", "ready": "", outFile: ""},
		gens: func(map[string]string) map[string]fakeGen {
			pin := copies(inFile, outFile, "+")
			pin.Files.Network = true
			pin.Files.Inputs = append(pin.Files.Inputs, "ready")
			pin.fail = func(files map[string]string) error {
				if files["ready"] != isReady {
					return GeneratorError{Err: errors.New("not ready")}
				}

				return nil
			}
			// Each reads what the other writes, so neither orders the other,
			// and pin runs first by name.
			ready := copies(inFile, "ready", "")
			ready.writeOnly("ready", isReady)
			ready.Files.Inputs = append(ready.Files.Inputs, outFile)

			return map[string]fakeGen{pinGen: pin, readyGen: ready}
		},
	}

	var log strings.Builder

	err := Settle[delta](context.Background(), f, delta{inFile: "1"},
		Options{Network: true, Log: &log})
	if err != nil || f.files[outFile] != copiedOnce {
		t.Errorf("reconcile = %v giving %q, want 1+", err, f.files[outFile])
	}

	if strings.Contains(log.String(), ranBefore) {
		t.Errorf("log = %q, want none to have run before a change", log.String())
	}

	if want := []string{pinGen, readyGen, pinGen, readyGen}; !slices.Equal(f.ran, want) {
		t.Errorf("ran %v, want %v", f.ran, want)
	}
}

// Generators that keep writing something new are stopped.
func TestReconcileNeverSettles(t *testing.T) {
	f := &fake{
		files: map[string]string{"a": "", "b": ""},
		gens: func(map[string]string) map[string]fakeGen {
			return map[string]fakeGen{
				"x/ping": copies("a", "b", "+"),
				"x/pong": copies("b", "a", "+"),
			}
		},
	}

	err := Settle[delta](context.Background(), f, nil, Options{All: true})
	if err == nil || !strings.Contains(err.Error(), "still changes the workspace after") {
		t.Errorf("reconcile = %v, want one still changing it", err)
	}
}

// A generator that changes its own output when it runs again fails the reconcile, with its
// name and the file. One that writes the same again passes, and so
// does one that reads the network, whose sources may have changed.
func TestReconcileAgain(t *testing.T) {
	// adds reads the file it writes, which nothing it declares says.
	adds := func() fakeGen {
		g := copies(inFile, outFile, "")
		g.do = func(files map[string]string) delta { return delta{outFile: files[outFile] + "line\n"} }

		return g
	}
	network := adds()
	network.Files.Network = true

	failing := copies(inFile, outFile, "+")
	failing.fail = func(files map[string]string) error {
		if files[outFile] != "" {
			return GeneratorError{Err: errors.New("there already")}
		}

		return nil
	}

	for title, tt := range map[string]struct {
		gen  fakeGen
		says []string
	}{
		"adds a line":       {adds(), []string{firstGen + " changes its own output", outFile}},
		"writes the same":   {copies(inFile, outFile, "+"), nil},
		"reads the network": {network, nil},
		"fails on its own":  {failing, []string{firstGen + ", run again", "there already"}},
	} {
		t.Run(title, func(t *testing.T) {
			f := &fake{
				files: map[string]string{inFile: "1", outFile: ""},
				gens: func(map[string]string) map[string]fakeGen {
					return map[string]fakeGen{firstGen: tt.gen}
				},
			}

			err := Settle[delta](t.Context(), f, nil, Options{All: true, Network: true})
			if (err != nil) != (tt.says != nil) {
				t.Fatalf("reconcile = %v, want an error that says %q", err, tt.says)
			}

			for _, want := range tt.says {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("reconcile = %v, want it to say %q", err, want)
				}
			}

			if got := f.files[outFile]; strings.Count(got, "line") > 1 {
				t.Errorf("%s = %q, want nothing of the second run", outFile, got)
			}
		})
	}
}

// A generator that its own change removes can't run again, and the reconcile ends well.
func TestReconcileAgainGone(t *testing.T) {
	const module = "x/main.go"

	f := &fake{
		files: map[string]string{inFile: "1"},
		gens: func(files map[string]string) map[string]fakeGen {
			if _, ok := files[module]; ok {
				return nil
			}

			return map[string]fakeGen{firstGen: copies(inFile, module, "")}
		},
	}

	if err := Settle[delta](t.Context(), f, nil, Options{All: true}); err != nil {
		t.Fatal(err)
	}

	if ran := f.settled(t); !slices.Equal(ran, []string{firstGen}) {
		t.Errorf("ran %v, want %s once", ran, firstGen)
	}
}

// Generators that bring the workspace back to where it was never settle.
func TestReconcileLoops(t *testing.T) {
	flip := func(from, to string) fakeGen {
		g := copies(from, to, "")
		g.do = func(files map[string]string) delta {
			return delta{to: map[string]string{"0": "1", "1": "0"}[files[from]]}
		}

		return g
	}
	f := &fake{
		files: map[string]string{"a": "0", "b": "0"},
		gens: func(map[string]string) map[string]fakeGen {
			return map[string]fakeGen{"x/flip": flip("a", "b"), "x/copy": copies("b", "a", "")}
		},
	}

	err := Settle[delta](context.Background(), f, nil, Options{All: true})
	if err == nil || !strings.Contains(err.Error(), "never settle") ||
		!strings.Contains(err.Error(), "x/flip") || !strings.Contains(err.Error(), "x/copy") {
		t.Errorf("reconcile = %v, want x/flip and x/copy never settle", err)
	}
}

// Generators that write into each other's code settle in no order.
func TestReconcileCycle(t *testing.T) {
	f := &fake{
		files: map[string]string{"a/main.go": "", "b/main.go": ""},
		gens: func(map[string]string) map[string]fakeGen {
			a := copies(inFile, "b/main.go", "")
			a.Code = []string{"a/*.go"}
			b := copies(inFile, "a/main.go", "")
			b.Code = []string{"b/*.go"}

			return map[string]fakeGen{"a/gen": a, "b/gen": b}
		},
	}
	err := Settle[delta](context.Background(), f, nil, Options{All: true})

	want := "a/gen writes whole b/main.go, of b/gen; b/gen writes whole a/main.go, of a/gen"
	if err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("reconcile = %v, want the loop %s", err, want)
	}
}

// A generator that writes whole a file of another's code settles with it when the other
// writes back only a part, as a floor does of a go.mod, and in either order.
func TestReconcilePartCycle(t *testing.T) {
	const registrations, floors = "a/registrations", "b/floors"

	for _, reverse := range []bool{false, true} {
		f := &fake{
			files: map[string]string{inFile: "1", "a/go.mod": "", "b/gen.go": ""},
			gens: func(map[string]string) map[string]fakeGen {
				a := copies(inFile, "b/gen.go", "")
				a.Code = []string{"a/*"}
				b := copies("b/gen.go", "a/go.mod", "")
				b.Code = []string{"b/*"}
				b.Files.Outputs[0].Kind, b.Files.Outputs[0].Part = model.Shared, model.Regions()

				return map[string]fakeGen{registrations: a, floors: b}
			},
		}

		if err := Settle[delta](
			context.Background(), f, nil, Options{All: true, Reverse: reverse},
		); err != nil {
			t.Fatalf("reverse %v: %v", reverse, err)
		}

		if f.files["b/gen.go"] == "" || f.files["a/go.mod"] != f.files["b/gen.go"] {
			t.Errorf("reverse %v: ran %v giving %v, want both on what the other wrote last",
				reverse, f.ran, f.files)
		}
	}
}

// Generators each built from what the other writes whole through a client run
// until they settle, each last on what the other wrote, in either order: a
// change inside a client affects what uses it, and no loop through one is refused.
func TestReconcileClients(t *testing.T) {
	const bindings, floors = "a/bindings", "b/floors"

	for _, reverse := range []bool{false, true} {
		f := &fake{
			files: map[string]string{inFile: "1", "a/gen.go": "", "b/pins": ""},
			gens: func(map[string]string) map[string]fakeGen {
				a := copies(inFile, "a/gen.go", "")
				a.ClientCode = []string{"b/*"}
				a.do = func(files map[string]string) delta {
					return delta{"a/gen.go": "of " + files["b/pins"]}
				}
				b := copies(inFile, "b/pins", "+")
				b.ClientCode = []string{"a/*"}

				return map[string]fakeGen{bindings: a, floors: b}
			},
		}

		if err := Settle[delta](
			context.Background(), f, nil, Options{All: true, Reverse: reverse},
		); err != nil {
			t.Fatalf("reverse %v: %v", reverse, err)
		}

		if got := f.files["a/gen.go"]; got != "of "+copiedOnce {
			t.Errorf("reverse %v: ran %v giving %q, want what the client is last", reverse, f.ran, got)
		}

		// Then a change inside the client alone, which nothing reads.
		f.ran, f.files["b/pins"] = nil, "2"
		if err := Settle[delta](
			context.Background(), f, delta{"b/pins": "2"}, Options{Reverse: reverse},
		); err != nil {
			t.Fatalf("reverse %v: %v", reverse, err)
		}

		if !slices.Contains(f.ran, bindings) {
			t.Errorf("reverse %v: a change inside a client ran %v, not %s", reverse, f.ran, bindings)
		}
	}
}

// shares returns a generator that writes its part, value, of to, a go.mod of
// another's code, from what it reads.
func shares(from, to, value string, code ...string) fakeGen {
	return fakeGen{
		Files: model.Files{
			Inputs: []string{from},
			Outputs: []model.Output{{
				Kind: model.Shared, Paths: []string{to}, Part: model.Regions(),
			}},
		},
		Code: code,
		do:   func(map[string]string) delta { return delta{to: value} },
	}
}

// Generators that each write a part of a file the other is built from run
// together, until they settle, before what is built from either.
func TestReconcileSharedLoop(t *testing.T) {
	const portGen = "x/port"

	f := &fake{
		files: map[string]string{inFile: "1", "a/go.mod": "", "b/go.mod": "", "c.out": ""},
		gens: func(map[string]string) map[string]fakeGen {
			c := copies(inFile, "c.out", "")
			c.Code = []string{"b/go.mod"}
			c.do = func(files map[string]string) delta { return delta{"c.out": files["b/go.mod"]} }

			return map[string]fakeGen{
				"a/after":  c,
				portGen:    shares(inFile, "b/go.mod", "held", "a/go.mod"),
				"y/update": shares(inFile, "a/go.mod", "latest", "b/go.mod"),
			}
		},
	}
	if err := Settle[delta](context.Background(), f, nil, Options{All: true}); err != nil {
		t.Fatal(err)
	}
	// port runs first, then update beside a/after, which port fed; update's
	// change affects port again, which changes nothing, so a/after runs once.
	want := []string{portGen, "a/after", "y/update", portGen}
	if ran := f.settled(t, "a/after", "y/update"); !slices.Equal(sortedBatches(ran, 1, 3), want) ||
		f.files["c.out"] != "held" {
		t.Errorf("ran %v giving %q, want %v giving held", f.ran, f.files["c.out"], want)
	}
}

// Generators of one module are built from the same code, so one's write into
// it, whole, orders neither, and affects the other.
func TestReconcileSameModule(t *testing.T) {
	const crdsGen = "m/crds"

	f := &fake{
		files: map[string]string{inFile: "1", "m/crd.yaml": "", "m/go.mod": ""},
		gens: func(map[string]string) map[string]fakeGen {
			crds := copies(inFile, "m/crd.yaml", "")
			crds.Code = []string{"m/*"}
			update := shares(inFile, "m/go.mod", "latest", "m/*")

			return map[string]fakeGen{crdsGen: crds, "m/update": update}
		},
	}
	if err := Settle[delta](context.Background(), f, nil, Options{All: true}); err != nil {
		t.Fatal(err)
	}

	want := []string{crdsGen, "m/update", crdsGen}
	if ran := f.settled(t, "m/update"); !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}
}

// ordered runs a group after what it depends on and before what depends on it,
// whatever the names, and breaks the remaining ties by name, or the other way.
func TestOrdered(t *testing.T) {
	const m1, m2 = "m1", "m2"

	part := func(file string) edge { return edge{File: file} }
	after := edges{
		"z": {m1: part("f")},
		m1:  {m2: part("g"), "a": part("h")},
		m2:  {m1: part("i")},
	}

	names := []string{"a", "b", m1, m2, "z"}
	for reverse, want := range map[bool][]string{
		false: {"b", "z", m1, m2, "a"},
		true:  {"z", m2, m1, "b", "a"},
	} {
		got, err := ordered(names, after, nil, reverse)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("ordered, reverse %v = %v, %v, want %v", reverse, got, err, want)
		}
	}
}

// A generator runs before one that reads what it writes, and generators that
// read what each other write run in the order their code gives, then the one
// fed by the fewest of those yet to run, whatever their names; a loop of data
// edges, even through a whole write, is no error.
func TestOrderedByData(t *testing.T) {
	part := func(file string) edge { return edge{File: file} }
	whole := func(file string) edge { return edge{File: file, Whole: true} }
	code := edges{"c": {"b": part("f")}}
	data := edges{
		"z": {"a": whole("g")},
		"a": {"b": whole("h")},
		"b": {"c": whole("i")},
		"c": {"a": part("j")},
	}

	names := []string{"a", "b", "c", "y", "z"}
	for reverse, want := range map[bool][]string{
		false: {"y", "z", "a", "c", "b"},
		true:  {"z", "y", "c", "a", "b"}, // b reads what a writes
	} {
		got, err := ordered(names, code, data, reverse)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("ordered, reverse %v = %v, %v, want %v", reverse, got, err, want)
		}
	}
}

// A change to the modules finds their generators again, and a new one runs.
func TestReconcileRediscovers(t *testing.T) {
	f := &fake{
		files: map[string]string{inFile: "1"},
		gens: func(files map[string]string) map[string]fakeGen {
			gens := map[string]fakeGen{"x/module": copies(inFile, "new/main.go", "")}
			if _, ok := files["new/main.go"]; ok {
				gens["new/gen"] = copies(inFile, "new.out", "+")
			}

			return gens
		},
	}
	if err := Settle[delta](context.Background(), f, delta{inFile: "1"}, Options{}); err != nil {
		t.Fatal(err)
	}

	ran := f.settled(t, "new/gen", "x/module")
	if !slices.Equal(ran, []string{"x/module", "new/gen"}) || f.files["new.out"] != copiedOnce {
		t.Errorf("ran %v giving %q, want x/module then new/gen giving 1+", f.ran, f.files["new.out"])
	}
}

// Of generators that read what each other write, one that reads what the
// others write, as transform/docs reads every module, waits for them.
func TestOrderedReaderLast(t *testing.T) {
	const sdk, bindings, docs = "sdk", "bindings", "docs"

	part := func(file string) edge { return edge{File: file} }
	code := edges{sdk: {bindings: part("b/dagger.gen.go"), docs: part("d/dagger.gen.go")}}

	data := edges{
		bindings: {sdk: part("b/commands.gen.go"), docs: part("b/commands.gen.go")},
		sdk:      {docs: part("b/dagger.gen.go")},
	}
	for _, reverse := range []bool{false, true} {
		got, err := ordered([]string{bindings, docs, sdk}, code, data, reverse)
		if want := []string{sdk, bindings, docs}; err != nil || !slices.Equal(got, want) {
			t.Errorf("ordered, reverse %v = %v, %v, want %v", reverse, got, err, want)
		}
	}
}

// A pending generator waits while another pending one writes for it, outside
// a group of them that write for each other, and the order decides within one.
func TestNextWaitsForWhatFeedsIt(t *testing.T) {
	const docs, tool, other = "docs", "tool", "other"

	part := func(file string) edge { return edge{File: file} }
	gens := map[string]Generator{docs: {}, tool: {}, other: {}}

	order := []string{docs, tool, other}
	for _, c := range []struct {
		feeds   edges
		pending []string
		want    string
	}{
		{edges{tool: {docs: part("m")}}, []string{docs, tool}, tool},
		{edges{tool: {docs: part("m")}, docs: {tool: part("r")}}, []string{docs, tool}, docs},
		{edges{tool: {docs: part("m")}}, []string{docs, other}, docs},
		{
			edges{tool: {docs: part("m"), other: part("o")}, other: {tool: part("t")}},
			[]string{docs, tool, other},
			tool,
		},
	} {
		pending := map[string]bool{}
		for _, n := range c.pending {
			pending[n] = true
		}

		got := batch(pending, plan{order, c.feeds}, gens, nil, Options{})
		if len(got) == 0 || got[0] != c.want {
			t.Errorf("batch(%v, feeds %v) = %q, want %q first", c.pending, c.feeds, got, c.want)
		}
	}
}

// Generators that run at once log to one writer, which need not be safe for
// concurrent writes, and each line arrives whole.
func TestLogfConcurrent(t *testing.T) {
	var (
		b  strings.Builder
		wg sync.WaitGroup
	)
	for i := range 50 {
		wg.Go(func() { Logf(&b, "generator %d ran\n", i) })
	}

	wg.Wait()

	if n := strings.Count(b.String(), " ran\n"); n != 50 {
		t.Errorf("got %d whole lines, want 50:\n%s", n, b.String())
	}
}

// upperCases returns a generator that lays out file, which others lay out too:
// it writes part, its own part of the contents, in upper case.
func upperCases(file, part string) fakeGen {
	return fakeGen{
		Files: model.Files{
			Inputs: []string{file},
			Outputs: []model.Output{{
				Kind: model.Shared, Paths: []string{file}, Part: model.Layout(),
			}},
		},
		do: func(files map[string]string) delta {
			return delta{file: strings.ReplaceAll(files[file], part, strings.ToUpper(part))}
		},
	}
}

// Formatters of different modules that each lay out a part of one file, as one
// formats its shell blocks, one its YAML blocks and one its prose, run at once,
// since a layout's claim orders nothing. Each has the whole file as it was, so
// one's change is applied and the others run again on it: none is lost,
// whichever comes first.
func TestReconcileFormattersOfOneFile(t *testing.T) {
	const doc = "doc.md"

	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reverse=%t", reverse), func(t *testing.T) {
			f := &fake{
				files: map[string]string{doc: "shell yaml prose"},
				gens: func(map[string]string) map[string]fakeGen {
					return map[string]fakeGen{
						"a/format": upperCases(doc, "shell"),
						"b/format": upperCases(doc, "yaml"),
						"c/format": upperCases(doc, "prose"),
					}
				},
			}

			opts := Options{All: true, Reverse: reverse}
			if err := Settle[delta](t.Context(), f, nil, opts); err != nil {
				t.Fatal(err)
			}

			if want := "SHELL YAML PROSE"; f.files[doc] != want {
				t.Errorf("settled on %q, want %q", f.files[doc], want)
			}
			// All three run, and one's change is applied, so the others run
			// again, and one's is; the third runs beside the first, and its
			// change affects the two done, which change nothing. It alone runs again at the end.
			if want := 3 + 2 + 2 + 2 + 1; len(f.ran) != want {
				t.Errorf("took %d runs, want %d: %v", len(f.ran), want, f.ran)
			}
		})
	}
}

// configured is a fake workspace whose settings give each generator of given the files it
// names, which none of them declares.
type configured struct {
	*fake

	given map[string]string
	err   error
}

func (c configured) Given(_ context.Context, d delta) (func(name string) bool, error) {
	return func(name string) bool {
		_, changed := d[c.given[name]]

		return changed
	}, c.err
}

// A change to what a setting gives a generator affects it, whether the change is the one a
// reconcile starts from or another generator's.
func TestReconcileGiven(t *testing.T) {
	const given = "given"

	gens := func(map[string]string) map[string]fakeGen {
		return map[string]fakeGen{
			// It reads what x/second writes, which it does not declare.
			firstGen: {
				Files: model.Files{Outputs: []model.Output{
					{Kind: model.Exclusive, Paths: []string{outFile}},
				}},
				do: func(files map[string]string) delta { return delta{outFile: files[given] + "+"} },
			},
			secondGen: copies(inFile, given, ""),
			"x/apart": copies("other", "apart", ""),
		}
	}

	for changed, want := range map[string][]string{
		// x/second, which writes it, puts back what it held, and x/first runs again on that:
		// what a setting gives a generator orders nothing.
		given:  {firstGen, secondGen, firstGen},
		inFile: {secondGen, firstGen}, "unread": nil,
	} {
		f := configured{
			fake:  &fake{files: map[string]string{inFile: "1", given: "2"}, gens: gens},
			given: map[string]string{firstGen: given},
		}

		if err := Settle[delta](t.Context(), f, delta{changed: "2"}, Options{}); err != nil {
			t.Fatal(err)
		}

		var again []string
		if want != nil {
			again = []string{firstGen, secondGen}
		}

		if ran := f.settled(t, again...); !slices.Equal(ran, want) {
			t.Errorf("a change to %s ran %v, want %v", changed, ran, want)
		}
	}
}

// What the settings give that cannot be told fails the reconcile.
func TestReconcileGivenFails(t *testing.T) {
	unread := errors.New("no settings")
	f := configured{
		fake: &fake{gens: func(map[string]string) map[string]fakeGen {
			return map[string]fakeGen{firstGen: copies(inFile, outFile, "")}
		}},
		err: unread,
	}

	err := Settle[delta](t.Context(), f, delta{inFile: "1"}, Options{})
	if !errors.Is(err, unread) {
		t.Errorf("Settle = %v, want %v", err, unread)
	}
}
