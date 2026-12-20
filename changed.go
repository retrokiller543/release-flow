package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// changedMatrix is the publish matrix: the packages a push released, dependencies first.
type changedMatrix struct {
	Include []changedEntry `json:"include"`
}

// changedEntry is one package of the publish matrix.
type changedEntry struct {
	Package string `json:"package"`
}

// changedPackages lists the packages of the workspace of path whose own version differs from the
// one at commit before, as a publish matrix. Packages at 0.0.0 now and unpublishable ones are
// skipped, and so are crates that did not exist at before: those start at 0.0.0, and one added at
// another version produces a warning on warn instead. A version that was the workspace's at before
// (version.workspace = true) is compared as such, and a crate with no version to compare with
// warns. A publishable member that inherits the workspace version now is an error, because such
// workspaces release in lockstep. A manifest outside the working directory is an error too, as git
// reads the manifests at before relative to it.
func changedPackages(path, before string, warn func(string)) (changedMatrix, error) {
	if err := checkCommit(before); err != nil {
		return changedMatrix{}, err
	}

	members, err := workspaceMembers(path)
	if err != nil {
		return changedMatrix{}, err
	}

	root, err := workspaceRoot(path)
	if err != nil {
		return changedMatrix{}, err
	}

	var changed []member
	for _, m := range members {
		if filepath.IsAbs(m.Manifest) || strings.HasPrefix(m.Manifest, "..") {
			return changedMatrix{}, fmt.Errorf("%s's manifest %s is not below the working directory; give manifest as a path relative to the repository root", m.Name, m.Manifest)
		}

		if !m.Publish || m.Version == "0.0.0" {
			continue
		}

		if m.Inherits {
			return changedMatrix{}, fmt.Errorf("%s inherits version.workspace = true; workspaces that release in lockstep publish without a package", m.Manifest)
		}

		if !manifestExistsAt(before, m.Manifest) {
			warn(fmt.Sprintf("%s (%s) was added at version %s; start new crates at 0.0.0, so it is not published", m.Name, m.Manifest, m.Version))
			continue
		}

		old, err := memberVersionAt(before, m.Manifest, root)
		if err != nil {
			return changedMatrix{}, err
		}

		if old == "" {
			warn(fmt.Sprintf("%s (%s) had no version at %s to compare with; not published", m.Name, m.Manifest, before))
			continue
		}

		if old != m.Version {
			changed = append(changed, m)
		}
	}

	ordered, err := dependenciesFirst(changed, members)
	if err != nil {
		return changedMatrix{}, err
	}

	matrix := changedMatrix{Include: []changedEntry{}}
	for _, m := range ordered {
		matrix.Include = append(matrix.Include, changedEntry{Package: m.Name})
	}

	return matrix, nil
}

// dependenciesFirst orders chosen so that a package comes after the chosen packages it depends on
// through normal, build or target dependencies (not dev dependencies), connected by path. Ties go
// by name. A dependency cycle among the chosen packages is an error.
func dependenciesFirst(chosen, all []member) ([]member, error) {
	byDir := map[string]string{}
	for _, m := range all {
		byDir[filepath.Clean(m.Dir)] = m.Name
	}

	picked := map[string]member{}
	for _, m := range chosen {
		picked[m.Name] = m
	}

	needs := map[string][]string{}
	for _, m := range chosen {
		deps, err := pathDependencies(m)
		if err != nil {
			return nil, err
		}

		for _, dir := range deps {
			if name, ok := byDir[dir]; ok && name != m.Name {
				if _, ok := picked[name]; ok {
					needs[m.Name] = append(needs[m.Name], name)
				}
			}
		}
	}

	out := make([]member, 0, len(chosen))
	done := map[string]bool{}
	for len(out) < len(chosen) {
		var ready []string
		for name := range picked {
			if done[name] {
				continue
			}

			ok := true
			for _, dep := range needs[name] {
				ok = ok && done[dep]
			}

			if ok {
				ready = append(ready, name)
			}
		}

		if len(ready) == 0 {
			return nil, fmt.Errorf("the changed packages depend on each other in a cycle")
		}

		sort.Strings(ready)
		out = append(out, picked[ready[0]])
		done[ready[0]] = true
	}

	return out, nil
}

// dependencyTables are the tables of a manifest whose entries must be published first.
type dependencyTables struct {
	Dependencies      map[string]any `toml:"dependencies"`
	BuildDependencies map[string]any `toml:"build-dependencies"`
	Target            map[string]struct {
		Dependencies      map[string]any `toml:"dependencies"`
		BuildDependencies map[string]any `toml:"build-dependencies"`
	} `toml:"target"`
}

// pathDependencies returns the cleaned directories of the path dependencies of m, resolving
// `workspace = true` entries through the workspace's [workspace.dependencies].
func pathDependencies(m member) ([]string, error) {
	var own dependencyTables
	var dirs []string
	var shared map[string]any
	var sharedDir string
	if _, err := toml.DecodeFile(m.Manifest, &own); err != nil {
		return nil, fmt.Errorf("%s: %w", m.Manifest, err)
	}

	tables := []map[string]any{own.Dependencies, own.BuildDependencies}
	for _, t := range own.Target {
		tables = append(tables, t.Dependencies, t.BuildDependencies)
	}

	for _, table := range tables {
		for name, entry := range table {
			spec, ok := entry.(map[string]any)
			if !ok {
				continue
			}

			base := m.Dir
			if spec["workspace"] == true {
				if shared == nil {
					var err error
					if shared, sharedDir, err = workspaceDependencies(m.Manifest); err != nil {
						return nil, err
					}
				}

				if spec, ok = shared[name].(map[string]any); !ok {
					continue
				}

				base = sharedDir
			}

			if p, ok := spec["path"].(string); ok {
				dirs = append(dirs, filepath.Clean(filepath.Join(base, p)))
			}
		}
	}

	return dirs, nil
}

// workspaceDependencies reads [workspace.dependencies] of the workspace of manifest and the
// directory its paths are relative to.
func workspaceDependencies(manifest string) (map[string]any, string, error) {
	root, err := workspaceRoot(manifest)
	if err != nil {
		return nil, "", err
	}

	var ws struct {
		Workspace struct {
			Dependencies map[string]any `toml:"dependencies"`
		} `toml:"workspace"`
	}
	if _, err := toml.DecodeFile(root, &ws); err != nil {
		return nil, "", fmt.Errorf("%s: %w", root, err)
	}

	if ws.Workspace.Dependencies == nil {
		ws.Workspace.Dependencies = map[string]any{}
	}

	return ws.Workspace.Dependencies, filepath.Dir(root), nil
}

// printChanged writes the matrix as JSON to stdout and warnings to stderr.
func printChanged(path, before string) error {
	matrix, err := changedPackages(path, before, func(msg string) {
		fmt.Fprintln(os.Stderr, "::warning::"+msg)
	})
	if err != nil {
		return err
	}

	out, err := json.Marshal(matrix)
	if err != nil {
		return err
	}

	fmt.Println(string(out))

	return nil
}
