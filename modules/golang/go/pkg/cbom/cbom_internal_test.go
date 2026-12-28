// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cbom

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cdx "github.com/CycloneDX/cyclonedx-go"
)

// newFunc is a function name the tests use.
const newFunc = "New"

func TestParse(t *testing.T) {
	cases := []struct {
		name, pkg, rest string
		ok              bool
	}{
		{"crypto/sha256." + newFunc, "crypto/sha256", newFunc, true},
		{fips + "aes/gcm.(*GCM).Seal", fips + "aes/gcm", "(*GCM).Seal", true},
		{
			fips + "ecdh.ECDH[go.shape.*" + fips + "nistec.P256Point]",
			fips + "ecdh", "ECDH[go.shape.*" + fips + "nistec.P256Point]", true,
		},
		{"crypto/internal/entropy/v1%2e0%2e0.Seed", "crypto/internal/entropy/v1.0.0", "Seed", true},
		{"golang.org/x/crypto/ssh.(*Client).Close", "golang.org/x/crypto/ssh", "(*Client).Close", true},
		{"type:.eq.crypto/internal/fips140/nistec.P256Point", "", "", false},
		{"go:buildid", "", "", false},
	}
	for _, c := range cases {
		s, ok := parse(c.name)
		if ok != c.ok || s.pkg != c.pkg || s.rest != c.rest {
			t.Errorf("parse(%q) = %q, %q, %v; want %q, %q, %v",
				c.name, s.pkg, s.rest, ok, c.pkg, c.rest, c.ok)
		}
	}
}

func TestIsInit(t *testing.T) {
	for rest, want := range map[string]bool{
		"init": true, "init.0": true, "init.0.func1": true, "initGCM": false, newFunc: false,
	} {
		if got := (symbol{rest: rest}).isInit(); got != want {
			t.Errorf("isInit(%q) = %v, want %v", rest, got, want)
		}
	}
}

func TestRuleMatches(t *testing.T) {
	gcm := fn("p", "(*GCM)")
	sha := fn("p", newFunc)
	p256 := instance("p", "nistec.P256Point")

	cases := []struct {
		r    rule
		rest string
		want bool
	}{
		{gcm, "(*GCM).Seal", true},
		{gcm, "(*GCMWithCounterNonce).Seal", false},
		{sha, newFunc, true},
		{sha, newFunc + ".func1", true},
		{sha, "New384", false},
		{p256, "ECDH[go.shape.*crypto/internal/fips140/nistec.P256Point]", true},
		{p256, "ECDH[go.shape.*crypto/internal/fips140/nistec.P384Point]", false},
		{p256, "Bytes", false},
	}
	for _, c := range cases {
		if got := c.r.matches(symbol{pkg: "p", rest: c.rest}); got != c.want {
			t.Errorf("rule %+v matches %q = %v, want %v", c.r, c.rest, got, c.want)
		}
	}
}

// TestEveryStdCryptoPackageHasARule fails when a Go release adds a
// cryptography package the table does not classify, before a binary that
// links it fails to get a CBOM.
func TestEveryStdCryptoPackageHasARule(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "std").Output()
	if err != nil {
		t.Fatalf("go list std: %v", err)
	}

	for p := range strings.FieldsSeq(string(out)) {
		p = strings.TrimPrefix(p, "vendor/")
		if inRoots(p) && len(rulesFor(p)) == 0 {
			t.Errorf("no rule classifies %s", p)
		}
	}
}

// TestAssetNamesAreUnique fails when two rules give one name to different
// assets, since a CBOM keys its components by name.
func TestAssetNamesAreUnique(t *testing.T) {
	byName := map[string]asset{}

	for _, r := range rules {
		for _, a := range r.assets {
			if b, ok := byName[a.name]; ok && b != a {
				t.Errorf("%s names two assets: %+v and %+v", a.name, b, a)
			}

			byName[a.name] = a
		}
	}
}

func TestUnclassified(t *testing.T) {
	_, err := assets([]string{xc + "sha3.New256", xc + "newcipher." + newFunc})
	if err == nil || !strings.Contains(err.Error(), xc+"newcipher") {
		t.Fatalf("assets: got %v, want an error naming %snewcipher", err, xc)
	}
}

