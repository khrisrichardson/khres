// Package tagged reads a format with a field named like a directory.
package tagged

// Config is a file format whose field is called modules.
type Config struct {
	Modules []string `toml:"modules"`
}
