package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// A TOML table or array-of-tables header, such as [workspace.dependencies] or [[bin]], with an
// optional comment; the lines it is matched against keep their line ending.
var tableHeader = regexp.MustCompile(`^\s*\[\[?\s*([^\[\]]+?)\s*\]\]?\s*(#.*)?\s*$`)

// packageVersion reads package.version from a Cargo.toml, or workspace.package.version from a
// workspace root without a package.
func packageVersion(path string) (string, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	return versionOfText(string(text), path)
}

// versionOfText is packageVersion for the text of a manifest called name.
func versionOfText(text, name string) (string, error) {
	path := name
	type pkg struct {
		Version any `toml:"version"`
	}
	var manifest struct {
		Package   pkg `toml:"package"`
		Workspace struct {
			Package pkg `toml:"package"`
		} `toml:"workspace"`
	}
	if _, err := toml.Decode(text, &manifest); err != nil {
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

// manifestFile is the part of a Cargo.toml the flow reads. Fields that can be a table (such as
// `version.workspace = true`) are kept as any.
type manifestFile struct {
	Package *struct {
		Name    any `toml:"name"`
		Version any `toml:"version"`
		Publish any `toml:"publish"`
	} `toml:"package"`
	Workspace *struct {
		Members []string `toml:"members"`
		Exclude []string `toml:"exclude"`
		Package struct {
			Version any `toml:"version"`
		} `toml:"package"`
	} `toml:"workspace"`
}

func readManifest(path string) (manifestFile, error) {
	var m manifestFile
	if _, err := toml.DecodeFile(path, &m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}

	return m, nil
}

// workspaceRoot returns the manifest of the workspace the Cargo.toml at path belongs to: path
// itself when it has a [workspace] table, else the nearest Cargo.toml above it that has one, else
// path (a single crate). The result is relative to the working directory when path is and lies
// below it.
func workspaceRoot(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, "Cargo.toml")
		if _, err := os.Stat(candidate); err == nil {
			m, err := readManifest(candidate)
			if err != nil {
				return "", err
			}

			if m.Workspace != nil {
				return relativeTo(path, candidate), nil
			}
		}

		if dir == filepath.Dir(dir) {
			return path, nil
		}
	}
}

// relativeTo gives target relative to the working directory when original is relative and target
// lies below it, else target as is.
func relativeTo(original, target string) string {
	if filepath.IsAbs(original) {
		return target
	}
	wd, err := os.Getwd()
	if err != nil {
		return target
	}

	rel, err := filepath.Rel(wd, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return target
	}

	return rel
}

// member is one package of a workspace: its name, its directory (joined onto the root's
// directory), its Cargo.toml, its own version (or the workspace's when it inherits it, which
// Inherits records for version.workspace = true), and whether it is published (Publish is false
// for publish = false or publish = []).
type member struct {
	Name     string
	Dir      string
	Manifest string
	Version  string
	Inherits bool
	Publish  bool
}

// workspaceMembers lists the packages of the workspace the Cargo.toml at path belongs to: the root
// package, if the root has one, then the members its `members` globs match, minus `exclude`.
// Directories a glob matches without a Cargo.toml are skipped; a named member without one is an
// error.
func workspaceMembers(path string) ([]member, error) {
	root, err := workspaceRoot(path)
	if err != nil {
		return nil, err
	}
	rootManifest, err := readManifest(root)
	if err != nil {
		return nil, err
	}

	rootDir := filepath.Dir(root)
	var dirs []string
	if rootManifest.Package != nil {
		dirs = append(dirs, rootDir)
	}

	if ws := rootManifest.Workspace; ws != nil {
		excluded := map[string]bool{}
		for _, pattern := range ws.Exclude {
			matches, err := filepath.Glob(filepath.Join(rootDir, pattern))
			if err != nil {
				return nil, fmt.Errorf("%s: exclude %q: %w", root, pattern, err)
			}

			for _, m := range matches {
				excluded[m] = true
			}
		}

		for _, pattern := range ws.Members {
			matches := []string{filepath.Join(rootDir, pattern)}
			glob := strings.ContainsAny(pattern, "*?[")
			if glob {
				if matches, err = filepath.Glob(matches[0]); err != nil {
					return nil, fmt.Errorf("%s: member %q: %w", root, pattern, err)
				}
				sort.Strings(matches)
			}

			for _, dir := range matches {
				if excluded[dir] || slices.Contains(dirs, dir) {
					continue
				}

				if _, err := os.Stat(filepath.Join(dir, "Cargo.toml")); err != nil {
					if glob {
						continue
					}
					return nil, fmt.Errorf("%s: member %q has no Cargo.toml", root, pattern)
				}

				dirs = append(dirs, dir)
			}
		}
	}

	var members []member
	for _, dir := range dirs {
		if err := checkInside(rootDir, dir); err != nil {
			return nil, fmt.Errorf("%s: %w", root, err)
		}

		m, err := loadMember(dir, rootManifest)
		if err != nil {
			return nil, err
		}

		members = append(members, m)
	}

	return members, nil
}

