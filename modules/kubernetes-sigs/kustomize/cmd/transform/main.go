// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Command transform is a KRM function that lays out kustomization.yaml and
// resources.yaml items as kustomize writes them.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"k8s.io/klog/v2"
	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/fn/framework/command"
	"sigs.k8s.io/kustomize/kyaml/kio/filters"
	"sigs.k8s.io/kustomize/kyaml/kio/kioutil"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

func main() {
	klog.InitFlags(nil)
	flag.Parse()

	cmd := command.Build(framework.ResourceListProcessorFunc(format), command.StandaloneEnabled, false)
	if err := cmd.Execute(); err != nil {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%v\n", err)

		os.Exit(1)
	}
}

// format lays out every kustomization.yaml and resources.yaml item in rl, and the
// patch inside each PatchTransformer among them, as kustomize writes them.
func format(rl *framework.ResourceList) error {
	for _, item := range rl.Items {
		meta, err := item.GetMeta()
		if err != nil {
			return err
		}

		switch filepath.Base(meta.Annotations[kioutil.PathAnnotation]) {
		case "kustomization.yaml", "resources.yaml":
		default:
			continue
		}

		if meta.Kind == "PatchTransformer" {
			if err := formatPatch(item); err != nil {
				return fmt.Errorf("%s %s: %w", meta.Kind, meta.Name, err)
			}
		}

		if _, err := (filters.FormatFilter{UseSchema: true}).Filter([]*yaml.RNode{item}); err != nil {
			return fmt.Errorf("%s %s: %w", meta.Kind, meta.Name, err)
		}
	}

	return nil
}

// formatPatch lays out a PatchTransformer's patch when it is a resource. A patch
// with no metadata, such as a JSON patch, is left as written.
func formatPatch(item *yaml.RNode) error {
	patch, err := item.Pipe(yaml.Lookup("patch"))
	if err != nil || patch == nil {
		return err
	}

	resource, err := yaml.Parse(yaml.GetValue(patch))
	if err != nil {
		return fmt.Errorf("parse its patch: %w", err)
	}

	if _, err := resource.GetMeta(); err != nil {
		return nil //nolint:nilerr // a patch that is not a resource is left as written
	}

	if _, err := (filters.FormatFilter{UseSchema: true}).Filter([]*yaml.RNode{patch}); err != nil {
		return err
	}

	return item.PipeE(yaml.SetField("patch", patch))
}
