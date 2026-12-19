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
// such file (a crate added since). A commit that does not exist is an error.
func versionAt(commit, manifest string) (string, error) {
	if err := checkCommit(commit); err != nil {
		return "", err
	}

	if !manifestExistsAt(commit, manifest) {
		return "0.0.0", nil
	}

	text, err := showManifest(commit, manifest)
	if err != nil {
		return "", err
	}

	return versionOfText(text, manifestSpec(commit, manifest))
}

// memberVersionAt is the package version of the member manifest at commit, or the version of
// workspace.package of the root manifest at commit when the member then inherited it. It is empty
// when the commit has neither.
func memberVersionAt(commit, manifest, root string) (string, error) {
	text, err := showManifest(commit, manifest)
	if err != nil {
		return "", err
	}

	member, err := decodeManifest(text, manifestSpec(commit, manifest))
	if err != nil {
		return "", err
	}

	if member.Package == nil {
		return "", nil
	}

	switch v := member.Package.Version.(type) {
	case string:
		return v, nil
	case map[string]any:
		if v["workspace"] != true || !manifestExistsAt(commit, root) {
			return "", nil
		}

		rootText, err := showManifest(commit, root)
		if err != nil {
			return "", err
		}

		parent, err := decodeManifest(rootText, manifestSpec(commit, root))
		if err != nil || parent.Workspace == nil {
			return "", err
		}
		version, _ := parent.Workspace.Package.Version.(string)

		return version, nil
	}

	return "", nil
}
