module github.com/khrisrichardson/khres/modules/koalaman/shellcheck/pkg

go 1.26.0

require github.com/khrisrichardson/khres/modules/khrisrichardson/khres/suppression v0.0.0-00010101000000-000000000000

// The workspace's own modules, which are not published: each builds from its
// source here.
replace github.com/khrisrichardson/khres/modules/khrisrichardson/khres/suppression => ../../../khrisrichardson/khres/suppression
