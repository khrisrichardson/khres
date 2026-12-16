// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

package cbom

import (
	"slices"
	"strings"

	cdx "github.com/CycloneDX/cyclonedx-go"
)

// asset is a cryptographic algorithm or protocol, as one CBOM component
// records it.
type asset struct {
	name string
	// primitive is an algorithm's, and empty for a protocol.
	primitive cdx.CryptoPrimitive
	mode      cdx.CryptoAlgorithmMode
	curve     string
	// params identifies the parameter set, such as 768 for ML-KEM-768.
	params string
	// protocol and version are a protocol's.
	protocol cdx.CryptoProtocolType
	version  string
	// oid is set only where one OID names exactly this asset, whatever its key
	// size or mode.
	oid string
}

func alg(name string, primitive cdx.CryptoPrimitive, oid string) asset {
	return asset{name: name, primitive: primitive, oid: oid}
}

func onCurve(name string, primitive cdx.CryptoPrimitive, curve string) asset {
	return asset{name: name, primitive: primitive, curve: curve}
}

func paramSet(name string, primitive cdx.CryptoPrimitive, params, oid string) asset {
	return asset{name: name, primitive: primitive, params: params, oid: oid}
}

func inMode(name string, primitive cdx.CryptoPrimitive, mode cdx.CryptoAlgorithmMode) asset {
	return asset{name: name, primitive: primitive, mode: mode}
}

func protocol(name string, t cdx.CryptoProtocolType, version string) asset {
	return asset{name: name, protocol: t, version: version}
}

const (
	hash      = cdx.CryptoPrimitiveHash
	xof       = cdx.CryptoPrimitiveXOF
	mac       = cdx.CryptoPrimitiveMAC
	block     = cdx.CryptoPrimitiveBlockCipher
	stream    = cdx.CryptoPrimitiveStreamCipher
	ae        = cdx.CryptoPrimitiveAE
	signature = cdx.CryptoPrimitiveSignature
	pke       = cdx.CryptoPrimitivePKE
	kem       = cdx.CryptoPrimitiveKEM
	keyAgree  = cdx.CryptoPrimitiveKeyAgree
	kdf       = cdx.CryptoPrimitiveKDF
	drbg      = cdx.CryptoPrimitiveDRBG
	other     = cdx.CryptoPrimitiveOther
)

