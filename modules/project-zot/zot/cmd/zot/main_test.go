// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/json"
	"testing"
)

func TestConfig(t *testing.T) {
	cfg, err := config()
	if err != nil {
		t.Fatal(err)
	}

	var got struct {
		HTTP struct {
			Address string `json:"address"`
			Port    string `json:"port"`
			TLS     struct {
				Cert string `json:"cert"`
				Key  string `json:"key"`
			} `json:"tls"`
		} `json:"http"`
		Storage struct {
			RootDirectory string `json:"rootDirectory"`
		} `json:"storage"`
	}
	if err := json.Unmarshal([]byte(cfg), &got); err != nil {
		t.Fatal(err)
	}

	if got.HTTP.Address != "0.0.0.0" || got.HTTP.Port != "5000" {
		t.Errorf("listens on %s:%s, want 0.0.0.0:5000", got.HTTP.Address, got.HTTP.Port)
	}

	if got.HTTP.TLS.Cert != certFile || got.HTTP.TLS.Key != keyFile {
		t.Errorf("TLS from %s and %s, want %s and %s",
			got.HTTP.TLS.Cert, got.HTTP.TLS.Key, certFile, keyFile)
	}

	if got.Storage.RootDirectory != root {
		t.Errorf("stores in %s, want %s", got.Storage.RootDirectory, root)
	}
}
