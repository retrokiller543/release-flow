package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// resolveInputs gives the changelog and the tag prefix of a release as two lines. The given ones
// are kept, the prefix after checkRefPart. Without a package the rest are CHANGELOG.md and v. With
// the workspace package pkg the changelog is the CHANGELOG.md in its directory and the prefix the
// one the config at configPath names for it (see tagPrefix); the package is only looked up when
// one of them comes from it.
func resolveInputs(manifest, configPath, pkg, changelog, prefix string) (string, error) {
	if strings.ContainsAny(changelog, "\r\n") {
		return "", fmt.Errorf("the changelog output has a line break")
	}

	if prefix != "" {
		if err := checkRefPart("tag-prefix", prefix); err != nil {
			return "", err
		}
	}

	if pkg == "" {
		return orDefault(changelog, "CHANGELOG.md") + "\n" + orDefault(prefix, "v"), nil
	}

	if changelog == "" {
		m, err := findMember(manifest, pkg)
		if err != nil {
			return "", err
		}

		changelog = filepath.Join(m.Dir, "CHANGELOG.md")
	}

	if prefix == "" {
		var err error
		if prefix, err = configTagPrefix(configPath, pkg); err != nil {
			return "", err
		}
	}

	return changelog + "\n" + prefix, nil
}

// orDefault is s, or fallback when s is empty.
func orDefault(s, fallback string) string {
	if s == "" {
		return fallback
	}

	return s
}
