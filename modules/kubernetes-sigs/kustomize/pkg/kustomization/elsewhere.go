// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package kustomization

import (
	"github.com/khrisrichardson/khres/modules/dagger/dagger/pkg/discovery"
)

// BuiltElsewhere stands, among the patterns a Files reads, for the
// kustomizations a tool other than kustomize alone builds, whose documents
// kustomize cannot build by itself. It is open: the package that owns such a
// tool contributes what it builds, and this package names none of them.
const BuiltElsewhere = "kustomize:built-elsewhere"

//nolint:gochecknoinits // an owner registers its stand-in in init, as a database/sql driver does
func init() {
	discovery.Register(&discovery.Discovery{StandsIn: BuiltElsewhere, Open: true})
}
