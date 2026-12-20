package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPackageVersion(t *testing.T) {
	for _, tc := range []struct {
		name, manifest, want string
		fails                bool
	}{
		{"plain", "[package]\nname = \"x\"\nversion = \"0.1.0\"\n", "0.1.0", false},
		{"inline comment", "[package]\nversion = \"0.1.0-pre.1\" # pre\n", "0.1.0-pre.1", false},
		{"workspace root", "[workspace]\nmembers = [\"crates/*\"]\n\n[workspace.package]\nversion = \"0.1.0\"\n", "0.1.0", false},
		{"package over workspace", "[package]\nversion = \"0.3.0\"\n\n[workspace.package]\nversion = \"0.1.0\"\n", "0.3.0", false},
		{"inherited package version", "[package]\nversion.workspace = true\n\n[workspace.package]\nversion = \"0.1.0\"\n", "0.1.0", false},
		{"no version", "[workspace]\n", "", true},
		{"not toml", "[package\n", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "Cargo.toml")
			if err := os.WriteFile(path, []byte(tc.manifest), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := packageVersion(path)
			if tc.fails {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

// gitIn returns a function that runs git in dir as a fixed committer and returns its trimmed
// output, failing the test on an error.
func gitIn(t *testing.T, dir string) func(args ...string) string {
	return func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}

		return strings.TrimSpace(string(out))
	}
}

// writeTree writes files (path to content) under a new temporary directory and returns it.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func crate(name, version string) string {
	return "[package]\nname = \"" + name + "\"\n" + version + "\n"
}

// memberTree writes a workspace of members of every kind: globbed, listed, excluded, inheriting
// the version and unpublishable.
func memberTree(t *testing.T) string {
	t.Helper()

	return writeTree(t, map[string]string{
		"Cargo.toml":            "[workspace]\nmembers = [\"crates/*\", \"tools/cli\"]\nexclude = [\"crates/old\"]\n\n[workspace.package]\nversion = \"0.5.0\"\n",
		"crates/a/Cargo.toml":   crate("a", "version = \"0.1.0\""),
		"crates/b/Cargo.toml":   crate("b", "version.workspace = true"),
		"crates/c/Cargo.toml":   crate("c", "version = \"0.0.0\"\npublish = false"),
		"crates/d/Cargo.toml":   crate("d", "version = \"0.2.0\"\npublish = []"),
		"crates/old/Cargo.toml": crate("old", "version = \"0.1.0\""),
		"crates/notes/readme":   "not a crate",
		"tools/cli/Cargo.toml":  crate("cli", ""),
	})
}

func TestWorkspaceMembers(t *testing.T) {
	dir := memberTree(t)

	members, err := workspaceMembers(filepath.Join(dir, "Cargo.toml"))
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, m := range members {
		got = append(got, fmt.Sprintf("%s %s %t %t", m.Name, m.Version, m.Inherits, m.Publish))
	}
	want := []string{"a 0.1.0 false true", "b 0.5.0 true true", "c 0.0.0 false false", "d 0.2.0 false false", "cli 0.0.0 false false"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q; want %q", got, want)
	}
}

func TestWorkspaceMembersFromAMember(t *testing.T) {
	dir := memberTree(t)

	members, err := workspaceMembers(filepath.Join(dir, "Cargo.toml"))
	if err != nil {
		t.Fatal(err)
	}
	again, err := workspaceMembers(filepath.Join(dir, "crates/a/Cargo.toml"))
	if err != nil || len(again) != len(members) {
		t.Fatalf("from a member: %d members, %v; want %d", len(again), err, len(members))
	}
}

func TestWorkspaceMembersRootPackage(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"Cargo.toml":          crate("root", "version = \"1.0.0\"") + "\n[workspace]\nmembers = [\"sub\"]\n",
		"sub/Cargo.toml":      crate("sub", "version = \"0.3.0\""),
		"unlisted/Cargo.toml": crate("unlisted", "version = \"0.3.0\""),
	})

	members, err := workspaceMembers(filepath.Join(dir, "Cargo.toml"))
	if err != nil || len(members) != 2 || members[0].Name != "root" || members[1].Name != "sub" {
		t.Fatalf("got %+v, %v; want root then sub", members, err)
	}
}

