// SPDX-License-Identifier: MPL-2.0

// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// The Sigstore instance and the legacy cases here are ported from the pinned
// Talos release's cosign_keyless_local_test.go, beside the cosign.go that
// talos.go ports. The cases of a bundle are this repository's, as Talos tests
// those against images on public registries.

package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"maps"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	ct "github.com/google/certificate-transparency-go"
	"github.com/google/certificate-transparency-go/tls"
	ctx509 "github.com/google/certificate-transparency-go/x509"
	"github.com/google/certificate-transparency-go/x509util"
	ggcrv1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	rekorpb "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"
	"github.com/sigstore/rekor/pkg/util"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"github.com/sigstore/sigstore/pkg/cryptoutils"
	"github.com/sigstore/sigstore/pkg/signature"
	"google.golang.org/protobuf/encoding/protojson"
)

const (
	testIssuer  = "https://issuer.test"
	testSubject = "signer@example.com"
	// notLogged is what is wrong with an entry no trusted log vouches for.
	notLogged = "not enough verified log entries from transparency log: 0 < 1"
)

// testSigstore is a Sigstore instance of a test's own: a Fulcio CA, root and
// intermediate, a certificate transparency log and a Rekor transparency log. It
// signs what a keyless signature carries, and is the trusted material to verify
// it against.
type testSigstore struct {
	root.BaseTrustedMaterial

	rootCert         *x509.Certificate
	intermediateCert *x509.Certificate
	intermediateKey  *ecdsa.PrivateKey

	ctlogKey, rekorKey  *ecdsa.PrivateKey
	ctlogID, rekorLogID [32]byte
	since               time.Time
}

// FulcioCertificateAuthorities returns the instance's CA.
func (ts *testSigstore) FulcioCertificateAuthorities() []root.CertificateAuthority {
	return []root.CertificateAuthority{&root.FulcioCertificateAuthority{
		Root: ts.rootCert, Intermediates: []*x509.Certificate{ts.intermediateCert},
	}}
}

// CTLogs returns the instance's certificate transparency log.
func (ts *testSigstore) CTLogs() map[string]*root.TransparencyLog {
	return map[string]*root.TransparencyLog{hex.EncodeToString(ts.ctlogID[:]): {
		ID: ts.ctlogID[:], HashFunc: crypto.SHA256,
		PublicKey: &ts.ctlogKey.PublicKey, SignatureHashFunc: crypto.SHA256,
	}}
}

// RekorLogs returns the instance's transparency log.
func (ts *testSigstore) RekorLogs() map[string]*root.TransparencyLog {
	return map[string]*root.TransparencyLog{hex.EncodeToString(ts.rekorLogID[:]): {
		BaseURL: "https://rekor.test", ID: ts.rekorLogID[:], ValidityPeriodStart: ts.since,
		HashFunc:  crypto.SHA256,
		PublicKey: &ts.rekorKey.PublicKey, SignatureHashFunc: crypto.SHA256,
	}}
}

// noError fails the test for an error.
func noError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func newTestSigstore(t *testing.T) *testSigstore {
	t.Helper()

	now := time.Now()
	ts := &testSigstore{
		since: now.Add(-time.Hour), intermediateKey: newKey(t), ctlogKey: newKey(t), rekorKey: newKey(t),
	}

	authority := func(name string) *x509.Certificate {
		return &x509.Certificate{
			SerialNumber:          newSerialNumber(t),
			Subject:               pkix.Name{CommonName: name},
			NotBefore:             now.Add(-time.Hour),
			NotAfter:              now.Add(24 * time.Hour),
			KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
			BasicConstraintsValid: true,
			IsCA:                  true,
		}
	}

	rootKey, rootTemplate := newKey(t), authority("test root")
	ts.rootCert = newCertificate(t, rootTemplate, rootTemplate, rootKey, &rootKey.PublicKey)
	ts.intermediateCert = newCertificate(t, authority("test intermediate"), ts.rootCert, rootKey,
		&ts.intermediateKey.PublicKey)
	ts.ctlogID = logID(t, &ts.ctlogKey.PublicKey)
	ts.rekorLogID = logID(t, &ts.rekorKey.PublicKey)

	return ts
}

