package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// checkCommit fails unless commit names a commit of the repository in the working directory.
func checkCommit(commit string) error {
	if out, err := exec.Command("git", "rev-parse", "--verify", "--quiet", commit+"^{commit}").CombinedOutput(); err != nil {
		return fmt.Errorf("%q is not a commit: %s", commit, strings.TrimSpace(string(out)))
	}

	return nil
}

// manifestSpec is the git object name of the manifest, a path relative to the working directory,
// at commit.
func manifestSpec(commit, manifest string) string {
	if !strings.HasPrefix(manifest, "./") && !filepath.IsAbs(manifest) {
		return commit + ":./" + manifest
	}

	return commit + ":" + manifest
}

// manifestExistsAt reports whether commit has the manifest. The commit must exist.
func manifestExistsAt(commit, manifest string) bool {
	return exec.Command("git", "cat-file", "-e", manifestSpec(commit, manifest)).Run() == nil
}

// showManifest returns the text of the manifest at commit, which must have it.
func showManifest(commit, manifest string) (string, error) {
	spec := manifestSpec(commit, manifest)
	out, err := exec.Command("git", "show", spec).Output()
	if err != nil {
		return "", fmt.Errorf("git show %s: %w", spec, err)
	}

	return string(out), nil
}

// versionAt prints the package version of the manifest at commit, or 0.0.0 when the commit has no
// such file (a crate added since). A member that inherits the workspace version gets the version
// of the workspace root at commit. A commit that does not exist is an error.
func versionAt(commit, manifest string) (string, error) {
	if err := checkCommit(commit); err != nil {
		return "", err
	}

	if !manifestExistsAt(commit, manifest) {
		return "0.0.0", nil
	}

	root, err := workspaceRoot(manifest)
	if err != nil {
		return "", err
	}

	version, err := memberVersionAt(commit, manifest, root)
	if err != nil {
		return "", err
	}

	if version == "" {
		return "", fmt.Errorf("%s has no package.version or workspace.package.version", manifestSpec(commit, manifest))
	}

	return version, nil
}

// memberVersionAt is the package version of the member manifest at commit, 0.0.0 when it then had
// none, or the version of workspace.package of the root manifest at commit when the member then
// inherited it. It is empty when the member inherited and the root has no version. A manifest
// without a package gives workspace.package.version.
func memberVersionAt(commit, manifest, root string) (string, error) {
	text, err := showManifest(commit, manifest)
	if err != nil {
		return "", err
	}

	spec := manifestSpec(commit, manifest)
	member, err := decodeManifest(text, spec)
	if err != nil {
		return "", err
	}

	if member.Package == nil {
		return versionOfText(text, spec)
	}

	switch v := member.Package.Version.(type) {
	case nil:
		return "0.0.0", nil
	case string:
		return v, nil
	case map[string]any:
		if v["workspace"] != true || !manifestExistsAt(commit, root) {
			return "", nil
		}

		return workspaceVersionAt(commit, root)
	}

	return "", nil
}

// workspaceVersionAt is workspace.package.version of the root manifest at commit, empty when it
// has none. A version that is not a string is an error.
func workspaceVersionAt(commit, root string) (string, error) {
	text, err := showManifest(commit, root)
	if err != nil {
		return "", err
	}

	spec := manifestSpec(commit, root)
	parent, err := decodeManifest(text, spec)
	if err != nil || parent.Workspace == nil {
		return "", err
	}

	switch v := parent.Workspace.Package.Version.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	}

	return "", fmt.Errorf("%s: workspace.package.version must be a string", spec)
}
