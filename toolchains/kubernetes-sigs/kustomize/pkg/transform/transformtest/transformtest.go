// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package transformtest checks that a pin transformer holds to the contract
// every pin transformer shares, as httptest serves what an HTTP test needs: a
// transformer's own tests call API with its Transformer API and Kind with a
// source it serves, so the contract is written once and each transformer is
// held to all of it.
package transformtest

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/toolchains/kubernetes-sigs/kustomize/pkg/transform"
)

// name is the name of the explicit Transformer the checks write, which a setter
// names to bind to it, and stuck the name of one that can resolve nothing.
const (
	name  = "pin"
	stuck = "stuck"
)

// none is spec YAML whose filter excludes every version.
const none = "  filter:\n    regexp:\n      expr: ^matches-no-version$\n"

// Spec is how a pin transformer's Transformer names its source: the spec field
// that holds it, such as gitRepository, and the field of that which holds the
// source's address, such as its url.
type Spec struct {
	// Source is the spec field that names the source.
	Source string
	// Field is the field of Source that holds the address a setter names: url
	// unless it is set, such as an image's name.
	Field string
}

// explicit returns an explicit Transformer of group/version apiVersion, named
// n, for the source at url, with extra, YAML at the indentation of spec's
// fields, added to its spec.
func (s Spec) explicit(apiVersion, n, url, extra string) string {
	return fmt.Sprintf(`apiVersion: %s
kind: Transformer
metadata:
  name: %s
  annotations:
    config.kubernetes.io/path: transformer.yaml
spec:
  %s:
    %s: %q
%s`, apiVersion, n, s.Source, cmp.Or(s.Field, "url"), url, extra)
}

// API checks a Transformer API, PT, whose virtual Transformers virtual builds,
// against the setter URLs urls, one of each form the transformer reads. The
// source and the field of it that a setter's URL goes in are where the
// defaulted virtual Transformer has it:
//
//   - A field the type does not have, at the top, in spec or in the source,
//     fails to load, so a misspelled field is reported rather than ignored.
//   - The Transformer a setter names, once defaulted, is the explicit one that
//     names only its URL, so a setter's pin is resolved by the rules written
//     down for an explicit one and by nothing inferred.
//   - Defaulting twice changes nothing, and what it gives validates.
func API[T any, PT transform.Transformer[T]](
	t *testing.T, virtual func(url string) PT, urls ...string,
) {
	t.Helper()

	if len(urls) == 0 {
		t.Fatal("transformtest.API: no setter URLs to check")
	}

	for _, url := range urls {
		t.Run(url, func(t *testing.T) {
			v := virtual(url)

			apiVersion := field(t, v, "apiVersion")
			if err := v.Default(); err != nil {
				t.Fatalf("default the virtual Transformer: %v", err)
			}

			s := holds(t, field(t, v, "spec"), url)
			for where, extra := range map[string]string{
				"top":    "bogus: 1\n",
				"spec":   "  bogus: 1\n",
				"source": "    bogus: 1\n",
			} {
				if load[T, PT](t, s.explicit(apiVersion, name, url, extra)) != nil {
					t.Errorf("a field the type does not have, in %s, loaded", where)
				}
			}

			explicit := load[T, PT](t, s.explicit(apiVersion, name, url, ""))
			if explicit == nil {
				t.Fatal("the explicit Transformer of the URL alone does not load")
			}

			if err := v.Validate(); err != nil {
				t.Errorf("the defaulted virtual Transformer does not validate: %v", err)
			}

			once := field(t, v, "spec")
			if want := field(t, explicit, "spec"); once != want {
				t.Errorf("the virtual Transformer differs from the explicit one of its URL:\n"+
					"virtual  %s\nexplicit %s", once, want)
			}

			if err := v.Default(); err != nil {
				t.Fatalf("default again: %v", err)
			}

			if again := field(t, v, "spec"); again != once {
				t.Errorf("defaulting twice changed the spec:\nonce  %s\ntwice %s", once, again)
			}
		})
	}
}

// holds returns the source and field of spec, JSON, whose value is url: the one
// field of a source that holds it.
func holds(t *testing.T, spec, url string) Spec {
	t.Helper()

	var sources map[string]json.RawMessage
	if err := json.Unmarshal([]byte(spec), &sources); err != nil {
		t.Fatal(err)
	}

	var found []Spec

	for source, raw := range sources {
		var fields map[string]any
		if json.Unmarshal(raw, &fields) != nil {
			continue
		}

		for f, v := range fields {
			if v == url {
				found = append(found, Spec{Source: source, Field: f})
			}
		}
	}

	if len(found) != 1 {
		t.Fatalf("want one field of a source to hold the URL, found %v in %s", found, spec)
	}

	return found[0]
}

// load returns the Transformer doc holds, loaded as an explicit one is, or nil
// when it does not load.
func load[T any, PT transform.Transformer[T]](t *testing.T, doc string) PT {
	t.Helper()

	item, err := yaml.Parse(doc)
	if err != nil {
		t.Fatalf("parse %q: %v", doc, err)
	}

	tr := PT(new(T))
	if !krm.LoadConfig(&framework.ResourceList{}, item, tr) {
		return nil
	}

	return tr
}

