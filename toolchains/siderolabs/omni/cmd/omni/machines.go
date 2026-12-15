// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"regexp"

	"github.com/khrisrichardson/khres/toolchains/siderolabs/omni/pkg/cluster/template"
)

// machineID matches the machine IDs a template may name: UUIDs.
var machineID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// templateMachines returns the machines an Omni cluster template names, its
// control plane's first, and the Talos version of its cluster.
func templateMachines(contents string) (ids []string, talos string, err error) {
	t, err := template.Parse(contents)
	if err != nil {
		return nil, "", err
	}

	for _, id := range t.Machines {
		if !machineID.MatchString(id) {
			return nil, "", fmt.Errorf("machine %q is not a UUID", id)
		}
	}

	if t.Talos == "" || len(t.Machines) == 0 {
		return nil, "", fmt.Errorf("names %d machines and Talos version %q", len(t.Machines), t.Talos)
	}

	return t.Machines, t.Talos, nil
}