// issue issues a signing certificate as Fulcio does, with an SCT when logged: the
// log signs the certificate as it is without the extension that holds the SCT.
func (ts *testSigstore) issue(
	t *testing.T, subject, issuer string, logged bool,
) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()

	key, now := newKey(t), time.Now()
	template := &x509.Certificate{
		SerialNumber:   newSerialNumber(t),
		EmailAddresses: []string{subject},
		NotBefore:      now.Add(-time.Minute),
		NotAfter:       now.Add(10 * time.Minute),
		KeyUsage:       x509.KeyUsageDigitalSignature,
		ExtKeyUsage:    []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning},
		ExtraExtensions: []pkix.Extension{{
			// Fulcio's extension for the OIDC issuer.
			Id: asn1.ObjectIdentifier{1, 3, 6, 1, 4, 1, 57264, 1, 1}, Value: []byte(issuer),
		}},
	}

	if logged {
		pre := newCertificate(t, template, ts.intermediateCert, ts.intermediateKey, &key.PublicKey)
		template.ExtraExtensions = append(template.ExtraExtensions, ts.signSCT(t, pre))
	}

	return newCertificate(t, template, ts.intermediateCert, ts.intermediateKey, &key.PublicKey), key
}

// signSCT returns the extension that holds the SCT of a precertificate.
func (ts *testSigstore) signSCT(t *testing.T, pre *x509.Certificate) pkix.Extension {
	t.Helper()

	sct := ct.SignedCertificateTimestamp{
		SCTVersion: ct.V1,
		LogID:      ct.LogID{KeyID: ts.ctlogID},
		Timestamp:  uint64(time.Now().UnixMilli()),
	}

	input, err := ct.SerializeSCTSignatureInput(sct, ct.LogEntry{Leaf: ct.MerkleTreeLeaf{
		Version:  ct.V1,
		LeafType: ct.TimestampedEntryLeafType,
		TimestampedEntry: &ct.TimestampedEntry{
			Timestamp: sct.Timestamp,
			EntryType: ct.PrecertLogEntryType,
			PrecertEntry: &ct.PreCert{
				IssuerKeyHash:  sha256.Sum256(ts.intermediateCert.RawSubjectPublicKeyInfo),
				TBSCertificate: pre.RawTBSCertificate,
			},
		},
	}})
	noError(t, err)

	sct.Signature = ct.DigitallySigned{
		Algorithm: tls.SignatureAndHashAlgorithm{Hash: tls.SHA256, Signature: tls.ECDSA},
		Signature: signHash(t, ts.ctlogKey, input),
	}

	list, err := x509util.MarshalSCTsIntoSCTList([]*ct.SignedCertificateTimestamp{&sct})
	noError(t, err)

	scts, err := tls.Marshal(*list)
	noError(t, err)

	value, err := asn1.Marshal(scts)
	noError(t, err)

	return pkix.Extension{Id: asn1.ObjectIdentifier(ctx509.OIDExtensionCTSCT), Value: value}
}

// signed is a keyless signature of content, and what goes with it.
type signed struct {
	content     []byte
	signature   []byte
	certificate *x509.Certificate

	// The Rekor entry: its body, its payload, and the log's signature over that.
	body      []byte
	entry     tlog.RekorPayload
	timestamp []byte
}

// sign signs content with a new certificate for subject and logs the signature.
func (ts *testSigstore) sign(t *testing.T, content []byte, subject, issuer string) signed {
	t.Helper()

	cert, key := ts.issue(t, subject, issuer, true)

	return ts.signWith(t, content, cert, key)
}