// field returns the top-level field f of Transformer tr: a string's value, or
// the JSON of anything else, such as spec, which compares its fields whatever
// their types and leaves out the name a setter's Transformer takes from the
// setter.
func field(t *testing.T, tr any, f string) string {
	t.Helper()

	b, err := json.Marshal(tr)
	if err != nil {
		t.Fatal(err)
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}

	var s string
	if json.Unmarshal(doc[f], &s) == nil {
		return s
	}

	return string(doc[f])
}

// Source is a source a test serves: Serve serves one that lists versions, and
// returns the Kind that reads it and the URL an explicit Transformer names it
// by.
type Source struct {
	Spec

	Serve func(t *testing.T, versions ...string) (k *transform.Kind, url string)
	// Versions are versions the source lists that its default policy selects
	// from, at least two, such as v1.0.0 and v1.1.0 for Git tags.
	Versions []string
}

// Kind checks a Kind against sources s serves:
//
//   - It pins a setter that names an explicit Transformer of the source, and a
//     second run changes nothing.
//   - A source whose versions a filter all excludes fails the run, as one that
//     lists none does, and the pin is left as it was: the run must not finish
//     with a pin it did not resolve looking current.
//   - A run that fails writes nothing, not even the pin of a Transformer that
//     resolves, so every version is resolved before any is written.
func Kind(t *testing.T, s Source) {
	t.Helper()

	if len(s.Versions) < 2 {
		t.Fatal("transformtest.Kind: want at least two versions")
	}
	// explicit returns the explicit Transformer named n of the source k reads
	// at url.
	explicit := func(k *transform.Kind, n, url, extra string) string {
		return s.explicit(k.APIVersion, n, url, extra)
	}

	t.Run("pins", func(t *testing.T) {
		k, url := s.Serve(t, s.Versions...)

		rl := list(t, explicit(k, name, url, ""))
		if err := k.Process(context.Background(), rl); err != nil {
			t.Fatalf("process: %v", err)
		}

		failed(t, rl)

		first := value(t, rl)
		if first == unpinned {
			t.Fatal("the setter was not written")
		}

		if err := k.Process(context.Background(), rl); err != nil {
			t.Fatalf("process again: %v", err)
		}

		if again := value(t, rl); again != first {
			t.Errorf("a second run changed the pin from %q to %q", first, again)
		}
	})
	t.Run("nothing selectable", func(t *testing.T) {
		k, url := s.Serve(t, s.Versions...)
		unresolved(t, k, list(t, explicit(k, name, url, none)))
	})
	t.Run("no versions", func(t *testing.T) {
		k, url := s.Serve(t)
		unresolved(t, k, list(t, explicit(k, name, url, "")))
	})
	t.Run("all or nothing", func(t *testing.T) {
		k, url := s.Serve(t, s.Versions...)
		unresolved(t, k, list(t,
			explicit(k, name, url, "")+"---\n"+explicit(k, stuck, url, none), stuck))
	})
}

// unpinned is the value the pinned field holds before a run.
const unpinned = "unpinned"

// list returns a ResourceList of transformers, YAML documents, and last a
// ConfigMap whose field pin has a setter that names name and whose field of each
// of others has one that names it.
func list(t *testing.T, transformers string, others ...string) *framework.ResourceList {
	t.Helper()

	var cm strings.Builder
	cm.WriteString(`apiVersion: v1
kind: ConfigMap
metadata:
  name: app
  annotations:
    config.kubernetes.io/path: app.yaml
data:
  pin: ` + unpinned + ` ` + setters.Default.Comment("${"+name+"}") + `
`)

	for _, o := range others {
		fmt.Fprintf(&cm, "  %s: %s %s\n", o, unpinned, setters.Default.Comment("${"+o+"}"))
	}

	docs := append(strings.Split(transformers, "---\n"), cm.String())

	items := make([]*yaml.RNode, 0, len(docs))
	for _, doc := range docs {
		item, err := yaml.Parse(doc)
		if err != nil {
			t.Fatalf("parse %q: %v", doc, err)
		}

		items = append(items, item)
	}

	return &framework.ResourceList{Items: items}
}

// value returns the field pin of the ConfigMap list made.
func value(t *testing.T, rl *framework.ResourceList) string {
	t.Helper()

	return rl.Items[len(rl.Items)-1].GetDataMap()["pin"]
}

// failed fails t on each error result in rl.
func failed(t *testing.T, rl *framework.ResourceList) {
	t.Helper()

	for _, r := range rl.Results {
		if r.Severity == framework.Error {
			t.Errorf("error result: %s", r.Message)
		}
	}
}

// unresolved checks that k fails rl, with an error or an error result, and
// writes no pin.
func unresolved(t *testing.T, k *transform.Kind, rl *framework.ResourceList) {
	t.Helper()

	err := k.Process(context.Background(), rl)
	if err == nil && !hasError(rl) {
		t.Errorf("the run succeeded with no version to pin; results: %s", messages(rl))
	}

	if got := value(t, rl); got != unpinned {
		t.Errorf("the pin was written, to %q, by a run that failed", got)
	}
}

// hasError reports whether rl has an error result.
func hasError(rl *framework.ResourceList) bool {
	for _, r := range rl.Results {
		if r.Severity == framework.Error {
			return true
		}
	}

	return false
}

// messages returns the messages of rl's results.
func messages(rl *framework.ResourceList) string {
	m := make([]string, 0, len(rl.Results))
	for _, r := range rl.Results {
		m = append(m, r.Message)
	}

	return "[" + strings.Join(m, "; ") + "]"
}