var (
	md5       = alg("MD5", hash, "1.2.840.113549.2.5")
	sha1      = alg("SHA-1", hash, "1.3.14.3.2.26")
	sha224    = alg("SHA-224", hash, "2.16.840.1.101.3.4.2.4")
	sha256    = alg("SHA-256", hash, "2.16.840.1.101.3.4.2.1")
	sha384    = alg("SHA-384", hash, "2.16.840.1.101.3.4.2.2")
	sha512    = alg("SHA-512", hash, "2.16.840.1.101.3.4.2.3")
	sha512224 = alg("SHA-512/224", hash, "2.16.840.1.101.3.4.2.5")
	sha512256 = alg("SHA-512/256", hash, "2.16.840.1.101.3.4.2.6")
	sha3224   = alg("SHA3-224", hash, "2.16.840.1.101.3.4.2.7")
	sha3256   = alg("SHA3-256", hash, "2.16.840.1.101.3.4.2.8")
	sha3384   = alg("SHA3-384", hash, "2.16.840.1.101.3.4.2.9")
	sha3512   = alg("SHA3-512", hash, "2.16.840.1.101.3.4.2.10")
	sha3      = alg("SHA-3", hash, "")
	shake128  = alg("SHAKE128", xof, "2.16.840.1.101.3.4.2.11")
	shake256  = alg("SHAKE256", xof, "2.16.840.1.101.3.4.2.12")
	shake     = alg("SHAKE", xof, "")

	ed25519 = alg("Ed25519", signature, "1.3.101.112")
	ed448   = alg("Ed448", signature, "1.3.101.113")
	x25519  = alg("X25519", keyAgree, "1.3.101.110")
	x448    = alg("X448", keyAgree, "1.3.101.111")
	mlkem   = alg("ML-KEM", kem, "")
	mldsa   = alg("ML-DSA", signature, "")
	ecdh    = alg("ECDH", keyAgree, "")
	ecdsa   = alg("ECDSA", signature, "")
	rsa     = alg("RSA", other, "")
	aes     = alg("AES", block, "")
	aesCBC  = inMode("AES-CBC", block, cdx.CryptoAlgorithmModeCBC)
	aesCTR  = inMode("AES-CTR", block, cdx.CryptoAlgorithmModeCTR)
	aesGCM  = inMode("AES-GCM", ae, cdx.CryptoAlgorithmModeGCM)
	hkdf    = alg("HKDF", kdf, "")
	eddsa   = alg("EdDSA", signature, "")
	slhdsa  = alg("SLH-DSA", signature, "")

	mlkem768  = paramSet("ML-KEM-768", kem, "768", "2.16.840.1.101.3.4.4.2")
	mlkem1024 = paramSet("ML-KEM-1024", kem, "1024", "2.16.840.1.101.3.4.4.3")
	mldsa44   = paramSet("ML-DSA-44", signature, "44", "2.16.840.1.101.3.4.3.17")
	mldsa65   = paramSet("ML-DSA-65", signature, "65", "2.16.840.1.101.3.4.3.18")
	mldsa87   = paramSet("ML-DSA-87", signature, "87", "2.16.840.1.101.3.4.3.19")
	// Kyber is the round-3 submission ML-KEM was standardized from; circl
	// keeps its CPA-secure public-key encryption.
	kyber768  = paramSet("Kyber-768", pke, "768", "")
	kyber1024 = paramSet("Kyber-1024", pke, "1024", "")

	rsassaPSS   = alg("RSASSA-PSS", signature, "1.2.840.113549.1.1.10")
	rsassaPKCS1 = alg("RSASSA-PKCS1-v1_5", signature, "")
	rsaesOAEP   = alg("RSAES-OAEP", pke, "1.2.840.113549.1.1.7")
	rsaesPKCS1  = alg("RSAES-PKCS1-v1_5", pke, "1.2.840.113549.1.1.1")
	tls         = protocol("TLS", cdx.CryptoProtocolTypeTLS, "")
	ssh         = protocol("SSH 2.0", cdx.CryptoProtocolTypeSSH, "2.0")
	openpgp     = protocol("OpenPGP", cdx.CryptoProtocolTypeOther, "")
	tls10       = protocol("TLS 1.0", cdx.CryptoProtocolTypeTLS, "1.0")
	tls11       = protocol("TLS 1.1", cdx.CryptoProtocolTypeTLS, "1.1")
	tls12       = protocol("TLS 1.2", cdx.CryptoProtocolTypeTLS, "1.2")
	tls13       = protocol("TLS 1.3", cdx.CryptoProtocolTypeTLS, "1.3")
)

// curves are the NIST curves of crypto/internal/fips140/nistec, by the point
// type a generic ECDH or ECDSA function is instantiated with.
var curves = []struct{ point, name string }{
	{"crypto/internal/fips140/nistec.P224Point", "P-224"},
	{"crypto/internal/fips140/nistec.P256Point", "P-256"},
	{"crypto/internal/fips140/nistec.P384Point", "P-384"},
	{"crypto/internal/fips140/nistec.P521Point", "P-521"},
}

// rule says what cryptography a package implements, or a function or type of
// it, or a generic instantiation with a type argument. A rule with no assets
// classifies a package that implements none of its own, such as a wrapper or a
// field arithmetic.
type rule struct {
	pkg string
	// symbol, when set, is a function or a method set, such as
	// (*DecapsulationKey768), that the rule is for.
	symbol string
	// typeArg, when set, is a type argument an instantiation must have.
	typeArg string
	// fallback marks a package's rule that applies only when no other rule of
	// the package matched, naming the family when the binary shows no
	// parameter set.
	fallback bool
	assets   []asset
}

func pkg(path string, assets ...asset) rule { return rule{pkg: path, assets: assets} }

