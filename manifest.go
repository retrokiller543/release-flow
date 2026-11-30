package main

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// A TOML table or array-of-tables header, such as [workspace.dependencies] or [[bin]].
var tableHeader = regexp.MustCompile(`^\s*\[\[?\s*([^\[\]]+?)\s*\]\]?\s*(#.*)?$`)

// The exact version requirement of a dependency, in either TOML string form: version = "=0.1.0"
// or version = '=0.1.0'.
var (
	exactPinDouble = regexp.MustCompile(`(\bversion\s*=\s*")=[^"]*(")`)
	exactPinSingle = regexp.MustCompile(`(\bversion\s*=\s*')=[^']*(')`)
)

// A path key, inline (`{ path = ...`) or on its own line in a dependency table.
var (
	inlinePath = regexp.MustCompile(`[{,]\s*path\s*=`)
	pathLine   = regexp.MustCompile(`^\s*path\s*=`)
)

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

// pinWorkspaceDeps rewrites every exact pin (version = "=x.y.z") of a path dependency in
// [workspace.dependencies] to =version, inline tables and [workspace.dependencies.<name>] tables
// alike, and returns the new text. release-plz set-version moves the workspace version but not
// these pins, which `cargo update` would then fail to resolve. Registry dependencies, versionless
// path dependencies and other tables are left alone.
func pinWorkspaceDeps(text, version string) (string, error) {
	if _, err := parseVersion(version); err != nil {
		return "", err
	}

	lines := strings.SplitAfter(text, "\n")
	replace := func(line string) string {
		line = exactPinDouble.ReplaceAllString(line, "${1}="+version+"${2}")
		return exactPinSingle.ReplaceAllString(line, "${1}="+version+"${2}")
	}

	// The header line of each table, so a [workspace.dependencies.<name>] table can be checked
	// for a path key anywhere in it before its version is pinned.
	type table struct {
		name       string
		start, end int
	}
	var tables []table
	for i, line := range lines {
		if m := tableHeader.FindStringSubmatch(line); m != nil {
			if len(tables) > 0 {
				tables[len(tables)-1].end = i
			}
			tables = append(tables, table{name: strings.TrimSpace(m[1]), start: i + 1})
		}
	}
	if len(tables) > 0 {
		tables[len(tables)-1].end = len(lines)
	}

	for _, t := range tables {
		body := lines[t.start:t.end]
		switch {
		case t.name == "workspace.dependencies":
			for i, line := range body {
				if inlinePath.MatchString(line) {
					body[i] = replace(line)
				}
			}
		case strings.HasPrefix(t.name, "workspace.dependencies."):
			if slices.ContainsFunc(body, pathLine.MatchString) {
				for i, line := range body {
					body[i] = replace(line)
				}
			}
		}
	}

	pinned := strings.Join(lines, "")
	if err := checkPins(pinned, version); err != nil {
		return "", err
	}

	return pinned, nil
}

// checkPins fails if any path dependency in [workspace.dependencies] still has an exact version
// requirement other than =version, in whatever form the text rewrite missed.
func checkPins(text, version string) error {
	var manifest struct {
		Workspace struct {
			Dependencies map[string]any `toml:"dependencies"`
		} `toml:"workspace"`
	}
	if _, err := toml.Decode(text, &manifest); err != nil {
		return err
	}

	var stale []string
	for name, dep := range manifest.Workspace.Dependencies {
		table, ok := dep.(map[string]any)
		if !ok {
			continue
		}
		_, hasPath := table["path"]
		req, _ := table["version"].(string)
		if hasPath && strings.HasPrefix(req, "=") && req != "="+version {
			stale = append(stale, fmt.Sprintf("%s (%s)", name, req))
		}
	}
	if len(stale) > 0 {
		slices.Sort(stale)
		return fmt.Errorf("could not pin these path dependencies to =%s: %s", version, strings.Join(stale, ", "))
	}

	return nil
}

// pinFile applies pinWorkspaceDeps to a Cargo.toml. A manifest without such pins, such as a
// single crate's, is left as it is.
func pinFile(path, version string) error {
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	pinned, err := pinWorkspaceDeps(string(text), version)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if pinned == string(text) {
		return nil
	}

	return os.WriteFile(path, []byte(pinned), 0o644)
}
