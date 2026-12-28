// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package krm

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"

	"sigs.k8s.io/kustomize/kyaml/fn/framework"
	"sigs.k8s.io/kustomize/kyaml/kio"
	"sigs.k8s.io/kustomize/kyaml/yaml"
)

// writeFailed writes to w what a run that failed with cause reported, as the KRM
// function specification has a function report on standard output even when it
// fails: a ResourceList with results, the last of which is cause. It has no items,
// so nothing of a failed run can be taken for a change.
func writeFailed(w io.Writer, results framework.Results, cause error) error {
	out, err := yaml.Marshal(append(slices.Clip(results), &framework.Result{
		Message: Redact(cause.Error()), Severity: framework.Error,
	}))
	if err != nil {
		return fmt.Errorf("encode the results: %w", err)
	}

	node, err := yaml.Parse(string(out))
	if err != nil {
		return fmt.Errorf("read the results back: %w", err)
	}

	err = kio.ByteWriter{
		Writer: w, Results: node,
		WrappingAPIVersion: kio.ResourceListAPIVersion, WrappingKind: kio.ResourceListKind,
	}.Write(nil)
	if err != nil {
		return fmt.Errorf("write the results: %w", err)
	}

	return nil
}

// FailedResults returns the results a failed run wrote to its standard output,
// out, the last of which is why it failed. It fails when out is not a whole
// ResourceList: when the run ended before it wrote one, or when out lost its
// start, as Dagger cuts all but the last 100 KiB of a failed command's output.
func FailedResults(out string) (framework.Results, error) {
	var list struct {
		APIVersion string            `yaml:"apiVersion"`
		Kind       string            `yaml:"kind"`
		Results    framework.Results `yaml:"results"`
	}

	if err := yaml.Unmarshal([]byte(out), &list); err != nil {
		return nil, fmt.Errorf("read the failed run's results: %w", err)
	}

	if list.APIVersion != kio.ResourceListAPIVersion || list.Kind != kio.ResourceListKind {
		return nil, fmt.Errorf("the failed run wrote no whole %s", kio.ResourceListKind)
	}

	if len(list.Results) == 0 {
		return nil, errors.New("the failed run's results are empty")
	}

	return list.Results, nil
}

// credentials matches what may authorize a request in a URL: the user and password
// before its host, and a query with values, such as a signed download's.
var (
	userInfo   = regexp.MustCompile(`(\b[a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s"'?#@]*@`)
	queryValue = regexp.MustCompile(`([?&][^=&\s"'?]+=)[^&\s"'})]+`)
)

// Redact returns text with what may authorize a request in its URLs removed: the
// user and password, and the values of the query. An error names the address it
// failed at, which may be one a host redirected to and signed.
func Redact(text string) string {
	return queryValue.ReplaceAllString(userInfo.ReplaceAllString(text, "${1}"), "${1}redacted")
}