func fallback(path string, assets ...asset) rule {
	return rule{pkg: path, fallback: true, assets: assets}
}

func fn(path, symbol string, assets ...asset) rule {
	return rule{pkg: path, symbol: symbol, assets: assets}
}

func instance(path, typeArg string, assets ...asset) rule {
	return rule{pkg: path, typeArg: typeArg, assets: assets}
}

// roots are the import path prefixes of the modules that implement
// cryptography. A package under one that a binary links must have a rule, so
// the CBOM cannot leave out what nobody classified. Go's standard library
// vendors part of golang.org/x/crypto under vendor/.
var roots = []string{
	"crypto",
	"golang.org/x/crypto",
	"github.com/cloudflare/circl",
	"github.com/ProtonMail/go-crypto",
	"github.com/pjbgf/sha1cd",
}

// inRoots reports whether pkg, an import path with any vendor/ prefix
// removed, belongs to a module of roots.
func inRoots(pkg string) bool {
	for _, r := range roots {
		if pkg == r || strings.HasPrefix(pkg, r+"/") {
			return true
		}
	}

	return false
}

// The import path prefixes of the table's packages.
const (
	fips   = "crypto/internal/fips140/"
	xc     = "golang.org/x/crypto/"
	circl  = "github.com/cloudflare/circl/"
	proton = "github.com/ProtonMail/go-crypto/"
	sha1cd = "github.com/pjbgf/sha1cd"
)

// rules is every rule, for Go 1.27's standard library and the modules of
// roots. Small functions are inlined and leave no symbol, so a rule names a
// package, a method set or a generic instantiation, which survive, and names
// a function only where the parameter set is in its name.
var rules = slices.Concat(stdRules, moduleRules, curveRules(), mldsaRules())