func TestFallback(t *testing.T) {
	got, err := assets([]string{fips + "mldsa.Sign"})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := got[mldsa.name]; !ok || len(got) != 1 {
		t.Errorf("assets of ML-DSA without a parameter set = %v, want ML-DSA alone", got)
	}

	got, err = assets([]string{fips + "mldsa.Sign", fips + "mldsa.NewPrivateKey65"})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := got[mldsa65.name]; !ok || len(got) != 1 {
		t.Errorf("assets of ML-DSA-65 = %v, want ML-DSA-65 alone", got)
	}
}

func TestNotGo(t *testing.T) {
	if _, err := BOM(bytes.NewReader([]byte("not an executable"))); err == nil {
		t.Fatal("BOM of a non-executable: got no error")
	}
}

// TestBOM builds programs and checks the CBOM of each lists the cryptography
// it reaches, and not what it does not.
func TestBOM(t *testing.T) {
	const fmtPkg = "fmt"

	cases := []struct {
		name, body    string
		imports       []string
		want, notWant []string
	}{
		{
			name:    "no cryptography",
			imports: []string{fmtPkg},
			body:    `fmt.Println("hello")`,
		},
		{
			name:    "a hash",
			imports: []string{"crypto/sha256", fmtPkg, "os"},
			body:    `fmt.Println(sha256.Sum256([]byte(os.Args[0])))`,
			want:    []string{sha224.name, sha256.name},
			notWant: []string{aesGCM.name, "ECDSA-P-256", tls13.name},
		},
		{
			name:    "ECDH over P-384",
			imports: []string{"crypto/ecdh", "crypto/rand", fmtPkg},
			body:    `k, err := ecdh.P384().GenerateKey(rand.Reader); fmt.Println(k, err)`,
			want:    []string{"ECDH-P-384"},
			notWant: []string{ecdh.name, tls13.name, rsassaPSS.name},
		},
		{
			name:    "a TLS client",
			imports: []string{"crypto/tls", fmtPkg},
			body:    `c, err := tls.Dial("tcp", "localhost:443", nil); fmt.Println(c, err)`,
			want:    []string{tls12.name, tls13.name, aesGCM.name, x25519.name, mlkem768.name},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bom := bomOf(t, c.imports, c.body)

			names := assetNames(bom)
			if c.want == nil && len(names) > 0 {
				t.Errorf("assets = %v, want none", names)
			}

			for _, w := range c.want {
				if !slices.Contains(names, w) {
					t.Errorf("assets = %v, want %s among them", names, w)
				}
			}

			for _, w := range c.notWant {
				if slices.Contains(names, w) {
					t.Errorf("assets = %v, want no %s", names, w)
				}
			}

			var out bytes.Buffer
			if err := Write(&out, bom); err != nil {
				t.Fatal(err)
			}

			if len(names) > 0 && !strings.Contains(out.String(), `"type": "cryptographic-asset"`) {
				t.Error("Write lost the cryptographic-asset component type")
			}
		})
	}
}

// assetNames returns the names of the cryptographic assets bom lists, in its order.
func assetNames(bom *cdx.BOM) []string {
	var names []string

	for i := range *bom.Components {
		if comp := &(*bom.Components)[i]; comp.Type == cdx.ComponentTypeCryptographicAsset {
			names = append(names, comp.Name)
		}
	}

	return names
}

// bomOf builds a program that imports the packages in imports and runs body, for linux/amd64,
// and returns its CBOM.
func bomOf(t *testing.T, imports []string, body string) *cdx.BOM {
	t.Helper()
	dir := t.TempDir()

	var src strings.Builder
	src.WriteString("package main\n\nimport (\n")

	for _, i := range imports {
		src.WriteString("\t\"" + i + "\"\n")
	}

	src.WriteString(")\n\nfunc main() {\n\t" + body + "\n}\n")

	files := map[string]string{
		"go.mod":  "module example.com/cbomtest\n",
		"main.go": src.String(),
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	bin := filepath.Join(dir, "bin")
	//nolint:gosec // G204: bin is under t.TempDir.
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	cmd.Dir = dir

	cmd.Env = append(os.Environ(),
		"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	f, err := os.Open(bin) //nolint:gosec // G304: bin is under t.TempDir
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = f.Close() })

	bom, err := BOM(f)
	if err != nil {
		t.Fatal(err)
	}

	if bom.Metadata.Component.Name != "example.com/cbomtest" {
		t.Errorf("metadata component = %q, want example.com/cbomtest", bom.Metadata.Component.Name)
	}

	return bom
}
