// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"fmt"
	"reflect"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
	sigsyaml "sigs.k8s.io/yaml"
)

// LoadConfig loads the resource item into api, a pointer to a struct, with
// framework.LoadFunctionConfig, which checks it against api's schema, defaults it and
// validates it when api provides those. A field api's type does not have fails first, so a
// misspelled field is reported rather than left out. When item is invalid, LoadConfig adds
// an error result for it to rl and returns false, so the caller skips it and carries on
// with the rest of the ResourceList.
func LoadConfig(rl *framework.ResourceList, item *yaml.RNode, api any) bool {
	err := Strict(item, api)
	if err == nil {
		err = framework.LoadFunctionConfig(item, api)
	}

	if err == nil {
		return true
	}

	meta, _ := item.GetMeta()
	rl.Results = append(rl.Results, &framework.Result{
		Message:  fmt.Sprintf("invalid %s %q: %v", meta.Kind, meta.Name, err),
		Severity: framework.Error,
		ResourceRef: &yaml.ResourceIdentifier{
			APIVersion: meta.APIVersion, Kind: meta.Kind,
			Name: meta.Name, Namespace: meta.Namespace,
		},
		File: &framework.File{Path: Path(item)},
	})

	return false
}

// Strict decodes item into a new value of the type api points to, and fails on a field that
// type does not have, or on a key given twice. It leaves api as it was.
func Strict(item *yaml.RNode, api any) error {
	t := reflect.TypeOf(api)
	if t == nil || t.Kind() != reflect.Pointer {
		return fmt.Errorf("load into %T: want a pointer", api)
	}

	text, err := item.String()
	if err != nil {
		return err
	}

	return sigsyaml.UnmarshalStrict([]byte(text), reflect.New(t.Elem()).Interface())
}
