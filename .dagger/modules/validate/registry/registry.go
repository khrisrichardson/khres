// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

// Package registry serves an image registry that lasts as long as the function that
// starts it, for what publishes an image to be run with nothing published.
package registry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/registry"
)

// headerTimeout is how long a request's headers may take to arrive.
const headerTimeout = 10 * time.Second

// Registry is a registry in memory, served over plain HTTP.
type Registry struct {
	// Address is the host and port that other containers of the engine reach it at. Its
	// host is a private address, which image clients speak plain HTTP to.
	Address string

	server *http.Server
	served chan error

	mu     sync.Mutex
	pushed []string
}

// Serve returns a registry with no image, served on host until it is closed.
func Serve(ctx context.Context, host string) (*Registry, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return nil, fmt.Errorf("serve a registry: %w", err)
	}

	r := &Registry{Address: listener.Addr().String(), served: make(chan error, 1)}
	images := registry.New(registry.WithReferrersSupport(true),
		registry.Logger(log.New(io.Discard, "", 0)))
	r.server = &http.Server{
		ReadHeaderTimeout: headerTimeout,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			if request.Method == http.MethodPut && strings.Contains(request.URL.Path, "/manifests/") {
				r.mu.Lock()
				r.pushed = append(r.pushed, request.URL.Path)
				r.mu.Unlock()
			}

			images.ServeHTTP(w, request)
		}),
	}

	go func() { r.served <- r.server.Serve(listener) }()

	return r, nil
}

// Pushed returns the path of each manifest pushed so far, in order.
func (r *Registry) Pushed() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.pushed)
}

// Close stops serving, and forgets every image.
func (r *Registry) Close() error {
	err := r.server.Close()
	if served := <-r.served; !errors.Is(served, http.ErrServerClosed) {
		err = errors.Join(err, served)
	}

	return err
}

// Host returns the private address that other containers of the engine reach this one at.
func Host() (string, error) {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return "", fmt.Errorf("find this container's address: %w", err)
	}

	for _, address := range addresses {
		at, ok := address.(*net.IPNet)
		if ok && at.IP.To4() != nil && at.IP.IsPrivate() {
			return at.IP.String(), nil
		}
	}

	return "", errors.New("this container has no private address")
}
