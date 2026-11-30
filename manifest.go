package main

import (
	"fmt"
	"os"
	"regexp"

	"github.com/BurntSushi/toml"
)

// A TOML table or array-of-tables header, such as [workspace.dependencies] or [[bin]].
var tableHeader = regexp.MustCompile(`^\s*\[\[?\s*([^\[\]]+?)\s*\]\]?\s*(#.*)?$`)

// packageVersion reads package.version from a Cargo.toml, or workspace.package.version from a
// workspace root without a package.
func packageVersion(path string) (string, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	type pkg struct {
		Version any `toml:"version"`
	}
	var manifest struct {
		Package   pkg `toml:"package"`
		Workspace struct {
			Package pkg `toml:"package"`
		} `toml:"workspace"`
	}
	if _, err := toml.Decode(string(text), &manifest); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	if v, ok := manifest.Package.Version.(string); ok && v != "" {
		return v, nil
	}
	if v, ok := manifest.Workspace.Package.Version.(string); ok && v != "" {
		return v, nil
	}

	return "", fmt.Errorf("%s has no package.version or workspace.package.version", path)
}