// stdRules are the rules of Go's standard library, its vendored
// golang.org/x/crypto included.
var stdRules = []rule{
	pkg("crypto"),
	pkg("crypto/aes"),
	pkg("crypto/cipher"),
	fn("crypto/des", "(*desCipher)", alg("DES", block, "")),
	fn("crypto/des", "(*tripleDESCipher)", alg("3DES", block, "")),
	pkg("crypto/des"),
	pkg("crypto/dsa", alg("DSA", signature, "1.2.840.10040.4.1")),
	fn("crypto/ecdh", "(*x25519Curve)", x25519),
	fn("crypto/ecdh", "x25519ScalarMult", x25519),
	pkg("crypto/ecdh"),
	pkg("crypto/ecdsa"),
	pkg("crypto/ed25519"),
	pkg("crypto/elliptic"),
	pkg("crypto/fips140"),
	pkg("crypto/hkdf"),
	pkg("crypto/hmac"),
	pkg("crypto/hpke", alg("HPKE", pke, "")),
	pkg("crypto/internal/boring"),
	pkg("crypto/internal/boring/bbig"),
	pkg("crypto/internal/boring/bcache"),
	pkg("crypto/internal/boring/sig"),
	pkg("crypto/internal/constanttime"),
	pkg("crypto/internal/cryptotest"),
	pkg("crypto/internal/cryptotest/wycheproof"),
	pkg("crypto/internal/cryptotest/x509limbo"),
	pkg("crypto/internal/entropy"),
	// The FIPS 140-3 entropy source conditions its samples with a SHA-384 of
	// its own.
	pkg("crypto/internal/entropy/v1.0.0", sha384),
	pkg("crypto/internal/fips140"),
	pkg(fips+"aes", aes),
	fn(fips+"aes", "(*CBCEncrypter)", aesCBC),
	fn(fips+"aes", "(*CBCDecrypter)", aesCBC),
	fn(fips+"aes", "(*CTR)", aesCTR),
	pkg(fips + "aes/gcm"),
	fn(fips+"aes/gcm", "(*GCM)", aesGCM),
	fn(fips+"aes/gcm", "(*CMAC)", alg("AES-CMAC", mac, "")),
	fn(fips+"aes/gcm", "(*CounterKDF)", alg("KDF in Counter Mode (CMAC-AES)", kdf, "")),
	pkg(fips + "alias"),
	pkg(fips + "bigmod"),
	pkg(fips + "check"),
	pkg(fips + "check/checktest"),
	pkg(fips+"drbg", alg("CTR_DRBG", drbg, "")),
	fallback(fips+"ecdh", ecdh),
	fallback(fips+"ecdsa", ecdsa),
	pkg(fips+"ed25519", ed25519),
	pkg(fips + "edwards25519"),
	pkg(fips + "edwards25519/field"),
	pkg(fips+"hkdf", hkdf),
	pkg(fips+"hmac", alg("HMAC", mac, "")),
	fallback(fips+"mldsa", mldsa),
	fallback(fips+"mlkem", mlkem),
	fn(fips+"mlkem", "(*DecapsulationKey768)", mlkem768),
	fn(fips+"mlkem", "(*EncapsulationKey768)", mlkem768),
	fn(fips+"mlkem", "(*DecapsulationKey1024)", mlkem1024),
	fn(fips+"mlkem", "(*EncapsulationKey1024)", mlkem1024),
	pkg(fips + "nistec"),
	pkg(fips + "nistec/fiat"),
	pkg(fips+"pbkdf2", alg("PBKDF2", kdf, "1.2.840.113549.1.5.12")),
	fallback(fips+"rsa", rsa),
	fn(fips+"rsa", "SignPSS", rsassaPSS),
	fn(fips+"rsa", "VerifyPSS", rsassaPSS),
	fn(fips+"rsa", "SignPKCS1v15", rsassaPKCS1),
	fn(fips+"rsa", "VerifyPKCS1v15", rsassaPKCS1),
	fn(fips+"rsa", "EncryptOAEP", rsaesOAEP),
	fn(fips+"rsa", "DecryptOAEP", rsaesOAEP),
	// The base algorithm of each family. The variants are registered with
	// crypto.Hash by the public packages below.
	pkg(fips+"sha256", sha256),
	pkg(fips + "sha3"),
	fn(fips+"sha3", "(*Digest)", sha3),
	fn(fips+"sha3", "(*SHAKE)", shake),
	pkg(fips+"sha512", sha512),
	pkg(fips+"ssh", alg("SSH KDF", kdf, "")),
	pkg(fips + "subtle"),
	// The key derivations of TLS, which FIPS 140-3 tests on their own. The
	// protocol is crypto/tls's.
	pkg(fips+"tls12", alg("TLS 1.2 PRF", kdf, "")),
	pkg(fips+"tls13", alg("TLS 1.3 key schedule", kdf, "")),
	pkg("crypto/internal/fips140cache"),
	pkg("crypto/internal/fips140deps"),
	pkg("crypto/internal/fips140deps/byteorder"),
	pkg("crypto/internal/fips140deps/cpu"),
	pkg("crypto/internal/fips140deps/godebug"),
	pkg("crypto/internal/fips140deps/time"),
	pkg("crypto/internal/fips140hash"),
	pkg("crypto/internal/fips140only"),
	pkg("crypto/internal/fips140test"),
	pkg("crypto/internal/impl"),
	pkg("crypto/internal/rand"),
	pkg("crypto/internal/randutil"),
	pkg("crypto/internal/sysrand"),
	pkg("crypto/internal/sysrand/internal/seccomp"),
	pkg("crypto/md5", md5),
	pkg("crypto/mldsa"),
	pkg("crypto/mlkem"),
	pkg("crypto/mlkem/mlkemtest"),
	pkg("crypto/pbkdf2"),
	pkg("crypto/rand"),
	pkg("crypto/rc4", alg("RC4", stream, "1.2.840.113549.3.4")),
	pkg("crypto/rsa"),
	fn("crypto/rsa", "EncryptPKCS1v15", rsaesPKCS1),
	fn("crypto/rsa", "DecryptPKCS1v15", rsaesPKCS1),
	pkg("crypto/sha1", sha1),
	// Each registers every variant with crypto.Hash in its initializer, so
	// linking the package makes every variant reachable.
	pkg("crypto/sha256", sha224, sha256),
	pkg("crypto/sha3", sha3224, sha3256, sha3384, sha3512),
	fn("crypto/sha3", "(*SHAKE)", shake),
	fn("crypto/sha3", "NewSHAKE128", shake128),
	fn("crypto/sha3", "NewSHAKE256", shake256),
	pkg("crypto/sha512", sha384, sha512, sha512224, sha512256),
	pkg("crypto/subtle"),
	fallback("crypto/tls", tls),
	// A TLS 1.3 handshake has states of its own; TLS 1.0 to 1.2 share theirs,
	// and 1.0 and 1.1 a PRF.
	fn("crypto/tls", "(*clientHandshakeStateTLS13)", tls13),
	fn("crypto/tls", "(*serverHandshakeStateTLS13)", tls13),
	fn("crypto/tls", "(*clientHandshakeState)", tls12),
	fn("crypto/tls", "(*serverHandshakeState)", tls12),
	fn("crypto/tls", "prf10", tls10, tls11),
	pkg("crypto/tls/internal/fips140tls"),
	pkg("crypto/x509"),
	pkg("crypto/x509/pkix"),
}

