// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package reconcile

import (
	"context"
	"fmt"
	"math/rand/v2"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/declaration/model"
)

// The model: a workspace of a few files, each one bit, and generators, each a
// function of the files it reads and is built from that writes one file, whole
// or a part of it. That is what the reconciler sees of a generator, which
// reads only what it declares and writes only what it owns; any workspace's
// generators are such functions, of more and larger files. The model checks
// the reconciler against every schedule a system could run in.

// modelGen is a generator of the model.
type modelGen struct {
	out    int    // the file it writes
	inputs []int  // the files it reads or is built from, not out
	code   uint8  // of inputs, by bit, those it is built from
	client uint8  // of code, by bit, those it is built from through a client
	table  uint16 // its output for each value of its inputs, by bit
	whole  bool   // whether it writes out whole, or a part of it
}

// system is the generators of a model workspace of files files.
type system struct {
	files int
	gens  []modelGen
}

// output returns what g writes from the workspace state, a bit per file.
func (g modelGen) output(state uint8) uint8 {
	index := 0
	for i, in := range g.inputs {
		index |= int(state>>in&1) << i
	}

	return uint8(g.table >> index & 1)
}

// step returns state after g runs.
func (g modelGen) step(state uint8) uint8 {
	return state&^(1<<g.out) | g.output(state)<<g.out
}

// builtFrom reports whether g's own code is built from file, which orders it.
func (g modelGen) builtFrom(file int) bool {
	for i, in := range g.inputs {
		if in == file && g.code>>i&1 == 1 && g.client>>i&1 == 0 {
			return true
		}
	}

	return false
}

// fileName is the name of a file of the model.
func fileName(i int) string { return "f" + strconv.Itoa(i) }

// stateOf returns the state of the fake workspace files.
func stateOf(files map[string]string, n int) uint8 {
	var s uint8

	for i := range n {
		if files[fileName(i)] == "1" {
			s |= 1 << i
		}
	}

	return s
}

// outcome is what one reconcile of the model gave.
type outcome struct {
	state uint8
	err   error
}

// run reconciles sys from state, with start, the files changed to reach it,
// or every generator with all.
func (sys system) Run(state uint8, start []int, all, reverse bool) outcome {
	f := sys.fakeOf(state)

	d := delta{}
	for _, i := range start {
		d[fileName(i)] = f.files[fileName(i)]
	}

	err := Settle[delta](context.Background(), f, d, Options{All: all, Reverse: reverse})

	return outcome{stateOf(f.files, sys.files), err}
}

// fixed reports whether no generator changes state.
func (sys system) fixed(state uint8) bool {
	for _, g := range sys.gens {
		if g.step(state) != state {
			return false
		}
	}

	return true
}

// reachable returns the fixed points some schedule of sys reaches from s0,
// and whether some schedule never settles: a loop of states that change.
func (sys system) reachable(s0 uint8) (fixed map[uint8]bool, loops bool) {
	fixed = map[uint8]bool{}

	const (
		unseen = iota
		open
		done
	)

	mark := make([]int, 1<<sys.files)

	var visit func(s uint8)

	visit = func(s uint8) {
		mark[s] = open
		if sys.fixed(s) {
			fixed[s] = true
		}

		for _, g := range sys.gens {
			next := g.step(s)
			switch {
			case next == s:
			case mark[next] == open:
				loops = true
			case mark[next] == unseen:
				visit(next)
			}
		}

		mark[s] = done
	}
	visit(s0)

	return fixed, loops
}

// wholeLoop reports whether the generators of sys built from each other's
// output loop through one that writes its output whole: the reconciler
// refuses such a system.
func (sys system) wholeLoop() bool {
	n := len(sys.gens)

	reach := make([][]bool, n)
	for a := range reach {
		reach[a] = make([]bool, n)
		for b, g := range sys.gens {
			reach[a][b] = a != b && g.builtFrom(sys.gens[a].out)
		}
	}

	for k := range n {
		for a := range n {
			for b := range n {
				reach[a][b] = reach[a][b] || reach[a][k] && reach[k][b]
			}
		}
	}

	for a, g := range sys.gens {
		for b := range n {
			if g.whole && reach[a][b] && reach[b][a] && sys.gens[b].builtFrom(g.out) {
				return true
			}
		}
	}

	return false
}

