module github.com/khrisrichardson/khres/modules/khrisrichardson/khres/checks

go 1.27.0

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/golang/go/pkg => ../../../golang/go/pkg
	github.com/khrisrichardson/khres/modules/google/osv.dev/pkg => ../../../google/osv.dev/pkg
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine => ../engine
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome => ../outcome
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg => ../pkg
	github.com/khrisrichardson/khres/modules/kptdev/krm-functions-catalog/pkg => ../../../kptdev/krm-functions-catalog/pkg
	github.com/khrisrichardson/khres/modules/kubernetes-sigs/kustomize => ../../../kubernetes-sigs/kustomize
	github.com/khrisrichardson/khres/modules/yaml/go-yaml/pkg => ../../../yaml/go-yaml/pkg
)

require (
	github.com/go-git/go-git/v5 v5.19.5
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/pkg v0.0.0-00010101000000-000000000000
	github.com/owenrumney/go-sarif/v3 v3.3.2
)

require (
	dario.cat/mergo v1.0.0 // indirect
	github.com/Microsoft/go-winio v0.6.2 // indirect
	github.com/ProtonMail/go-crypto v1.1.6 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/cloudflare/circl v1.6.3 // indirect
	github.com/cyphar/filepath-securejoin v0.6.1 // indirect
	github.com/emirpasic/gods v1.18.1 // indirect
	github.com/go-git/gcfg v1.5.1-0.20230307220236-3a3c6141e376 // indirect
	github.com/go-git/go-billy/v5 v5.9.2 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/golang/groupcache v0.0.0-20241129210726-2c02b8208cf8 // indirect
	github.com/google/renameio/v2 v2.0.2 // indirect
	github.com/jbenet/go-context v0.0.0-20150711004518-d14ea06fba99 // indirect
	github.com/kevinburke/ssh_config v1.2.0 // indirect
	github.com/moby/patternmatcher v0.6.1 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/pjbgf/sha1cd v0.8.0 // indirect
	github.com/sergi/go-diff v1.3.2-0.20230802210424-5b0b94c5c0d3 // indirect
	github.com/skeema/knownhosts v1.3.1 // indirect
	github.com/vektah/gqlparser/v2 v2.5.67 // indirect
	github.com/xanzy/ssh-agent v0.3.3 // indirect
	github.com/xeipuuv/gojsonpointer v0.0.0-20180127040702-4e3ac2762d5f // indirect
	github.com/xeipuuv/gojsonreference v0.0.0-20180127040603-bd5ef7bd5415 // indirect
	github.com/xeipuuv/gojsonschema v1.2.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.60.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	gopkg.in/warnings.v0 v0.1.2 // indirect
)