// moduleRules are the rules of the other modules of roots. Only the packages
// that a binary of this workspace has linked are here; the next one fails the
// binary's CBOM until it has a rule.
var moduleRules = []rule{
	pkg(xc+"argon2", alg("Argon2", kdf, "")),
	pkg(xc+"bcrypt", alg("bcrypt", kdf, "")),
	pkg(xc+"blake2b", alg("BLAKE2b", hash, "")),
	pkg(xc+"blake2s", alg("BLAKE2s", hash, "")),
	pkg(xc+"blowfish", alg("Blowfish", block, "")),
	pkg(xc+"cast5", alg("CAST5", block, "")),
	pkg(xc+"chacha20", alg("ChaCha20", stream, "")),
	pkg(xc+"chacha20poly1305", alg("ChaCha20-Poly1305", ae, "1.2.840.113549.1.9.16.3.18")),
	pkg(xc + "cryptobyte"),
	pkg(xc + "cryptobyte/asn1"),
	pkg(xc+"curve25519", x25519),
	pkg(xc + "ed25519"),
	pkg(xc+"hkdf", hkdf),
	pkg(xc + "internal/alias"),
	pkg(xc+"internal/poly1305", alg("Poly1305", mac, "")),
	pkg(xc+"md4", alg("MD4", hash, "1.2.840.113549.2.4")),
	pkg(xc + "pbkdf2"),
	pkg(xc+"ripemd160", alg("RIPEMD-160", hash, "1.3.36.3.2.1")),
	pkg(xc+"salsa20", alg("Salsa20", stream, "")),
	pkg(xc + "salsa20/salsa"),
	pkg(xc+"scrypt", alg("scrypt", kdf, "")),
	pkg(xc + "sha3"),
	pkg(xc+"ssh", ssh),
	pkg(xc + "ssh/agent"),
	pkg(xc+"ssh/internal/bcrypt_pbkdf", alg("bcrypt_pbkdf", kdf, "")),
	pkg(xc + "ssh/knownhosts"),

	pkg(circl+"dh/x25519", x25519),
	pkg(circl+"dh/x448", x448),
	pkg(circl + "ecc/goldilocks"),
	pkg(circl + "internal/conv"),
	pkg(circl + "internal/sha3"),
	pkg(circl+"kem/mlkem/mlkem768", mlkem768),
	pkg(circl+"kem/mlkem/mlkem1024", mlkem1024),
	pkg(circl + "math"),
	pkg(circl + "math/fp25519"),
	pkg(circl + "math/fp448"),
	pkg(circl + "math/mlsbset"),
	pkg(circl + "pke/kyber/internal/common"),
	pkg(circl+"pke/kyber/kyber768", kyber768),
	pkg(circl+"pke/kyber/kyber768/internal", kyber768),
	pkg(circl+"pke/kyber/kyber1024", kyber1024),
	pkg(circl+"pke/kyber/kyber1024/internal", kyber1024),
	pkg(circl+"sign/ed25519", ed25519),
	pkg(circl+"sign/ed448", ed448),
	pkg(circl + "sign/internal/dilithium"),
	pkg(circl+"sign/mldsa/mldsa44", mldsa44),
	pkg(circl+"sign/mldsa/mldsa44/internal", mldsa44),
	pkg(circl+"sign/mldsa/mldsa65", mldsa65),
	pkg(circl+"sign/mldsa/mldsa65/internal", mldsa65),
	pkg(circl+"sign/mldsa/mldsa87", mldsa87),
	pkg(circl+"sign/mldsa/mldsa87/internal", mldsa87),
	pkg(circl+"sign/slhdsa", slhdsa),
	pkg(circl + "simd/keccakf1600"),

	pkg(proton + "bitcurves"),
	pkg(proton + "brainpool"),
	pkg(proton+"eax", alg("EAX", ae, "")),
	pkg(proton + "internal/byteutil"),
	pkg(proton+"ocb", alg("OCB", ae, "")),
	pkg(proton+"openpgp", openpgp),
	// CycloneDX 1.6 has no key-wrap primitive; 1.7 adds one.
	pkg(proton+"openpgp/aes/keywrap", alg("AES-KW", other, "")),
	pkg(proton + "openpgp/armor"),
	pkg(proton+"openpgp/ecdh", ecdh),
	pkg(proton+"openpgp/ecdsa", ecdsa),
	pkg(proton+"openpgp/ed25519", ed25519),
	pkg(proton+"openpgp/ed448", ed448),
	pkg(proton+"openpgp/eddsa", eddsa),
	pkg(proton+"openpgp/elgamal", alg("ElGamal", pke, "")),
	pkg(proton + "openpgp/errors"),
	pkg(proton + "openpgp/internal/algorithm"),
	pkg(proton + "openpgp/internal/ecc"),
	pkg(proton + "openpgp/internal/encoding"),
	// The composite schemes of OpenPGP's post-quantum extension: ML-DSA with
	// EdDSA, and ML-KEM with ECDH.
	pkg(proton+"openpgp/mldsa_eddsa", mldsa, eddsa),
	pkg(proton+"openpgp/mlkem_ecdh", mlkem, ecdh),
	pkg(proton + "openpgp/packet"),
	pkg(proton+"openpgp/s2k", alg("OpenPGP S2K", kdf, "")),
	pkg(proton+"openpgp/slhdsa", slhdsa),
	pkg(proton+"openpgp/x25519", x25519),
	pkg(proton+"openpgp/x448", x448),

	pkg(sha1cd, sha1),
	pkg(sha1cd + "/internal/cpu"),
	pkg(sha1cd + "/ubc"),
}

