// Package main is a Dagger module that runs Sidero Labs' Omni, which creates
// and manages Talos clusters, as a Dagger service.
//
// Omni runs with its etcd embedded, encrypted with a key made for the run, and
// serves its API over TLS with a certificate made for the run, so a run starts
// empty and depends on nothing outside it. It creates an initial service
// account with the Admin role, whose key omnictl authenticates with.
//
// Omni runs only once its End User License Agreement,
// https://siderolabs.com/eula/, is accepted with a name and an email, which
// the caller passes.
package main

// Copyright 2026 Khris Richardson
// SPDX-License-Identifier: Apache-2.0

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/siderolabs/go-api-signature/pkg/pgp"
	"go.yaml.in/yaml/v3"

	"dagger.io/dagger/core"

	"github.com/khrisrichardson/khres/toolchains/dagger/dagger/pkg/workspace"
	"github.com/khrisrichardson/khres/toolchains/siderolabs/omni/pkg/clustertemplate"

	"dagger/omni/internal/dagger"
	"dagger/omni/internal/dagger/clients/dex"
	"dagger/omni/internal/dagger/clients/omnictl"
	"dagger/omni/internal/dagger/clients/talemu"
)

// envFile pins Omni's image.
//
//go:embed env.yaml
var envFile []byte

const (
	// image is Omni's repository, and the setter that pins it.
	image = "ghcr.io/siderolabs/omni"
	// apiPort serves Omni's API and UI over TLS.
	apiPort = 8099
	// machineAPIPort serves SideroLink's machine API, which machines join.
	machineAPIPort = 8090
	// wireGuardPort is SideroLink's WireGuard endpoint, over UDP.
	wireGuardPort = 50180
	// eventSinkPort is where machines publish their events over SideroLink.
	// Its default is machineAPIPort, which the machine API holds on every
	// address, so it moves to the port Omni's own tests move it to.
	eventSinkPort = 8091
	// configFile is where the module writes Omni's configuration.
	configFile = "/etc/omni/config.yaml"
	// certFile and keyFile are the API's TLS certificate and key.
	certFile = "/etc/omni/tls.crt"
	keyFile  = "/etc/omni/tls.key"
	// etcdKeyFile is the PGP key Omni encrypts its embedded etcd with.
	etcdKeyFile = "/etc/omni/etcd.asc"
	// dataDir holds the embedded etcd and the SQLite store.
	dataDir = "/var/lib/omni"
	// accountDir is where Omni writes the initial service account's key, a
	// cache volume the service shares with whatever reads the key.
	accountDir = "/var/lib/omni-account"
	// trustFile is where omnictl finds the API's certificate, the one
	// certificate it trusts.
	trustFile = "/etc/ssl/certs/omni.crt"
	// talemuBin is where the cluster script finds talemu, on the PATH.
	talemuBin = "/usr/local/bin/talemu"
	// lifetime is how long what a run makes for Omni lasts: its certificate,
	// its etcd key and its service account.
	lifetime = 24 * time.Hour
	// oidcSecretBytes sizes the OIDC client's secret.
	oidcSecretBytes = 32
	// nameBytes is how many random bytes name an Omni's volumes and secrets.
	nameBytes = 16
	// endpoint is the key of an address Omni listens on, in its
	// configuration.
	endpoint = "endpoint"
	// account names the initial service account.
	account = "automation"
	// oidcClient is the client Omni is to Dex, its OpenID Connect provider.
	oidcClient = "omni"
)

// Omni runs Sidero Labs' Omni.
type Omni struct {
	// The name the service is bound under, which its certificate and the
	// URLs it advertises name.
	Host string
	// The name that accepts Omni's EULA.
	EulaName string
	// The email that accepts Omni's EULA.
	EulaEmail *dagger.Secret
	// The API's TLS certificate, PEM encoded, which a client trusts.
	Cert string
	// The certificate's private key.
	CertKey *dagger.Secret
	// The PGP key Omni encrypts its embedded etcd with, armored.
	EtcdKey *dagger.Secret
	// The secret Omni authenticates to Dex with.
	OIDCSecret *dagger.Secret
	// The name this Omni's cache volumes and secrets are named from: random,
	// so no other module can name its account volume, which holds the
	// service account's key.
	// +private
	Name string
	// The URL clients reach Omni's API at, https://<host>:8099.
	URL string
}