// signWith signs content with a certificate's key and logs the signature.
func (ts *testSigstore) signWith(
	t *testing.T, content []byte, cert *x509.Certificate, key *ecdsa.PrivateKey,
) signed {
	t.Helper()

	s := signed{content: content, signature: signHash(t, key, content), certificate: cert}

	certPEM, err := cryptoutils.MarshalCertificateToPEM(cert)
	noError(t, err)

	digest := sha256.Sum256(content)

	body, err := json.Marshal(map[string]any{
		"apiVersion": "0.0.1",
		"kind":       "hashedrekord",
		"spec": map[string]any{
			"data": map[string]any{"hash": map[string]any{
				"algorithm": "sha256", "value": hex.EncodeToString(digest[:]),
			}},
			"signature": map[string]any{
				"content":   base64.StdEncoding.EncodeToString(s.signature),
				"publicKey": map[string]any{"content": base64.StdEncoding.EncodeToString(certPEM)},
			},
		},
	})
	noError(t, err)

	s.body = body
	s.entry = tlog.RekorPayload{
		Body:           base64.StdEncoding.EncodeToString(body),
		IntegratedTime: time.Now().Unix(),
		LogIndex:       1000,
		LogID:          hex.EncodeToString(ts.rekorLogID[:]),
	}
	ts.promise(t, &s)

	return s
}

// promise signs the entry of s as the log does, its promise to include it.
func (ts *testSigstore) promise(t *testing.T, s *signed) {
	t.Helper()

	contents, err := json.Marshal(s.entry)
	noError(t, err)

	canonical, err := jsoncanonicalizer.Transform(contents)
	noError(t, err)

	s.timestamp = signHash(t, ts.rekorKey, canonical)
}

// legacy returns the annotations of a legacy signature's layer.
func (s *signed) legacy(t *testing.T) map[string]string {
	t.Helper()

	certPEM, err := cryptoutils.MarshalCertificateToPEM(s.certificate)
	noError(t, err)

	rekor, err := json.Marshal(map[string]any{
		"SignedEntryTimestamp": s.timestamp, "Payload": s.entry,
	})
	noError(t, err)

	return map[string]string{
		signatureAnnotationKey:   base64.StdEncoding.EncodeToString(s.signature),
		certificateAnnotationKey: string(certPEM),
		bundleAnnotationKey:      string(rekor),
	}
}

// bundle returns s as a Sigstore bundle, whose entry is the only one of its log.
func (s *signed) bundle(t *testing.T, ts *testSigstore) string {
	t.Helper()

	id, err := hex.DecodeString(s.entry.LogID)
	noError(t, err)

	signer, err := signature.LoadECDSASignerVerifier(ts.rekorKey, crypto.SHA256)
	noError(t, err)

	leaf := sha256.Sum256(append([]byte{0}, s.body...))
	checkpoint, err := util.CreateAndSignCheckpoint(
		t.Context(), "rekor.test", 1, 1, leaf[:], signer)
	noError(t, err)

	digest := sha256.Sum256(s.content)

	return encoded(t, digest[:], s.signature, &protobundle.VerificationMaterial{
		Content: &protobundle.VerificationMaterial_Certificate{
			Certificate: &protocommon.X509Certificate{RawBytes: s.certificate.Raw},
		},
		TlogEntries: []*rekorpb.TransparencyLogEntry{{
			LogIndex:          s.entry.LogIndex,
			LogId:             &protocommon.LogId{KeyId: id},
			KindVersion:       &rekorpb.KindVersion{Kind: "hashedrekord", Version: "0.0.1"},
			IntegratedTime:    s.entry.IntegratedTime,
			InclusionPromise:  &rekorpb.InclusionPromise{SignedEntryTimestamp: s.timestamp},
			CanonicalizedBody: s.body,
			InclusionProof: &rekorpb.InclusionProof{
				RootHash: leaf[:], TreeSize: 1,
				Checkpoint: &rekorpb.Checkpoint{Envelope: string(checkpoint)},
			},
		}},
	})
}

