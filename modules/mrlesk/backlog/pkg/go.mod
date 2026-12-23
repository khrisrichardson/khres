module github.com/khrisrichardson/khres/modules/mrlesk/backlog/pkg

go 1.27

require (
	github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine v0.0.0-00010101000000-000000000000
	go.yaml.in/yaml/v3 v3.0.6
)

require github.com/moby/patternmatcher v0.6.1 // indirect

// The workspace's own modules, which are not published: each builds from its
// source here.
replace github.com/khrisrichardson/khres/modules/khrisrichardson/khres/engine => ../../../khrisrichardson/khres/engine