// loadMember reads the crate in dir. A crate without a version is 0.0.0 and unpublishable, as in
// cargo.
func loadMember(dir string, root manifestFile) (member, error) {
	manifest := filepath.Join(dir, "Cargo.toml")
	m, err := readManifest(manifest)
	if err != nil {
		return member{}, err
	}

	if m.Package == nil {
		return member{}, fmt.Errorf("%s has no [package]", manifest)
	}

	name, ok := m.Package.Name.(string)
	if !ok || name == "" {
		return member{}, fmt.Errorf("%s has no package.name", manifest)
	}

	if !packageName.MatchString(name) {
		return member{}, fmt.Errorf("%s: package.name %q is not a Cargo package name", manifest, name)
	}

	out := member{Name: name, Dir: dir, Manifest: manifest, Publish: true}
	switch v := m.Package.Version.(type) {
	case string:
		out.Version = v
	case map[string]any:
		if v["workspace"] != true {
			return member{}, fmt.Errorf("%s: package.version must be a string or `workspace = true`", manifest)
		}

		out.Inherits = true
		if root.Workspace != nil {
			out.Version, _ = root.Workspace.Package.Version.(string)
		}

		if out.Version == "" {
			return member{}, fmt.Errorf("%s inherits its version but the workspace has no workspace.package.version", manifest)
		}
	case nil:
		out.Version, out.Publish = "0.0.0", false
	default:
		return member{}, fmt.Errorf("%s: package.version must be a string", manifest)
	}

	switch p := m.Package.Publish.(type) {
	case bool:
		out.Publish = out.Publish && p
	case []any:
		out.Publish = out.Publish && len(p) > 0
	}

	return out, nil
}

// findMember returns the workspace package called name. An unknown name is an error that lists the
// valid ones.
func findMember(path, name string) (member, error) {
	members, err := workspaceMembers(path)
	if err != nil {
		return member{}, err
	}

	var names []string
	for _, m := range members {
		if m.Name == name {
			return m, nil
		}
		names = append(names, m.Name)
	}

	return member{}, fmt.Errorf("no package %q in the workspace of %s; packages: %s", name, path, strings.Join(names, ", "))
}

// memberField prints one property of a member for the actions.
func memberField(m member, field string) (string, error) {
	switch field {
	case "manifest":
		return m.Manifest, nil
	case "dir":
		return m.Dir, nil
	case "changelog":
		return filepath.Join(m.Dir, "CHANGELOG.md"), nil
	case "version":
		return m.Version, nil
	case "publish":
		return strconv.FormatBool(m.Publish), nil
	case "inherits":
		return strconv.FormatBool(m.Inherits), nil
	}

	return "", fmt.Errorf("unknown package field %q; use manifest, dir, changelog, version, publish or inherits", field)
}

// checkInside fails unless dir, with its symlinks resolved, lies in root (or is root), and its path
// has no line break, which would end a line of a step's outputs early.
func checkInside(root, dir string) error {
	if strings.ContainsAny(dir, "\r\n") {
		return fmt.Errorf("member path %q has a line break", dir)
	}

	realRoot, err := realAbs(root)
	if err != nil {
		return err
	}

	realDir, err := realAbs(dir)
	if err != nil {
		return err
	}

	if rel, err := filepath.Rel(realRoot, realDir); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("member %s lies outside the workspace (at %s)", dir, realDir)
	}

	return nil
}

// realAbs is the absolute path of path with every symlink resolved.
func realAbs(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	return filepath.EvalSymlinks(abs)
}

// isVirtual reports whether the Cargo.toml at path is a workspace root without a [package]: a
// virtual workspace.
func isVirtual(path string) (bool, error) {
	m, err := readManifest(path)
	if err != nil {
		return false, err
	}

	return m.Workspace != nil && m.Package == nil, nil
}

// versionAt prints the package version of the manifest at commit, or 0.0.0 when the commit has no
// such file (a crate added since). A commit that does not exist is an error.
func versionAt(commit, manifest string) (string, error) {
	if out, err := exec.Command("git", "rev-parse", "--verify", "--quiet", commit+"^{commit}").CombinedOutput(); err != nil {
		return "", fmt.Errorf("%q is not a commit: %s", commit, strings.TrimSpace(string(out)))
	}

	spec := commit + ":" + manifest
	if !strings.HasPrefix(manifest, "./") && !filepath.IsAbs(manifest) {
		spec = commit + ":./" + manifest
	}

	if err := exec.Command("git", "cat-file", "-e", spec).Run(); err != nil {
		return "0.0.0", nil
	}

	out, err := exec.Command("git", "show", spec).Output()
	if err != nil {
		return "", fmt.Errorf("git show %s: %w", spec, err)
	}

	return versionOfText(string(out), spec)
}