// encoded returns a Sigstore bundle of a signature over what has digest.
func encoded(
	t *testing.T, digest, sig []byte, material *protobundle.VerificationMaterial,
) string {
	t.Helper()

	contents, err := protojson.Marshal(&protobundle.Bundle{
		MediaType:            bundleType,
		VerificationMaterial: material,
		Content: &protobundle.Bundle_MessageSignature{MessageSignature: &protocommon.MessageSignature{
			MessageDigest: &protocommon.HashOutput{
				Algorithm: protocommon.HashAlgorithm_SHA2_256, Digest: digest,
			},
			Signature: sig,
		}},
	})
	noError(t, err)

	return string(contents)
}

func newCertificate(
	t *testing.T, template, parent *x509.Certificate, parentKey *ecdsa.PrivateKey,
	public *ecdsa.PublicKey,
) *x509.Certificate {
	t.Helper()

	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, parentKey)
	noError(t, err)

	cert, err := x509.ParseCertificate(der)
	noError(t, err)

	return cert
}

func newSerialNumber(t *testing.T) *big.Int {
	t.Helper()

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	noError(t, err)

	return serial
}

// signHash signs content by its SHA-256.
func signHash(t *testing.T, key *ecdsa.PrivateKey, content []byte) []byte {
	t.Helper()

	hash := sha256.Sum256(content)
	sig, err := ecdsa.SignASN1(rand.Reader, key, hash[:])
	noError(t, err)

	return sig
}

// logID returns a transparency log's ID, the SHA-256 of its public key.
func logID(t *testing.T, public *ecdsa.PublicKey) [32]byte {
	t.Helper()

	der, err := x509.MarshalPKIXPublicKey(public)
	noError(t, err)

	return sha256.Sum256(der)
}

// The forms a signature is stored in.
const (
	formLegacy   = "legacy"
	formReferrer = "referrer"
	formTag      = "bundle tag"
)

// toSign returns what a signature of the image in form is over: the image's
// manifest for a bundle, and a payload that names it for the legacy form.
func (i *signedImage) toSign(t *testing.T, form string) []byte {
	t.Helper()

	if form == formLegacy {
		return i.payload(0)
	}

	desc, err := remote.Get(i.repo.Digest(i.digest.String()))
	noError(t, err)

	return desc.Manifest
}

// storeLegacy stores a legacy signature of the image.
func (i *signedImage) storeLegacy(t *testing.T, content []byte, annotations map[string]string) {
	t.Helper()

	img, err := mutate.Append(mutate.MediaType(empty.Image, types.OCIManifestSchema1),
		mutate.Addendum{Layer: static.NewLayer(content, simpleSigning), Annotations: annotations})
	noError(t, err)
	noError(t, remote.Write(i.tag(".sig"), img))
}

// storeBundle stores contents as a bundle of the image, in form.
func (i *signedImage) storeBundle(t *testing.T, form, contents string) {
	t.Helper()

	img := newBundle(t, contents)
	if form == formReferrer {
		noError(t, i.refer("bundle", img))

		return
	}

	noError(t, remote.Write(i.tag(""), img))
}

// store stores s as a signature of the image, in form.
func (i *signedImage) store(t *testing.T, form string, ts *testSigstore, s *signed) {
	t.Helper()

	if form == formLegacy {
		i.storeLegacy(t, s.content, s.legacy(t))
	} else {
		i.storeBundle(t, form, s.bundle(t, ts))
	}
}

// refuses fails the test unless err refuses an image, as one whose signature
// was read, for a reason that holds want, or is nil when want is "".
func refuses(t *testing.T, err error, want string) {
	t.Helper()

	switch {
	case want == "" && err != nil:
		t.Errorf("verifyImage() = %v; want the image accepted", err)
	case want != "" && (err == nil || unreachable(err) || !strings.Contains(err.Error(), want)):
		t.Errorf("verifyImage() = %v; want it refused: %s", err, want)
	}
}

