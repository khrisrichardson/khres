// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine/discovery"
)

// Every stand-in Tools reads is registered by a package this module imports,
// so the Go packages it tidies a new module with are found, not left out.
func TestToolsFilesStandInsRegistered(t *testing.T) {
	if err := discovery.Unregistered(toolsFiles.Inputs); err != nil {
		t.Error(err)
	}
}