// New returns an Omni whose keys and certificate are made for it.
func New(
	// The name that accepts Omni's EULA, https://siderolabs.com/eula/.
	eulaName string,
	// The email that accepts Omni's EULA.
	eulaEmail *dagger.Secret,
	// The name the service is bound under.
	// +optional
	// +default="omni"
	host string,
) (*Omni, error) {
	cert, certKey, err := workspace.Certificate(host, lifetime, "omni-tls-key")
	if err != nil {
		return nil, err
	}

	etcdKey, err := newEtcdKey()
	if err != nil {
		return nil, err
	}

	oidcSecret, err := newOIDCSecret()
	if err != nil {
		return nil, err
	}

	name := make([]byte, nameBytes)
	if _, err := rand.Read(name); err != nil {
		return nil, fmt.Errorf("generate name: %w", err)
	}

	return &Omni{
		Host:       host,
		EulaName:   eulaName,
		EulaEmail:  eulaEmail,
		Cert:       cert,
		CertKey:    certKey,
		EtcdKey:    etcdKey,
		OIDCSecret: oidcSecret,
		Name:       "omni-" + hex.EncodeToString(name),
		URL:        fmt.Sprintf("https://%s:%d", host, apiPort),
	}, nil
}

// Service returns Omni serving its API on port 8099 over TLS, SideroLink's
// machine API on port 8090, and SideroLink's WireGuard endpoint on UDP port
// 50180. Bind it under Host.
//
// Omni starts only with a provider to sign its users in through, so Dex runs
// beside it, as Omni's own integration tests run it; nothing here signs in
// through it, as the initial service account is what clients use.
//
// Omni keeps its state in a cache volume named for it, so a service started
// again, as Dagger starts one for each client that binds it, is the same Omni,
// with the same service account. The volume is locked, so one instance runs at
// a time.
//
// SideroLink's WireGuard interface needs the network administration
// capability, so the service runs with the engine's root capabilities.
func (m *Omni) Service(ctx context.Context) (*dagger.Service, error) {
	ref, err := workspace.Pinned(envFile, image)
	if err != nil {
		return nil, err
	}

	email, err := m.EulaEmail.Plaintext(ctx)
	if err != nil {
		return nil, err
	}

	oidcSecret, err := m.OIDCSecret.Plaintext(ctx)
	if err != nil {
		return nil, err
	}

	provider := dex.New(oidcClient, m.OIDCSecret, m.URL+"/oidc/consume")

	dexHost, err := provider.Host(ctx)
	if err != nil {
		return nil, err
	}

	issuer, err := provider.URL(ctx)
	if err != nil {
		return nil, err
	}

	cfg, err := m.config(email, oidcSecret, issuer)
	if err != nil {
		return nil, err
	}

	dexService := provider.Service()

	return core.NewContainer().
		From(image+":"+ref).
		WithServiceBinding(dexHost, dexService).
		WithMountedSecret(configFile, core.SetSecret(m.Name+"-config", cfg)).
		WithNewFile(certFile, m.Cert).
		WithMountedSecret(keyFile, m.CertKey).
		WithMountedSecret(etcdKeyFile, m.EtcdKey).
		WithMountedCache(dataDir, core.NewCacheVolume(m.Name+"-data"),
			core.ContainerWithMountedCacheOpts{Sharing: core.CacheSharingModeLocked}).
		WithMountedCache(accountDir, core.NewCacheVolume(m.Name+"-account")).
		WithExposedPort(apiPort).
		WithExposedPort(machineAPIPort).
		WithExposedPort(wireGuardPort,
			dagger.ContainerWithExposedPortOpts{Protocol: dagger.NetworkProtocolUdp}).
		AsService(dagger.ContainerAsServiceOpts{
			Args:                     []string{"--config-path=" + configFile},
			UseEntrypoint:            true,
			InsecureRootCapabilities: true,
		}), nil
}

// signIn waits for Omni to write the initial service account's key to the
// account volume, exports it as OMNI_SERVICE_ACCOUNT_KEY, which omnictl reads,
// and runs its arguments. The key stays a file in the volume and a variable in
// the process: no exec prints it, so it reaches no log, trace or cached output.
// Omnictl's container runs omnictl through it, and Cluster its script.
const signIn = `key=` + accountDir + `/key
for i in $(seq 120); do [ -s "$key" ] && break; sleep 1; done
[ -s "$key" ] || { echo "Omni wrote no service account key in 120s" >&2; exit 1; }
OMNI_SERVICE_ACCOUNT_KEY=$(cat "$key")
export OMNI_SERVICE_ACCOUNT_KEY
exec "$@"`