// A keyless signature is accepted in each form, and refused in each once any one
// thing it rests on is another's.
func TestVerifyImageKeyless(t *testing.T) {
	ts := newTestSigstore(t)

	co, err := keylessCheckOpts(ts, testIssuer, testSubject, "")
	noError(t, err)

	for what, tc := range map[string]struct {
		tamper func(t *testing.T, s *signed)
		want   string
	}{
		"valid": {},
		"another subject": {func(t *testing.T, s *signed) {
			t.Helper()

			*s = ts.sign(t, s.content, "someone-else@example.com", testIssuer)
		}, "failed to verify certificate identity"},
		"another issuer": {func(t *testing.T, s *signed) {
			t.Helper()

			*s = ts.sign(t, s.content, testSubject, "https://another-issuer.test")
		}, "failed to verify certificate identity"},
		"another entry timestamp": {func(_ *testing.T, s *signed) {
			s.timestamp[len(s.timestamp)-1] ^= 0xff
		}, notLogged},
		"another integrated time": {func(_ *testing.T, s *signed) {
			s.entry.IntegratedTime++
		}, notLogged},
		"another log index": {func(_ *testing.T, s *signed) { s.entry.LogIndex++ }, notLogged},
		"another log": {func(_ *testing.T, s *signed) {
			s.entry.LogID = strings.Repeat("00", 32)
		}, notLogged},
		"another signature": {func(t *testing.T, s *signed) {
			t.Helper()

			s.signature = ts.sign(t, s.content, testSubject, testIssuer).signature
		}, "transparency log signature does not match"},
		"another certificate": {func(t *testing.T, s *signed) {
			t.Helper()

			s.certificate = ts.sign(t, s.content, testSubject, testIssuer).certificate
		}, "transparency log certificate does not match"},
		"an entry of other content": {func(t *testing.T, s *signed) {
			t.Helper()

			content := s.content
			*s = ts.sign(t, []byte("other content"), testSubject, testIssuer)
			s.content = content
		}, "transparency log hashedrekord entry digest"},
		"signed after the certificate ran out": {func(t *testing.T, s *signed) {
			t.Helper()

			s.entry.IntegratedTime = s.certificate.NotAfter.Add(time.Hour).Unix()
			ts.promise(t, s)
		}, "integrated time outside certificate validity"},
		"a certificate without an SCT": {func(t *testing.T, s *signed) {
			t.Helper()

			cert, key := ts.issue(t, testSubject, testIssuer, false)
			*s = ts.signWith(t, s.content, cert, key)
		}, "failed to verify signed certificate timestamp"},
		"a certificate of another CA": {func(t *testing.T, s *signed) {
			t.Helper()

			cert, key := newTestSigstore(t).issue(t, testSubject, testIssuer, true)
			*s = ts.signWith(t, s.content, cert, key)
		}, "failed to verify leaf certificate"},
	} {
		for _, form := range []string{formLegacy, formReferrer, formTag} {
			t.Run(what+"/"+form, func(t *testing.T) {
				i := newImage(t)

				s := ts.sign(t, i.toSign(t, form), testSubject, testIssuer)
				if tc.tamper != nil {
					tc.tamper(t, &s)
				}

				i.store(t, form, ts, &s)

				_, err := verifyImage(t.Context(), i.ref(), co)
				refuses(t, err, tc.want)
			})
		}
	}
}

