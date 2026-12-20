package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runOnChangelog writes text to CHANGELOG.md in a new working directory, runs the command cmd
// on it with args after the file's path, and returns the file's text.
func runOnChangelog(t *testing.T, text, cmd string, args ...string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	path := filepath.Join(dir, "CHANGELOG.md")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run(append([]string{cmd, path}, args...)); err != nil {
		t.Fatal(err)
	}

	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}

func TestRunFoldsTheFileInPlace(t *testing.T) {
	out := runOnChangelog(t, head+"## [0.2.0] - 2026-12-03\n\n### Fixed\n\n- last fix\n\n"+rc1+old, "fold-changelog", "0.2.0")

	if !strings.Contains(out, "Includes the changes of 0.2.0-rc.1.") {
		t.Errorf("not folded:\n%s", out)
	}
}

func TestRunReleaseChangelog(t *testing.T) {
	out := runOnChangelog(t, "# Changelog\n\n## [Unreleased]\n\n- x\n", "release-changelog", "0.1.0", "2026-12-19")

	if out != "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\n- x\n" {
		t.Errorf("got %q", out)
	}
}

func TestRunGraduateChangelogPromote(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	in := "# Changelog\n\n## [Unreleased]\n\n- late entry\n\n" + rc1
	for _, tc := range []struct {
		args    []string
		entries string // what the stable section starts with
	}{
		{[]string{"graduate-changelog"}, "## [0.2.0] - 2026-12-05\n\nIncludes"},
		{[]string{"graduate-changelog", "--promote"}, "## [0.2.0] - 2026-12-05\n\n- late entry\n\nIncludes"},
	} {
		path := filepath.Join(dir, "CHANGELOG.md")
		if err := os.WriteFile(path, []byte(in), 0o644); err != nil {
			t.Fatal(err)
		}

		if err := run(append(tc.args, path, "0.2.0", "2026-12-05")); err != nil {
			t.Fatal(err)
		}

		out, _ := os.ReadFile(path)
		if !strings.Contains(string(out), tc.entries) {
			t.Errorf("%q: want %q in\n%s", tc.args, tc.entries, out)
		}
	}
}