func TestWorkspaceMembersSingleCrateAndErrors(t *testing.T) {
	single := writeTree(t, map[string]string{"Cargo.toml": crate("solo", "version = \"0.1.0\"")})
	members, err := workspaceMembers(filepath.Join(single, "Cargo.toml"))
	if err != nil || len(members) != 1 || members[0].Name != "solo" {
		t.Fatalf("got %+v, %v; want solo", members, err)
	}

	missing := writeTree(t, map[string]string{"Cargo.toml": "[workspace]\nmembers = [\"nope\"]\n"})
	if _, err := workspaceMembers(filepath.Join(missing, "Cargo.toml")); err == nil {
		t.Error("a named member without a Cargo.toml succeeded")
	}

	noWorkspaceVersion := writeTree(t, map[string]string{
		"Cargo.toml":   "[workspace]\nmembers = [\"a\"]\n",
		"a/Cargo.toml": crate("a", "version.workspace = true"),
	})
	if _, err := workspaceMembers(filepath.Join(noWorkspaceVersion, "Cargo.toml")); err == nil {
		t.Error("an inherited version without a workspace version succeeded")
	}
}

func TestFindMember(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"Cargo.toml":          "[workspace]\nmembers = [\"crates/*\"]\n",
		"crates/a/Cargo.toml": crate("alpha", "version = \"0.1.0\""),
		"crates/b/Cargo.toml": crate("beta", "version = \"0.2.0\""),
	})
	root := filepath.Join(dir, "Cargo.toml")

	m, err := findMember(root, "beta")
	if err != nil || m.Manifest != filepath.Join(dir, "crates/b/Cargo.toml") || m.Version != "0.2.0" {
		t.Fatalf("got %+v, %v", m, err)
	}

	_, err = findMember(root, "gamma")
	if err == nil || !strings.Contains(err.Error(), "alpha, beta") {
		t.Fatalf("got %v; want an error listing alpha, beta", err)
	}

	for field, want := range map[string]string{
		"changelog": filepath.Join(dir, "crates/b/CHANGELOG.md"),
		"dir":       filepath.Join(dir, "crates/b"),
		"version":   "0.2.0",
		"publish":   "true",
	} {
		if got, err := memberField(m, field); err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", field, got, err, want)
		}
	}
	if _, err := memberField(m, "bogus"); err == nil {
		t.Error("an unknown field succeeded")
	}
}

func TestVersionAt(t *testing.T) {
	dir := writeTree(t, map[string]string{"Cargo.toml": crate("a", "version = \"0.1.0\"")})
	git := gitIn(t, dir)
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "one")
	first := git("rev-parse", "HEAD")

	t.Chdir(dir)
	if got, err := versionAt(first, "Cargo.toml"); err != nil || got != "0.1.0" {
		t.Errorf("existing file: %q, %v; want 0.1.0", got, err)
	}
	if got, err := versionAt(first, "crates/new/Cargo.toml"); err != nil || got != "0.0.0" {
		t.Errorf("missing file: %q, %v; want 0.0.0", got, err)
	}
	if _, err := versionAt("deadbeefdeadbeef", "Cargo.toml"); err == nil {
		t.Error("a bad commit succeeded")
	}
	if err := run([]string{"version-at", first, "Cargo.toml"}); err != nil {
		t.Errorf("run version-at: %v", err)
	}
}

func TestMemberInherits(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"Cargo.toml":        crate("root", "version.workspace = true") + "\n[workspace]\nmembers = [\"own\", \"shared\"]\n\n[workspace.package]\nversion = \"1.0.0\"\n",
		"own/Cargo.toml":    crate("own", "version = \"0.3.0\""),
		"shared/Cargo.toml": crate("shared", "version.workspace = true"),
	})
	root := filepath.Join(dir, "Cargo.toml")

	for name, want := range map[string]string{"root": "true", "own": "false", "shared": "true"} {
		m, err := findMember(root, name)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := memberField(m, "inherits"); err != nil || got != want {
			t.Errorf("%s inherits = %q, %v; want %q", name, got, err, want)
		}
	}
}