// A signature of one image is none of another, in any form, keyless or by a key.
func TestVerifyImageOfAnother(t *testing.T) {
	ts, key := newTestSigstore(t), newKey(t)

	keyless, err := keylessCheckOpts(ts, testIssuer, testSubject, "")
	noError(t, err)

	verifier, err := signature.LoadVerifier(key.Public(), crypto.SHA256)
	noError(t, err)

	for form, want := range map[string]string{
		formLegacy:   "invalid or missing digest in claim",
		formReferrer: "artifact does not match digest",
		formTag:      "artifact does not match digest",
	} {
		t.Run(form, func(t *testing.T) {
			i, other := newImage(t), newImage(t)
			content := other.toSign(t, form)

			s := ts.sign(t, content, testSubject, testIssuer)
			i.store(t, form, ts, &s)

			_, err := verifyImage(t.Context(), i.ref(), keyless)
			refuses(t, err, want)

			i.storeByKey(t, form, content, key)

			_, err = verifyImage(t.Context(), i.ref(), publicKeyCheckOpts(verifier))
			refuses(t, err, want)
		})
	}
}

// storeByKey stores a signature of content by key, in form.
func (i *signedImage) storeByKey(
	t *testing.T, form string, content []byte, key *ecdsa.PrivateKey,
) {
	t.Helper()

	sig := signHash(t, key, content)

	if form == formLegacy {
		i.storeLegacy(t, content, map[string]string{
			signatureAnnotationKey: base64.StdEncoding.EncodeToString(sig),
		})

		return
	}

	digest := sha256.Sum256(content)
	i.storeBundle(t, form, encoded(t, digest[:], sig, &protobundle.VerificationMaterial{
		Content: &protobundle.VerificationMaterial_PublicKey{
			PublicKey: &protocommon.PublicKeyIdentifier{Hint: "test"},
		},
	}))
}

// A signature by a key is accepted in each form for that key, and refused for
// another and once what it signs is changed.
func TestVerifyImageByKey(t *testing.T) {
	key := newKey(t)

	verifier, err := signature.LoadVerifier(key.Public(), crypto.SHA256)
	noError(t, err)

	other, err := signature.LoadVerifier(newKey(t).Public(), crypto.SHA256)
	noError(t, err)

	const unverified = "could not verify message"

	for _, form := range []string{formLegacy, formReferrer, formTag} {
		t.Run(form, func(t *testing.T) {
			i := newImage(t)
			i.storeByKey(t, form, i.toSign(t, form), key)

			_, err := verifyImage(t.Context(), i.ref(), publicKeyCheckOpts(verifier))
			refuses(t, err, "")

			_, err = verifyImage(t.Context(), i.ref(), publicKeyCheckOpts(other))
			refuses(t, err, unverified)
		})
	}

	t.Run("a changed payload", func(t *testing.T) {
		i := newImage(t)
		sig := signHash(t, key, i.payload(0))
		i.storeLegacy(t, i.payload(1), map[string]string{
			signatureAnnotationKey: base64.StdEncoding.EncodeToString(sig),
		})

		_, err := verifyImage(t.Context(), i.ref(), publicKeyCheckOpts(verifier))
		refuses(t, err, unverified)
	})
}

