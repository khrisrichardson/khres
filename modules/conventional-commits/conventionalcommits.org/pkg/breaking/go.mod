module github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg/breaking

go 1.27

require (
	dagger.io/dagger v1.0.0
	github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg v0.0.0-00010101000000-000000000000
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome v0.0.0-00010101000000-000000000000
	github.com/owenrumney/go-sarif/v3 v3.3.2
)

require (
	github.com/99designs/gqlgen v0.17.94 // indirect
	github.com/Khan/genqlient v0.8.1 // indirect
	github.com/adrg/xdg v0.5.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/dagger/querybuilder v0.0.0-20260402040506-574a5e81cb59 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/sosodev/duration v1.4.0 // indirect
	github.com/vektah/gqlparser/v2 v2.5.67 // indirect
	github.com/xeipuuv/gojsonpointer v0.0.0-20180127040702-4e3ac2762d5f // indirect
	github.com/xeipuuv/gojsonreference v0.0.0-20180127040603-bd5ef7bd5415 // indirect
	github.com/xeipuuv/gojsonschema v1.2.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.64.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260928230214-8a89bd6388cc // indirect
	google.golang.org/grpc v1.86.0 // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace (
	github.com/khrisrichardson/khres/modules/conventional-commits/conventionalcommits.org/pkg => ./..
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/outcome => ../../../../khrisrichardson/khres/outcome
)
