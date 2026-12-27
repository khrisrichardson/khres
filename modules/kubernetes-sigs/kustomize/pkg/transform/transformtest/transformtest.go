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
	"errors"
	"fmt"
	"go/build"
	"reflect"
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"

	"github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg/setters"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/krm"
	"github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize/pkg/transform"
)

// name is the name of the explicit Transformer the checks write, which a setter
// names to bind to it, and stuck the name of one that can resolve nothing.
const (
	name  = "pin"
	stuck = "stuck"
)

// none is spec YAML whose filter excludes every version.
const none = "  filter:\n    regexp:\n      expr: ^matches-no-version$\n"

// unchecked is spec YAML that every Transformer's type can hold, and its Default and
// Validate accept, but its CustomResourceDefinition refuses: a number for a string.
const unchecked = "  targets:\n  - name: 5\n"

// refusal is what the error for unchecked says.
const refusal = "must be of type string"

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

// API checks a Transformer API, PT, whose CustomResourceDefinition is crd and whose
// virtual Transformers virtual builds, against the setter URLs urls, one of each
// form the transformer reads. The source and the field of it that a setter's URL
// goes in are where the defaulted virtual Transformer has it:
//
//   - A field the type does not have, at the top, in spec or in the source,
//     fails to load, so a misspelled field is reported rather than ignored.
//   - The Transformer a setter names, once defaulted, is the explicit one that
//     names only its URL, so a setter's pin is resolved by the rules written
//     down for an explicit one and by nothing inferred.
//   - Defaulting twice changes nothing, and what it gives validates.
//   - An explicit Transformer that only crd refuses does not load, and none loads
//     without crd.
//   - PT's package embeds no file, so it is not built from crd, which is written
//     from it, and a Schema method PT has fails with krm.ErrNoSchema: a program
//     that loads PT without crd fails rather than load it unchecked.
func API[T any, PT transform.Transformer[T]](
	t *testing.T, crd string, virtual func(url string) PT, urls ...string,
) {
	t.Helper()

	if len(urls) == 0 {
		t.Fatal("transformtest.API: no setter URLs to check")
	}

	t.Run("types", func(t *testing.T) { types[T, PT](t) })

	for _, url := range urls {
		t.Run(url, func(t *testing.T) {
			v := virtual(url)

			apiVersion := field(t, v, "apiVersion")
			if err := v.Default(); err != nil {
				t.Fatalf("default the virtual Transformer: %v", err)
			}

			s := holds(t, field(t, v, "spec"), url)
			refuses[T, PT](t, crd, apiVersion, url, s)

			explicit, err := load[T, PT](t, crd, s.explicit(apiVersion, name, url, ""))
			if err != nil {
				t.Fatalf("the explicit Transformer of the URL alone does not load: %v", err)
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

// refuses checks what of url's Transformer, whose source and field are s, does not load:
// one with a field the type does not have, one that only crd refuses, and any without crd.
func refuses[T any, PT transform.Transformer[T]](
	t *testing.T, crd, apiVersion, url string, s Spec,
) {
	t.Helper()

	for where, extra := range map[string]string{
		"top":    "bogus: 1\n",
		"spec":   "  bogus: 1\n",
		"source": "    bogus: 1\n",
	} {
		if _, err := load[T, PT](t, crd, s.explicit(apiVersion, name, url, extra)); err == nil {
			t.Errorf("a field the type does not have, in %s, loaded", where)
		}
	}

	_, err := load[T, PT](t, crd, s.explicit(apiVersion, name, url, unchecked))
	if err == nil || !strings.Contains(err.Error(), refusal) {
		t.Errorf("a Transformer the schema refuses: error %v, want one with %q", err, refusal)
	}

	_, err = load[T, PT](t, "", s.explicit(apiVersion, name, url, ""))
	if err == nil {
		t.Error("a Transformer loaded without its CustomResourceDefinition")
	}
}

// types checks that the package of PT embeds no file, and that a Schema method of PT
// fails with krm.ErrNoSchema.
func types[T any, PT transform.Transformer[T]](t *testing.T) {
	t.Helper()

	path := reflect.TypeFor[T]().PkgPath()

	pkg, err := build.Import(path, ".", 0)
	if err != nil {
		t.Fatalf("read package %s: %v", path, err)
	}

	if len(pkg.EmbedPatterns) > 0 {
		t.Errorf("%s embeds %s: embed its CustomResourceDefinition in another package, "+
			"so the types are not built from it", path, strings.Join(pkg.EmbedPatterns, ", "))
	}

	p, ok := any(PT(new(T))).(framework.ValidationSchemaProvider)
	if !ok {
		return
	}

	if _, err := p.Schema(); !errors.Is(err, krm.ErrNoSchema) {
		t.Errorf("its Schema method: error %v, want krm.ErrNoSchema", err)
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

// load returns the Transformer doc holds, loaded and checked against crd as an
// explicit one is.
func load[T any, PT transform.Transformer[T]](t *testing.T, crd, doc string) (PT, error) {
	t.Helper()

	item, err := yaml.Parse(doc)
	if err != nil {
		t.Fatalf("parse %q: %v", doc, err)
	}

	tr := PT(new(T))
	if err := krm.Load(item, crd, tr); err != nil {
		return nil, err
	}

	return tr, nil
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
//   - An explicit Transformer that only its CustomResourceDefinition refuses fails
//     the run with what it says, so the Kind loads each checked against it.
//   - A run that fails writes nothing, not even the pin of a Transformer that
//     resolves, so every version is resolved before any is written. It still
//     reports each: the one it could not resolve as unreadable, the other as it
//     would have moved.
//   - No result of a failed run holds a token the environment gives.
func Kind(t *testing.T, s Source) {
	t.Helper()

	if len(s.Versions) < 2 {
		t.Fatal("transformtest.Kind: want at least two versions")
	}

	for _, token := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GIT_TOKEN", "NPM_TOKEN"} {
		t.Setenv(token, planted)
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
		reported(t, unresolved(t, k, list(t, explicit(k, name, url, none))), name, true)
	})
	t.Run("refused by the schema", func(t *testing.T) {
		k, url := s.Serve(t, s.Versions...)
		rl := list(t, explicit(k, name, url, unchecked))
		unresolved(t, k, rl)

		if got := messages(rl); !strings.Contains(got, refusal) {
			t.Errorf("results %s, want one that says %s", got, refusal)
		}
	})
	t.Run("no versions", func(t *testing.T) {
		k, url := s.Serve(t)
		reported(t, unresolved(t, k, list(t, explicit(k, name, url, ""))), name, true)
	})
	t.Run("all or nothing", func(t *testing.T) {
		k, url := s.Serve(t, s.Versions...)
		rl := unresolved(t, k, list(t,
			explicit(k, name, url, "")+"---\n"+explicit(k, stuck, url, none), stuck))
		reported(t, rl, stuck, true)
		reported(t, rl, name, false)
	})
}

// planted is the value of every token the environment gives a Kind.
const planted = "planted-token"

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
// writes no pin and no token, and returns rl.
func unresolved(
	t *testing.T, k *transform.Kind, rl *framework.ResourceList,
) *framework.ResourceList {
	t.Helper()

	err := k.Process(context.Background(), rl)
	if err == nil && !hasError(rl) {
		t.Errorf("the run succeeded with no version to pin; results: %s", messages(rl))
	}

	if got := value(t, rl); got != unpinned {
		t.Errorf("the pin was written, to %q, by a run that failed", got)
	}

	for _, r := range rl.Results {
		if text := fmt.Sprintf("%s %v", r.Message, r.Tags); strings.Contains(text, planted) {
			t.Errorf("a result holds a token: %s", text)
		}
	}

	return rl
}

// reported checks that rl has a result for the pins whose setters name setter, and
// that it calls them unreadable when, and only when, unreadable says so.
func reported(t *testing.T, rl *framework.ResourceList, setter string, unreadable bool) {
	t.Helper()

	for _, r := range rl.Results {
		if r.Tags[transform.SetterTag] != setter {
			continue
		}

		if got := r.Tags[transform.ReasonTag] == transform.ReasonUnreadable; got != unreadable {
			t.Errorf("the pins of %s are reported %q", setter, r.Tags[transform.ReasonTag])
		}

		return
	}

	t.Errorf("no result says what came of the pins of %s: %s", setter, messages(rl))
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