// signedIn returns the command that runs args signed in, through signIn.
func signedIn(args ...string) []string {
	return append([]string{"sh", "-c", signIn, "sign-in"}, args...)
}

// Omnictl returns omnictl, built at the release Service runs, with this
// Omni bound under Host. It signs in as the initial service account, whose
// key it reads from the account volume it shares with Omni, and trusts the
// API's certificate alone. Source is mounted at /mnt as the working
// directory when given.
func (m *Omni) Omnictl(
	ctx context.Context,
	// A directory for omnictl to work in, such as one holding cluster
	// templates.
	// +optional
	source *dagger.Directory,
) (*dagger.Container, error) {
	service, err := m.Service(ctx)
	if err != nil {
		return nil, err
	}

	ctr := omnictl.New(omnictl.OmnictlOpts{Source: source}).Ctr()

	entrypoint, err := ctr.Entrypoint(ctx)
	if err != nil {
		return nil, err
	}

	return ctr.
		WithServiceBinding(m.Host, service).
		WithMountedCache(accountDir, core.NewCacheVolume(m.Name+"-account")).
		WithNewFile(trustFile, m.Cert).
		WithEnvVariable("SSL_CERT_FILE", trustFile).
		WithEnvVariable("OMNI_ENDPOINT", m.URL).
		WithEntrypoint(signedIn(entrypoint...)), nil
}

// Cluster creates the cluster an Omni cluster template describes, on machines
// talemu emulates, one for each machine the template names, at its Talos
// version, and waits until the cluster is ready. The emulated machines join
// with Omni's default join token. The template names machines that are not
// these, so a copy beside it, where its patches resolve, names theirs in its
// place, in order. It returns the cluster's status once it is ready.
func (m *Omni) Cluster(
	ctx context.Context,
	// The directory holding the template and the patches it names.
	source *dagger.Directory,
	// The template's path in source, such as cluster.yaml.
	template string,
	// How long to wait for the cluster to be ready, as omnictl takes it.
	// +optional
	// +default="15m"
	wait string,
) (string, error) {
	contents, err := source.File(template).Contents(ctx)
	if err != nil {
		return "", err
	}

	ids, talos, err := templateMachines(contents)
	if err != nil {
		return "", fmt.Errorf("%s: %w", template, err)
	}

	ctl, err := m.Omnictl(ctx, source)
	if err != nil {
		return "", err
	}
	// talemu runs beside the script rather than as a service: nothing binds
	// it, as its machines dial Omni. The script asks Omni for the kernel
	// args, which hold the join token, so the token stays in the script's
	// process. talemu's machines each set up a SideroLink WireGuard
	// interface, so the script runs with root capabilities.
	emulated := path.Join(path.Dir(template), ".emulated-"+path.Base(template))
	status, err := ctl.
		WithFile(talemuBin, talemu.New().Binary()).
		WithEnvVariable("TEMPLATE", template).
		WithEnvVariable("EMULATED", emulated).
		WithEnvVariable("TALOS_VERSION", talos).
		WithEnvVariable("WAIT", wait).
		// The script runs signed in, but not through the container's
		// entrypoint, which would run it as omnictl's arguments.
		WithExec(signedIn("sh", "-c", clusterScript(ids)),
			dagger.ContainerWithExecOpts{InsecureRootCapabilities: true}).
		Stdout(ctx)
	// On failure, the script's output says why: omnictl's error, or talemu's log.
	return status, workspace.Explain(err)
}

