module github.com/khrisrichardson/khres/toolchains/kptdev/krm-functions-catalog/pkg

go 1.27.5

require (
	github.com/khrisrichardson/khres/toolchains/yaml/go-yaml/pkg v0.0.0-00010101000000-000000000000
	github.com/monochromegane/go-gitignore v0.0.0-20200626010858-205db1a8cc00
	go.yaml.in/yaml/v3 v3.0.6
)

// The workspace's own modules, which are not published: each builds from its
// source here.
replace github.com/khrisrichardson/khres/toolchains/yaml/go-yaml/pkg => ../../../yaml/go-yaml/pkg
