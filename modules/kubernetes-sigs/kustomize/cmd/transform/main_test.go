// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/kio/kioutil"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func item(t *testing.T, path, doc string) *yaml.RNode {
	t.Helper()

	n, err := yaml.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}

	if err := n.PipeE(yaml.SetAnnotation(kioutil.PathAnnotation, path)); err != nil {
		t.Fatal(err)
	}

	return n
}

// A PatchTransformer whose patch is a JSON patch, followed by an item that is not
// formatted, is no error: the patch is left as written.
func TestFormatLeavesJSONPatches(t *testing.T) {
	const jsonPatch = "- op: replace\n  path: /spec/replicas\n  value: 2\n"

	rl := &framework.ResourceList{Items: []*yaml.RNode{
		item(t, "kustomization.yaml", `apiVersion: builtin
kind: PatchTransformer
metadata:
  name: replicas
patch: |
`+indent(jsonPatch)),
		item(t, "other.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: other\n"),
	}}
	if err := format(rl); err != nil {
		t.Fatalf("format: %v", err)
	}

	if got := yaml.GetValue(rl.Items[0].Field("patch").Value); got != jsonPatch {
		t.Errorf("the JSON patch changed:\n%s", got)
	}
}

// A kustomization's fields are put in kustomize's order.
func TestFormatOrdersFields(t *testing.T) {
	rl := &framework.ResourceList{Items: []*yaml.RNode{
		item(t, "kustomization.yaml", "resources:\n- a.yaml\nkind: Kustomization\n"+
			"apiVersion: kustomize.config.k8s.io/v1beta1\n"),
	}}
	if err := format(rl); err != nil {
		t.Fatalf("format: %v", err)
	}

	if got := rl.Items[0].MustString(); !strings.HasPrefix(got, "apiVersion:") {
		t.Errorf("apiVersion is not first:\n%s", got)
	}
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\n", "\n  ") + "\n"
}