// A legacy signature with no Rekor bundle, or with one that is not one, is no
// keyless signature.
func TestVerifyImageLegacyMaterial(t *testing.T) {
	ts := newTestSigstore(t)

	co, err := keylessCheckOpts(ts, testIssuer, testSubject, "")
	noError(t, err)

	for want, tamper := range map[string]func(t *testing.T, s *signed, of map[string]string){
		"missing signature annotation": func(_ *testing.T, _ *signed, of map[string]string) {
			delete(of, signatureAnnotationKey)
		},
		"missing certificate annotation": func(_ *testing.T, _ *signed, of map[string]string) {
			delete(of, certificateAnnotationKey)
		},
		"no certificate in certificate annotation": func(_ *testing.T, _ *signed, of map[string]string) {
			of[certificateAnnotationKey] = ""
		},
		"missing Rekor bundle annotation": func(_ *testing.T, _ *signed, of map[string]string) {
			delete(of, bundleAnnotationKey)
		},
		"failed to parse Rekor bundle annotation": func(_ *testing.T, _ *signed, of map[string]string) {
			of[bundleAnnotationKey] = "{"
		},
		"failed to convert Rekor bundle": func(t *testing.T, s *signed, of map[string]string) {
			t.Helper()

			s.entry.Body = base64.StdEncoding.EncodeToString(
				[]byte(`{"kind":"hashedrekord","apiVersion":"0.0.1","spec":{}}`))
			ts.promise(t, s)
			of[bundleAnnotationKey] = s.legacy(t)[bundleAnnotationKey]
		},
	} {
		t.Run(want, func(t *testing.T) {
			i := newImage(t)
			s := ts.sign(t, i.payload(0), testSubject, testIssuer)
			annotations := s.legacy(t)
			tamper(t, &s, annotations)
			i.storeLegacy(t, s.content, annotations)

			_, err := verifyImage(t.Context(), i.ref(), co)
			refuses(t, err, want)
		})
	}
}

// What Talos does not read is not read here either: a referrer of another type
// than the one it asks for, a manifest longer than it reads, and an index where a
// bundle's manifest belongs.
func TestVerifyImageAsTalosReads(t *testing.T) {
	key := newKey(t)

	verifier, err := signature.LoadVerifier(key.Public(), crypto.SHA256)
	noError(t, err)

	co := publicKeyCheckOpts(verifier)

	t.Run("a referrer of another type", func(t *testing.T) {
		i := newImage(t)
		i.storeByKey(t, formTag, i.toSign(t, formTag), key)

		stored, err := remote.Image(i.tag(""))
		noError(t, err)
		noError(t, remote.Delete(i.tag("")))
		noError(t, i.refer("other", mutate.ConfigMediaType(stored,
			sigstoreBundleMediaTypePrefix+".v0.4+json")))

		_, err = verifyImage(t.Context(), i.ref(), co)
		refuses(t, err, "legacy signature tag not found")
	})

	long := map[string]string{"padding": strings.Repeat("x", maxManifestSize)}

	const tooLong = "more than 131072"

	t.Run("a long manifest", func(t *testing.T) {
		i := newImage(t)
		content := i.payload(0)
		annotations := maps.Clone(long)
		annotations[signatureAnnotationKey] = base64.StdEncoding.EncodeToString(
			signHash(t, key, content))
		i.storeLegacy(t, content, annotations)

		_, err := verifyImage(t.Context(), i.ref(), co)
		refuses(t, err, tooLong)
	})

	indexed := func(t *testing.T, bundle ggcrv1.Image) ggcrv1.ImageIndex {
		t.Helper()

		return mutate.AppendManifests(mutate.IndexMediaType(empty.Index, types.OCIImageIndex),
			mutate.IndexAddendum{Add: bundle})
	}

	t.Run("a long index", func(t *testing.T) {
		i := newImage(t)
		i.storeByKey(t, formTag, i.toSign(t, formTag), key)

		bundle, err := remote.Image(i.tag(""))
		noError(t, err)
		noError(t, remote.WriteIndex(i.tag(""), indexed(t, bundle)))

		_, err = verifyImage(t.Context(), i.ref(), co)
		refuses(t, err, "")

		padded, ok := mutate.Annotations(indexed(t, bundle), long).(ggcrv1.ImageIndex)
		if !ok {
			t.Fatal("no index")
		}

		noError(t, remote.WriteIndex(i.tag(""), padded))

		_, err = verifyImage(t.Context(), i.ref(), co)
		refuses(t, err, tooLong)
	})

	t.Run("an index of legacy signatures", func(t *testing.T) {
		i := newImage(t)
		noError(t, remote.WriteIndex(i.tag(".sig"), indexed(t, newBundle(t, "bundle"))))

		_, err := verifyImage(t.Context(), i.ref(), co)
		refuses(t, err, "unexpected media type for .sig manifest")
	})

	t.Run("an old bundle", func(t *testing.T) {
		i := newImage(t)
		digest := sha256.Sum256(i.toSign(t, formTag))
		contents := encoded(t, digest[:], signHash(t, key, i.toSign(t, formTag)),
			&protobundle.VerificationMaterial{Content: &protobundle.VerificationMaterial_PublicKey{
				PublicKey: &protocommon.PublicKeyIdentifier{Hint: "test"},
			}})
		i.storeBundle(t, formTag, strings.Replace(contents, bundleType,
			sigstoreBundleMediaTypePrefix+"+json;version=0.2", 1))

		_, err := verifyImage(t.Context(), i.ref(), co)
		refuses(t, err, "bundle version too old")
	})

	// A list containerd refuses names no bundle, so what is wrong is told beside
	// the signature that is not there.
	for want, list := range map[string]string{
		"failed to decode referrers":  `{"manifests":[]} {}`,
		"the list of referrers has 4": `{"manifests":[]}` + strings.Repeat(" ", maxReferrersSize),
	} {
		t.Run(want, func(t *testing.T) {
			i := newImage(t)
			i.referrers = list

			_, err := verifyImage(t.Context(), i.ref(), co)
			refuses(t, err, want)
		})
	}

	t.Run("an index for a manifest", func(t *testing.T) {
		i := newImage(t)
		noError(t, remote.WriteIndex(i.repo.Tag("index"), indexed(t, newBundle(t, "bundle"))))

		desc, err := remote.Head(i.repo.Tag("index"))
		noError(t, err)

		_, err = fetchBundleFromReferrer(i.repo, *desc, nil)
		if err == nil || !strings.Contains(err.Error(), "expected exactly one layer") {
			t.Errorf("fetchBundleFromReferrer(an index) = %v; want it read as a manifest", err)
		}
	})
}