// curveRules are the rules of ECDH and ECDSA over each NIST curve.
func curveRules() []rule {
	r := make([]rule, 0, 2*len(curves))
	for _, c := range curves {
		r = append(r,
			instance(fips+"ecdh", c.point, onCurve("ECDH-"+c.name, keyAgree, c.name)),
			instance(fips+"ecdsa", c.point, onCurve("ECDSA-"+c.name, signature, c.name)))
	}

	return r
}

// mldsaRules are the rules of each ML-DSA parameter set, by the functions
// that make its keys.
func mldsaRules() []rule {
	sets := []*asset{&mldsa44, &mldsa65, &mldsa87}
	makers := []string{"GenerateKey", "NewPrivateKey", "NewPublicKey"}

	r := make([]rule, 0, len(sets)*len(makers))
	for _, a := range sets {
		for _, m := range makers {
			r = append(r, fn(fips+"mldsa", m+a.params, *a))
		}
	}

	return r
}

// matches reports whether r applies to s, a function of r's package.
func (r *rule) matches(s symbol) bool {
	if r.symbol != "" {
		rest := strings.TrimPrefix(s.rest, r.symbol)
		if len(rest) == len(s.rest) || (rest != "" && rest[0] != '.' && rest[0] != '[') {
			return false
		}
	}

	return r.typeArg == "" || strings.Contains(s.typeArgs(), r.typeArg)
}
