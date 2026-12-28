// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Command userdata adds the names Dagger binds a container's services under to
// the Talos machine config in USERDATA, then starts Talos.
//
// Dagger writes each service binding as an /etc/hosts entry, but Talos
// replaces /etc/hosts with its own, built from its machine config, so the node
// would resolve none of them. userdata appends a StaticHostConfig document for
// each entry to the config, and one that names the node itself by its
// /etc/hostname, then executes Talos's init in its own place, so that init is
// PID 1.
package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"slices"
	"strings"
	"syscall"

	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	"github.com/siderolabs/talos/pkg/machinery/config/types/network"
)

const (
	// userdata is the variable Talos reads its machine config from on the
	// container platform, base64-encoded.
	userdata = "USERDATA"
	// hostsFile and hostnameFile are where Dagger writes a container's service
	// bindings and hostname.
	hostsFile    = "/etc/hosts"
	hostnameFile = "/etc/hostname"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "userdata:", err)
		os.Exit(1)
	}
}

// run rewrites USERDATA and executes init, which replaces this process.
func run(init []string) error {
	if len(init) == 0 {
		return errors.New("usage: userdata <init> [<arg>...]")
	}

	hosts, err := os.ReadFile(hostsFile)
	if err != nil {
		return err
	}

	hostname, err := os.ReadFile(hostnameFile)
	if err != nil {
		return err
	}

	self, err := address()
	if err != nil {
		return err
	}

	entries := parse(hosts)
	if name := strings.TrimSpace(string(hostname)); name != "" {
		entries[self] = append(entries[self], name)
	}

	config, err := base64.StdEncoding.DecodeString(os.Getenv(userdata))
	if err != nil {
		return fmt.Errorf("decode %s: %w", userdata, err)
	}

	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, userdata+"=")
	})

	config, err = withHosts(config, entries)
	if err != nil {
		return err
	}

	env = append(env, userdata+"="+base64.StdEncoding.EncodeToString(config))
	// The image's own init, from the entrypoint, not input.
	err = syscall.Exec(init[0], init, env) //nolint:gosec // G204, G702: as above
	if err != nil {
		return fmt.Errorf("run %s: %w", init[0], err)
	}

	return nil
}

// parse returns the addresses of an /etc/hosts file and the names each one
// has, leaving out loopback addresses.
func parse(hosts []byte) map[string][]string {
	entries := map[string][]string{}

	lines := bufio.NewScanner(bytes.NewReader(hosts))
	for lines.Scan() {
		line, _, _ := strings.Cut(lines.Text(), "#")

		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		ip := net.ParseIP(fields[0])
		if ip == nil || ip.IsLoopback() {
			continue
		}

		entries[ip.String()] = append(entries[ip.String()], fields[1:]...)
	}

	return entries
}

// withHosts returns config with a StaticHostConfig document for each address
// in entries, in address order, each naming the address's distinct hostnames
// in order. config is kept as it is, so only the documents added are encoded.
func withHosts(config []byte, entries map[string][]string) ([]byte, error) {
	out := bytes.NewBuffer(slices.Clone(config))

	for _, ip := range slices.Sorted(maps.Keys(entries)) {
		doc := network.NewStaticHostConfigV1Alpha1(ip)
		doc.Hostnames = slices.Compact(slices.Sorted(slices.Values(entries[ip])))

		encoded, err := encoder.NewEncoder(doc, encoder.WithComments(encoder.CommentsDisabled)).
			Encode()
		if err != nil {
			return nil, fmt.Errorf("encode the StaticHostConfig of %s: %w", ip, err)
		}

		if !bytes.HasSuffix(out.Bytes(), []byte("\n")) {
			out.WriteByte('\n')
		}

		out.WriteString("---\n")
		out.Write(encoded)
	}

	return out.Bytes(), nil
}

// address returns the container's first global unicast IPv4 address.
func address() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", fmt.Errorf("list the interfaces' addresses: %w", err)
	}

	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
			return n.IP.String(), nil
		}
	}

	return "", errors.New("no IPv4 address")
}