// A rule that names no issuer, or no subject, holds an image to nobody, so it
// verifies nothing.
func TestKeylessCheckOptsNeedsAnIdentity(t *testing.T) {
	ts := newTestSigstore(t)
	for _, r := range [][3]string{{"", testSubject, ""}, {testIssuer, "", ""}, {testIssuer, "", "("}} {
		if _, err := keylessCheckOpts(ts, r[0], r[1], r[2]); err == nil {
			t.Errorf("keylessCheckOpts(%q) succeeded", r)
		}
	}

	if _, err := keylessCheckOpts(nil, testIssuer, testSubject, ""); err == nil {
		t.Error("keylessCheckOpts without trusted material succeeded")
	}
}

// mix is a signed entity of two entries, one of each version of Rekor.
type mix struct{ legacySignature }

// Only when no entry has a time of its own is a signed timestamp asked for.
func TestHasOnlyRekorV2Entries(t *testing.T) {
	ts := newTestSigstore(t)
	s := ts.sign(t, []byte("content"), testSubject, testIssuer)

	entry := func(at int64) *tlog.Entry {
		var b rekorBundle

		noError(t, json.Unmarshal([]byte(s.legacy(t)[bundleAnnotationKey]), &b))
		b.Payload.IntegratedTime = at

		e, err := b.tlogEntry()
		noError(t, err)

		return e
	}

	v1, v2 := entry(1), entry(0)
	for _, tc := range []struct {
		entries []*tlog.Entry
		want    bool
	}{
		{nil, false},
		{[]*tlog.Entry{v1}, false},
		{[]*tlog.Entry{v2}, true},
		{[]*tlog.Entry{v2, v1}, false},
	} {
		got, err := hasOnlyRekorV2Entries(&mix{legacySignature{tlogEntries: tc.entries}})
		if err != nil || got != tc.want {
			t.Errorf("hasOnlyRekorV2Entries(%d entries) = %v, %v; want %v",
				len(tc.entries), got, err, tc.want)
		}
	}
}