// clusterScript returns the script that starts talemu with a machine for each
// of ids, at the Talos version TALOS_VERSION names, joined with the kernel
// args Omni gives, waits for them to register, writes EMULATED, TEMPLATE with
// each of ids replaced by a registered machine's, in order, then syncs it and
// waits WAIT for its cluster to be ready. When talemu exits or its machines do
// not register, it prints talemu's log. Only ids, which templateMachines
// checks are UUIDs, are written into the script; every other value is an
// environment variable, quoted where it is used.
func clusterScript(ids []string) string {
	n := strconv.Itoa(len(ids))

	sed := make([]string, len(ids))
	for i, id := range ids {
		sed[i] = fmt.Sprintf(`-e "s/%s/$%d/g"`, id, i+1)
	}

	return strings.Join([]string{
		"kernel_args=$(omnictl jointoken kernel-args) || exit 1",
		"talemu --kernel-args=\"$kernel_args\" --machines=" + n +
			" --talos-version=\"$TALOS_VERSION\" > /tmp/talemu.log 2>&1 &",
		"talemu=$!",
		"fail() { echo \"$1\" >&2; tail -n 50 /tmp/talemu.log >&2; exit 1; }",
		"for i in $(seq 600); do",
		"  kill -0 $talemu 2>/dev/null || fail 'talemu exited'",
		"  ids=$(omnictl get machines -o jsonpath='{.metadata.id}' | sort)",
		"  [ \"$(echo \"$ids\" | grep -c .)\" -ge " + n + " ] && break",
		"  sleep 1",
		"done",
		"set -- $ids",
		"[ $# -eq " + n + " ] || fail \"$# machines registered, want " + n + "\"",
		"sed " + strings.Join(sed, " ") + ` "$TEMPLATE" > "$EMULATED"`,
		`omnictl cluster template sync -f "$EMULATED"`,
		`exec omnictl cluster template status -f "$EMULATED" --wait "$WAIT"`,
	}, "\n")
}

// machineID matches the machine IDs a template may name: UUIDs.
var machineID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// templateMachines returns the machines an Omni cluster template names, its
// control plane's first, and the Talos version of its cluster.
func templateMachines(contents string) (ids []string, talos string, err error) {
	t, err := clustertemplate.Parse(contents)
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

// config returns Omni's configuration, which holds the EULA's email and the
// OpenID Connect client's secret, so the service mounts it as a secret.
func (m *Omni) config(email, oidcSecret, issuer string) (string, error) {
	b, err := yaml.Marshal(map[string]any{
		"services": map[string]any{
			"api": map[string]any{
				endpoint:        fmt.Sprintf("0.0.0.0:%d", apiPort),
				"advertisedURL": m.URL,
				"certFile":      certFile,
				"keyFile":       keyFile,
			},
			"machineAPI": map[string]any{
				endpoint:        fmt.Sprintf("0.0.0.0:%d", machineAPIPort),
				"advertisedURL": fmt.Sprintf("grpc://%s:%d", m.Host, machineAPIPort),
			},
			"siderolink": map[string]any{
				"eventSinkPort": eventSinkPort,
				"wireGuard": map[string]any{
					endpoint:             fmt.Sprintf("0.0.0.0:%d", wireGuardPort),
					"advertisedEndpoint": fmt.Sprintf("%s:%d", m.Host, wireGuardPort),
				},
			},
		},
		"auth": map[string]any{
			"oidc": map[string]any{
				"enabled":              true,
				"clientID":             oidcClient,
				"clientSecret":         oidcSecret,
				"providerURL":          issuer,
				"scopes":               []string{"openid", "profile", "email"},
				"allowUnverifiedEmail": true,
			},
			"initialServiceAccount": map[string]any{
				"enabled":  true,
				"role":     "Admin",
				"name":     account,
				"keyPath":  accountDir + "/key",
				"lifetime": lifetime.String(),
			},
		},
		"eulaAccept": map[string]any{"name": m.EulaName, "email": email},
		"storage": map[string]any{
			"sqlite": map[string]any{"path": dataDir + "/omni.db"},
			"default": map[string]any{
				"kind": "etcd",
				"etcd": map[string]any{
					"embedded":         true,
					"embeddedDBPath":   dataDir + "/etcd/",
					"privateKeySource": "file://" + etcdKeyFile,
				},
			},
		},
	})
	if err != nil {
		return "", fmt.Errorf("marshal config: %w", err)
	}

	return string(b), nil
}

// newOIDCSecret returns a random secret for Omni's OpenID Connect client.
func newOIDCSecret() (*dagger.Secret, error) {
	b := make([]byte, oidcSecretBytes)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("generate OIDC client secret: %w", err)
	}

	return workspace.Secret("omni-oidc-secret", b, hex.EncodeToString(b)), nil
}

// newEtcdKey returns a new PGP key, armored, for Omni to encrypt its
// embedded etcd with, made as Omni's own tooling makes one.
func newEtcdKey() (*dagger.Secret, error) {
	key, err := pgp.GenerateKey("Omni", "etcd encryption", "omni@localhost", lifetime)
	if err != nil {
		return nil, fmt.Errorf("generate etcd key: %w", err)
	}

	armored, err := key.Armor()
	if err != nil {
		return nil, fmt.Errorf("armor etcd key: %w", err)
	}

	return core.SetSecret("omni-etcd-key-"+key.Fingerprint(), armored), nil
}