// fakeOf returns sys at state as a fake workspace.
func (sys system) fakeOf(state uint8) *fake {
	files := map[string]string{}
	for i := range sys.files {
		files[fileName(i)] = strconv.Itoa(int(state >> i & 1))
	}

	return &fake{files: files, gens: func(map[string]string) map[string]fakeGen {
		out := map[string]fakeGen{}

		for i, g := range sys.gens {
			kind, part := model.Exclusive, model.Part{}
			if !g.whole {
				kind, part = model.Shared, model.Regions()
			}

			fg := fakeGen{Files: model.Files{
				Outputs: []model.Output{{Kind: kind, Paths: []string{fileName(g.out)}, Part: part}},
			}}
			for j, in := range g.inputs {
				switch {
				case g.client>>j&1 == 1:
					fg.ClientCode = append(fg.ClientCode, fileName(in))
				case g.code>>j&1 == 1:
					fg.Code = append(fg.Code, fileName(in))
				default:
					fg.Files.Inputs = append(fg.Files.Inputs, fileName(in))
				}
			}

			fg.do = func(files map[string]string) delta {
				return delta{fileName(g.out): strconv.Itoa(int(g.output(stateOf(files, sys.files))))}
			}
			out["m"+strconv.Itoa(i)+"/gen"] = fg
		}

		return out
	}}
}

// stats counts what the model found, for the log.
type stats struct {
	systems, runs, orderDependent, reverseFound int
}

// add adds what other counted.
func (st *stats) add(other stats) {
	st.systems += other.systems
	st.runs += other.runs
	st.orderDependent += other.orderDependent
	st.reverseFound += other.reverseFound
}

// check checks every property of sys, from every state, returning the first
// that fails.
func (sys system) check(st *stats) error {
	st.systems++

	whole := sys.wholeLoop()
	for s0 := range uint8(1 << sys.files) {
		if err := sys.checkRun(s0, nil, true, whole, st); err != nil {
			return err
		}

		if !sys.fixed(s0) {
			continue
		}
		// From a settled workspace, a change of any one file, reconciled from
		// what it reaches alone.
		for i := range sys.files {
			if err := sys.checkRun(s0^1<<i, []int{i}, false, whole, st); err != nil {
				return err
			}
		}
	}

	return nil
}

// checkRun checks one reconcile from s0 against every schedule from it: it
// settles, or reports that it never does, only when some schedule never
// settles; it refuses a system only when it loops through a whole write; and
// what it settles at is a fixed point, the only one when only one is
// reachable. A reconcile from what changed settles where every generator
// running would.
func (sys system) checkRun(s0 uint8, start []int, all, whole bool, st *stats) error {
	st.runs++
	fixed, loops := sys.reachable(s0)
	got := sys.Run(s0, start, all, false)

	where := fmt.Sprintf("%+v from %03b, changed %v", sys.gens, s0, start)
	switch {
	case got.err != nil && strings.Contains(got.err.Error(), "never settle"):
		if !loops {
			return fmt.Errorf("%s: reported it never settles, but every schedule settles", where)
		}

		return nil
	case got.err != nil && strings.Contains(got.err.Error(), "built from what another writes whole"):
		if !whole {
			return fmt.Errorf("%s: refused a loop through a whole write it has not", where)
		}

		return nil
	case got.err != nil:
		return fmt.Errorf("%s: %w", where, got.err)
	case whole:
		return fmt.Errorf("%s: took a loop through a whole write", where)
	case !sys.fixed(got.state):
		return fmt.Errorf("%s: settled at %03b, where a generator still changes it", where, got.state)
	case len(fixed) == 1 && !fixed[got.state]:
		return fmt.Errorf("%s: settled at %03b, not the one fixed point, %v", where, got.state, fixed)
	}

	if len(fixed) > 1 {
		st.orderDependent++
		if rev := sys.Run(s0, start, all, true); rev.err == nil && rev.state != got.state {
			st.reverseFound++
		}
	}

	return nil
}