func TestIsVirtual(t *testing.T) {
	for _, tc := range []struct {
		name, manifest string
		want           bool
	}{
		{"virtual", "[workspace]\nmembers = []\n", true},
		{"virtual with a version", "[workspace]\n[workspace.package]\nversion = \"1.0.0\"\n", true},
		{"root package", crate("r", "") + "\n[workspace]\n", false},
		{"single crate", crate("r", "version = \"0.1.0\""), false},
	} {
		dir := writeTree(t, map[string]string{"Cargo.toml": tc.manifest})
		if got, err := isVirtual(filepath.Join(dir, "Cargo.toml")); err != nil || got != tc.want {
			t.Errorf("%s: got %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}
	if _, err := isVirtual(filepath.Join(t.TempDir(), "Cargo.toml")); err == nil {
		t.Error("a missing manifest succeeded")
	}
}

func TestWorkspaceMembersRefusesOutsideAndBadNames(t *testing.T) {
	outside := writeTree(t, map[string]string{"x/Cargo.toml": crate("x", "version = \"0.1.0\"")})

	dotdot := writeTree(t, map[string]string{"ws/Cargo.toml": "[workspace]\nmembers = [\"../other\"]\n", "other/Cargo.toml": crate("o", "version = \"0.1.0\"")})
	if _, err := workspaceMembers(filepath.Join(dotdot, "ws/Cargo.toml")); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("a member above the root: got %v; want an error", err)
	}

	linked := writeTree(t, map[string]string{"Cargo.toml": "[workspace]\nmembers = [\"crates/*\"]\n"})
	if err := os.MkdirAll(filepath.Join(linked, "crates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "x"), filepath.Join(linked, "crates/x")); err != nil {
		t.Fatal(err)
	}
	if _, err := workspaceMembers(filepath.Join(linked, "Cargo.toml")); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("a symlinked member outside the root: got %v; want an error", err)
	}

	broken := writeTree(t, map[string]string{"Cargo.toml": "[workspace]\nmembers = [\"crates/*\"]\n", "crates/a\nb/Cargo.toml": crate("a", "version = \"0.1.0\"")})
	if _, err := workspaceMembers(filepath.Join(broken, "Cargo.toml")); err == nil || !strings.Contains(err.Error(), "line break") {
		t.Errorf("a member path with a line break: got %v; want an error", err)
	}

	badName := writeTree(t, map[string]string{"Cargo.toml": "[workspace]\nmembers = [\"a\"]\n", "a/Cargo.toml": crate(`a\n::error::x`, "version = \"0.1.0\"")})
	if _, err := workspaceMembers(filepath.Join(badName, "Cargo.toml")); err == nil || !strings.Contains(err.Error(), "not a Cargo package name") {
		t.Errorf("a bad package name: got %v; want an error", err)
	}
}

func TestTableHeaderWithComment(t *testing.T) {
	for _, line := range []string{"[workspace]\n", "[workspace] # c\n", "[[package]]\t# c\r\n", "  [ workspace ]  \n"} {
		if !tableHeader.MatchString(line) {
			t.Errorf("%q is not seen as a header", line)
		}
	}
	for _, line := range []string{"release = true # [x]\n", "name = \"[a]\"\n"} {
		if tableHeader.MatchString(line) {
			t.Errorf("%q is seen as a header", line)
		}
	}
}

func TestVersionAtMemberThatInheritedTheWorkspaceVersion(t *testing.T) {
	before, _ := repoAt(t, map[string]string{
		"Cargo.toml":          wsRoot + "\n[workspace.package]\nversion = \"0.1.0\"\n",
		"crates/a/Cargo.toml": crate("a", "version.workspace = true"),
	})

	if got, err := versionAt(before, "crates/a/Cargo.toml"); err != nil || got != "0.1.0" {
		t.Errorf("got %q, %v; want 0.1.0", got, err)
	}

	if err := run([]string{"version-at", before, "crates/a/Cargo.toml"}); err != nil {
		t.Errorf("run version-at: %v", err)
	}
}

func TestVersionAtWholeProjectWorkspaceRoot(t *testing.T) {
	before, _ := repoAt(t, map[string]string{"Cargo.toml": wsRoot + "\n[workspace.package]\nversion = \"0.3.0\"\n"})

	if got, err := versionAt(before, "Cargo.toml"); err != nil || got != "0.3.0" {
		t.Errorf("got %q, %v; want 0.3.0", got, err)
	}
}
