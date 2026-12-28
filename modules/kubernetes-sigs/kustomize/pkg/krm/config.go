// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/kube-openapi/pkg/validation/spec"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/yaml"
	sigsyaml "sigs.k8s.io/yaml"
)

// Load loads the resource item into api, a pointer to a struct, with
// framework.LoadFunctionConfig: it checks item against the schema that crd, the
// CustomResourceDefinition of its kind, gives it, and defaults and validates api when api
// provides those. A field api's type does not have fails first, so a misspelled field is
// reported rather than left out. An empty crd fails, since a resource loaded without its
// schema would pass with values the schema refuses. A Schema method of api is not called.
func Load(item *yaml.RNode, crd string, api any) error {
	if strings.TrimSpace(crd) == "" {
		return fmt.Errorf("load into %T: no CustomResourceDefinition to check it against", api)
	}

	if err := Strict(item, api); err != nil {
		return err
	}

	meta, err := item.GetMeta()
	if err != nil {
		return fmt.Errorf("read its kind: %w", err)
	}

	gv, err := schema.ParseGroupVersion(meta.APIVersion)
	if err != nil {
		return fmt.Errorf("read its apiVersion: %w", err)
	}

	s, err := Schema(GVK{Group: gv.Group, Version: gv.Version, Kind: meta.Kind}, crd)
	if err != nil {
		return err
	}

	err = framework.LoadFunctionConfig(item, &config{api: api, schema: s})
	if err != nil {
		return fmt.Errorf("load the resource: %w", err)
	}

	return nil
}

// config is a resource to load, api, with its schema, which framework.LoadFunctionConfig
// asks the value it loads into for.
type config struct {
	api    any
	schema *spec.Schema
}

// Schema implements framework.ValidationSchemaProvider.
func (c *config) Schema() (*spec.Schema, error) {
	return c.schema, nil
}

// UnmarshalJSON decodes b into the resource as framework.LoadFunctionConfig decodes a
// resource it is given itself.
func (c *config) UnmarshalJSON(b []byte) error {
	if err := sigsyaml.Unmarshal(b, c.api); err != nil {
		return fmt.Errorf("read the resource: %w", err)
	}

	return nil
}

// Default implements framework.Defaulter for a resource that does.
func (c *config) Default() error {
	if d, ok := c.api.(framework.Defaulter); ok {
		return d.Default()
	}

	return nil
}

// Validate implements framework.Validator for a resource that does.
func (c *config) Validate() error {
	if v, ok := c.api.(framework.Validator); ok {
		return v.Validate()
	}

	return nil
}

// ErrNoSchema is the error of a resource type's Schema method that has no schema to
// return: the CustomResourceDefinition is embedded by another package, so that the types
// are not built from a file generated from them, and Load takes it.
var ErrNoSchema = errors.New("the type has no schema of its own; load it with krm.Load " +
	"or krm.LoadConfig, which take its CustomResourceDefinition")

// LoadConfig loads the resource item into api as Load does. When item is invalid,
// LoadConfig adds an error result for it to rl and returns false, so the caller skips it
// and carries on with the rest of the ResourceList.
func LoadConfig(rl *framework.ResourceList, item *yaml.RNode, crd string, api any) bool {
	err := Load(item, crd, api)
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
		return fmt.Errorf("write the resource: %w", err)
	}

	err = sigsyaml.UnmarshalStrict([]byte(text), reflect.New(t.Elem()).Interface())
	if err != nil {
		return fmt.Errorf("read the resource: %w", err)
	}

	return nil
}