// generatorsOf returns every generator of a model of files files.
func generatorsOf(files int) []modelGen {
	var out []modelGen

	for o := range files {
		var others []int

		for i := range files {
			if i != o {
				others = append(others, i)
			}
		}

		for _, inputs := range subsets(others) {
			out = appendGenerators(out, o, inputs)
		}
	}

	return out
}

// subsets returns every subset of files, the empty one first.
func subsets(files []int) [][]int {
	out := make([][]int, 1<<len(files))

	for subset := range out {
		for i, f := range files {
			if subset>>i&1 == 1 {
				out[subset] = append(out[subset], f)
			}
		}
	}

	return out
}

// appendGenerators appends to out every generator that writes the file o and reads inputs.
func appendGenerators(out []modelGen, o int, inputs []int) []modelGen {
	for code := range uint8(1 << len(inputs)) {
		for client := range code + 1 {
			if client&^code != 0 {
				continue
			}

			for table := range uint16(1 << (1 << len(inputs))) {
				for _, whole := range []bool{false, true} {
					out = append(out, modelGen{o, inputs, code, client, table, whole})
				}
			}
		}
	}

	return out
}

// checkPairs checks each system of two of gens, over as many files as files says, whose
// first is the one at shard or a multiple of shards after it. It adds what it finds to st.
func checkPairs(files int, gens []modelGen, shard, shards int, st *stats) error {
	for i := shard; i < len(gens); i += shards {
		a := gens[i]
		for _, b := range gens[i+1:] {
			if a.out == b.out && (a.whole || b.whole) {
				continue // two writers of one file whole: the conflicts check refuses them
			}

			if a.client|b.client != 0 {
				continue
			}

			if err := (system{files, []modelGen{a, b}}).check(st); err != nil {
				return err
			}
		}
	}

	return nil
}

// Every system of two generators over three files with no clients: each settles
// where every schedule would, or reports why it cannot. Those with clients, more
// than three times as many, are left to TestModelRandom.
func TestModelExhaustive(t *testing.T) {
	if testing.Short() {
		t.Skip("checks every system of two generators")
	}

	const files = 3

	gens := generatorsOf(files)
	// The pairs are shared out among a shard per CPU, by their first
	// generator, and the shards run at once: each pair is a system of its own.
	shards := runtime.GOMAXPROCS(0)

	var (
		mu sync.Mutex
		st stats
	)

	t.Run("shards", func(t *testing.T) {
		for shard := range shards {
			t.Run(strconv.Itoa(shard), func(t *testing.T) {
				t.Parallel()

				var own stats

				if err := checkPairs(files, gens, shard, shards, &own); err != nil {
					t.Fatal(err)
				}

				mu.Lock()
				defer mu.Unlock()

				st.add(own)
			})
		}
	})
	t.Logf("%d systems, %d reconciles, %d with more than one fixed point, "+
		"%d of which reversing the order tells apart",
		st.systems, st.runs, st.orderDependent, st.reverseFound)
}

// Random systems of up to five generators over four files, with clients.
func TestModelRandom(t *testing.T) {
	const files = 4

	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // a fixed seed repeats the systems on every run.
	gens := generatorsOf(files)

	var st stats

	for range 20000 {
		n := 3 + r.IntN(3)

		sys := system{files: files}
		for range n {
			sys.gens = append(sys.gens, gens[r.IntN(len(gens))])
		}

		if !distinctWholes(sys) {
			continue
		}

		if err := sys.check(&st); err != nil {
			t.Fatal(err)
		}
	}

	t.Logf("%d systems, %d reconciles, %d with more than one fixed point, "+
		"%d of which reversing the order tells apart",
		st.systems, st.runs, st.orderDependent, st.reverseFound)
}

// distinctWholes reports whether no file of sys is written whole by one
// generator and written at all by another, as the conflicts check requires.
func distinctWholes(sys system) bool {
	for i, a := range sys.gens {
		for _, b := range sys.gens[i+1:] {
			if a.out == b.out && (a.whole || b.whole) {
				return false
			}
		}
	}

	return true
}
