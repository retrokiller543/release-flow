package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	head = "# Changelog\n\n## [Unreleased]\n\n"
	rc2  = "## [0.2.0-rc.2](https://example.com/v0.2.0-rc.2) - 2026-12-02\n\n" +
		"### Fixed\n\n" +
		"- *(schema)* second fix ([#21](https://example.com/21))\n" +
		"- *(cli)* shared fix\n\n"
	rc1 = "## [0.2.0-rc.1](https://example.com/v0.2.0-rc.1) - 2026-12-01\n\n" +
		"### Added\n\n" +
		"- *(diff)* new feature ([#20](https://example.com/20))\n" +
		"  continued on a second line\n\n" +
		"### Fixed\n\n" +
		"- *(cli)* shared fix\n\n"
	old = "## [0.1.0](https://example.com/v0.1.0) - 2026-11-28\n\n### Added\n\n- older entry\n"
)

func TestFoldChangelog(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
	}{
		{
			name: "a graduation without new commits collects every rc",
			in:   head + "## [0.2.0] - 2026-12-03\n\n" + noChanges + "\n\n" + rc2 + rc1 + old,
			want: head + "## [0.2.0] - 2026-12-03\n\n" +
				"Includes the changes of 0.2.0-rc.1, 0.2.0-rc.2.\n\n" +
				"### Fixed\n\n" +
				"- *(schema)* second fix ([#21](https://example.com/21))\n" +
				"- *(cli)* shared fix\n\n" +
				"### Added\n\n" +
				"- *(diff)* new feature ([#20](https://example.com/20))\n" +
				"  continued on a second line\n\n" +
				rc2 + rc1 + old,
		},
		{
			name: "new commits come first and duplicates are dropped",
			in:   head + "## [0.2.0] - 2026-12-03\n\n### Fixed\n\n- last fix\n- *(cli)* shared fix\n\n" + rc2 + rc1 + old,
			want: head + "## [0.2.0] - 2026-12-03\n\n" +
				"Includes the changes of 0.2.0-rc.1, 0.2.0-rc.2.\n\n" +
				"### Fixed\n\n" +
				"- last fix\n" +
				"- *(cli)* shared fix\n" +
				"- *(schema)* second fix ([#21](https://example.com/21))\n\n" +
				"### Added\n\n" +
				"- *(diff)* new feature ([#20](https://example.com/20))\n" +
				"  continued on a second line\n\n" +
				rc2 + rc1 + old,
		},
		{
			name: "intro text of the stable section is kept",
			in:   head + "## [0.2.0] - 2026-12-03\n\nHighlights.\n\n" + rc1 + old,
			want: head + "## [0.2.0] - 2026-12-03\n\n" +
				"Highlights.\n\n" +
				"Includes the changes of 0.2.0-rc.1.\n\n" +
				"### Added\n\n" +
				"- *(diff)* new feature ([#20](https://example.com/20))\n" +
				"  continued on a second line\n\n" +
				"### Fixed\n\n" +
				"- *(cli)* shared fix\n\n" +
				rc1 + old,
		},
		{
			name: "a version without pre-releases is unchanged",
			in:   head + "## [0.2.0] - 2026-12-03\n\n### Added\n\n- entry\n\n" + old,
			want: head + "## [0.2.0] - 2026-12-03\n\n### Added\n\n- entry\n\n" + old,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := foldChangelog(tc.in, "0.2.0")
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestFoldChangelogWithoutTheSection(t *testing.T) {
	if _, err := foldChangelog(head+old, "0.2.0"); err == nil {
		t.Fatal("expected an error for a missing section")
	}
}

func TestGraduateChangelog(t *testing.T) {
	const date = "2026-12-05"

	for _, tc := range []struct {
		name, in, want string
	}{
		{
			name: "a merge without new commits gets a section under Unreleased",
			in:   head + rc2 + rc1 + old,
			want: head + "## [0.2.0] - 2026-12-05\n\n" +
				"Includes the changes of 0.2.0-rc.1, 0.2.0-rc.2.\n\n" +
				"### Fixed\n\n" +
				"- *(schema)* second fix ([#21](https://example.com/21))\n" +
				"- *(cli)* shared fix\n\n" +
				"### Added\n\n" +
				"- *(diff)* new feature ([#20](https://example.com/20))\n" +
				"  continued on a second line\n\n" +
				rc2 + rc1 + old,
		},
		{
			name: "the section release-plz wrote is kept and folded",
			in:   head + "## [0.2.0] - 2026-12-04\n\n### Fixed\n\n- last fix\n\n" + rc1 + old,
			want: head + "## [0.2.0] - 2026-12-04\n\n" +
				"Includes the changes of 0.2.0-rc.1.\n\n" +
				"### Fixed\n\n" +
				"- last fix\n" +
				"- *(cli)* shared fix\n\n" +
				"### Added\n\n" +
				"- *(diff)* new feature ([#20](https://example.com/20))\n" +
				"  continued on a second line\n\n" +
				rc1 + old,
		},
		{
			name: "without Unreleased the section goes first",
			in:   "# Changelog\n\n" + rc1,
			want: "# Changelog\n\n## [0.2.0] - 2026-12-05\n\n" +
				"Includes the changes of 0.2.0-rc.1.\n\n" +
				"### Added\n\n" +
				"- *(diff)* new feature ([#20](https://example.com/20))\n" +
				"  continued on a second line\n\n" +
				"### Fixed\n\n" +
				"- *(cli)* shared fix\n\n" +
				strings.TrimSuffix(rc1, "\n"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := graduateChangelog(tc.in, "0.2.0", date, false)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestSectionNotes(t *testing.T) {
	got, err := sectionNotes(head+rc2+rc1+old, "0.2.0-rc.1")
	want := "### Added\n\n" +
		"- *(diff)* new feature ([#20](https://example.com/20))\n" +
		"  continued on a second line\n\n" +
		"### Fixed\n\n" +
		"- *(cli)* shared fix\n"

	if err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
	if _, err := sectionNotes(head+old, "0.2.0"); err == nil {
		t.Fatal("expected an error for a missing section")
	}
	if _, err := sectionNotes(head+rc1, "0.2.0"); err == nil {
		t.Fatal("a pre-release section is not the stable version's")
	}
}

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

func TestPromoteUnreleased(t *testing.T) {
	const date = "2026-12-19"
	entries := "### Added\n\n- a thing\n\n### Fixed\n\n- a fix\n"
	for _, tc := range []struct{ name, in, want string }{
		{
			name: "entries move into the version",
			in:   "# Changelog\n\n## [Unreleased]\n\n" + entries + "\n## [0.0.1] - 2026-01-01\n\n- old\n",
			want: "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - " + date + "\n\n" + entries + "\n## [0.0.1] - 2026-01-01\n\n- old\n",
		},
		{
			name: "entries of the last section",
			in:   "# Changelog\n\n## [Unreleased]\n\n" + entries,
			want: "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - " + date + "\n\n" + entries,
		},
		{
			name: "an empty Unreleased gives the no-changes text",
			in:   "# Changelog\n\n## [Unreleased]\n\n## [0.0.1] - 2026-01-01\n\n- old\n",
			want: "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - " + date + "\n\n" + noChanges + "\n\n## [0.0.1] - 2026-01-01\n\n- old\n",
		},
		{
			name: "no Unreleased section",
			in:   "# Changelog\n\n## [0.0.1] - 2026-01-01\n\n- old\n",
			want: "# Changelog\n\n## [0.1.0] - " + date + "\n\n" + noChanges + "\n\n## [0.0.1] - 2026-01-01\n\n- old\n",
		},
		{
			name: "an existing section is left alone",
			in:   "# Changelog\n\n## [Unreleased]\n\n- later\n\n## [0.1.0] - 2026-12-01\n\n- there\n",
			want: "# Changelog\n\n## [Unreleased]\n\n- later\n\n## [0.1.0] - 2026-12-01\n\n- there\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := promoteUnreleased(tc.in, "0.1.0", date)
			if err != nil || got != tc.want {
				t.Errorf("got (%v):\n%s\nwant:\n%s", err, got, tc.want)
			}
			if again, _ := promoteUnreleased(got, "0.1.0", date); again != got {
				t.Errorf("a second run changed the changelog:\n%s", again)
			}
		})
	}
}

func TestGraduateUsesUnreleasedEntries(t *testing.T) {
	in := "# Changelog\n\n## [Unreleased]\n\n### Added\n\n- late entry\n\n" + rc1 + old
	got, err := graduateChangelog(in, "0.2.0", "2026-12-05", true)
	if err != nil {
		t.Fatal(err)
	}

	want := "# Changelog\n\n## [Unreleased]\n\n## [0.2.0] - 2026-12-05\n\n" +
		"Includes the changes of 0.2.0-rc.1.\n\n" +
		"### Added\n\n- late entry\n- *(diff)* new feature ([#20](https://example.com/20))\n  continued on a second line\n\n" +
		"### Fixed\n\n- *(cli)* shared fix\n\n" + rc1 + old
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(got, noChanges) {
		t.Error("the no-changes text is used although Unreleased had entries")
	}
}

func TestRunReleaseChangelog(t *testing.T) {
	out := runOnChangelog(t, "# Changelog\n\n## [Unreleased]\n\n- x\n", "release-changelog", "0.1.0", "2026-12-19")

	if out != "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\n- x\n" {
		t.Errorf("got %q", out)
	}
}

func TestGraduateWithoutPromoteKeepsUnreleased(t *testing.T) {
	in := "# Changelog\n\n## [Unreleased]\n\n### Added\n\n- late entry\n\n" + rc1 + old
	got, err := graduateChangelog(in, "0.2.0", "2026-12-05", false)
	if err != nil {
		t.Fatal(err)
	}

	// As v1.1.0 did: the entries stay unreleased and the stable section says so.
	want := "# Changelog\n\n## [Unreleased]\n\n### Added\n\n- late entry\n\n## [0.2.0] - 2026-12-05\n\n" +
		"Includes the changes of 0.2.0-rc.1.\n\n" +
		"### Added\n\n- *(diff)* new feature ([#20](https://example.com/20))\n  continued on a second line\n\n" +
		"### Fixed\n\n- *(cli)* shared fix\n\n" + rc1 + old
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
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

func TestPromoteUnreleasedKeepsLinksLast(t *testing.T) {
	const links = "[Unreleased]: https://example.com/compare/HEAD\n[0.0.1]: https://example.com/0.0.1\n"
	for _, tc := range []struct{ name, in, want string }{
		{
			name: "first release with entries",
			in:   "# Changelog\n\n## [Unreleased]\n\n### Added\n\n- a thing\n\n" + links,
			want: "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\n### Added\n\n- a thing\n\n" + links,
		},
		{
			name: "first release without entries",
			in:   "# Changelog\n\n## [Unreleased]\n\n" + links,
			want: "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\n" + noChanges + "\n\n" + links,
		},
		{
			name: "no blank line before the links and no final newline",
			in:   "# Changelog\n\n## [Unreleased]\n\n- a thing\n" + strings.TrimSuffix(links, "\n"),
			want: "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\n- a thing\n\n" + strings.TrimSuffix(links, "\n"),
		},
		{
			name: "links after an older section stay there",
			in:   "# Changelog\n\n## [Unreleased]\n\n- a thing\n\n## [0.0.1] - 2026-01-01\n\n- old\n\n" + links,
			want: "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\n- a thing\n\n## [0.0.1] - 2026-01-01\n\n- old\n\n" + links,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := promoteUnreleased(tc.in, "0.1.0", "2026-12-19")
			if err != nil || got != tc.want {
				t.Errorf("got (%v):\n%q\nwant:\n%q", err, got, tc.want)
			}
		})
	}
}

// A hand-written changelog's link definitions end the file, inside its last section. When that is a
// pre-release folded into its stable version, they stay where they are and out of the stable
// section and its notes.
func TestFoldKeepsLinkDefinitionsOutOfTheStableSection(t *testing.T) {
	const links = "[Unreleased]: https://example.com/compare/v0.1.0...HEAD\n[0.0.1]: https://example.com/v0.0.1\n"
	dir := t.TempDir()
	t.Chdir(dir)
	write := func(text string) {
		if err := os.WriteFile("c.md", []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		text, err := os.ReadFile("c.md")
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	runAll := func(commands ...[]string) {
		for _, args := range commands {
			if err := run(args); err != nil {
				t.Fatalf("%q: %v", args, err)
			}
		}
	}
	rcSection := "## [0.1.0-rc.1] - 2026-12-01\n\n### Added\n\n- thing\n\n"
	stable := "## [0.1.0] - 2026-12-19\n\nIncludes the changes of 0.1.0-rc.1.\n\n### Added\n\n- thing\n\n"
	want := "# Changelog\n\n## [Unreleased]\n\n" + stable + rcSection + links

	// The release PRs of 0.1.0-rc.1, then of 0.1.0.
	write("# Changelog\n\n## [Unreleased]\n\n### Added\n\n- thing\n\n" + links)
	runAll(
		[]string{"release-changelog", "c.md", "0.1.0-rc.1", "2026-12-01"},
		[]string{"release-changelog", "c.md", "0.1.0", "2026-12-19"},
		[]string{"fold-changelog", "c.md", "0.1.0"},
	)
	if got := read(); got != want {
		t.Errorf("release PRs: got\n%q\nwant\n%q", got, want)
	}
	notes, err := sectionNotes(read(), "0.1.0")
	if err != nil || strings.Contains(notes, "]: ") {
		t.Errorf("notes (%v) carry link definitions:\n%s", err, notes)
	}

	// The graduation of 0.1.0-rc.1 merged into the default branch.
	write("# Changelog\n\n## [Unreleased]\n\n" + rcSection + links)
	runAll([]string{"graduate-changelog", "--promote", "c.md", "0.1.0", "2026-12-19"})
	want = "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\nIncludes the changes of 0.1.0-rc.1.\n\n### Added\n\n- thing\n\n" + rcSection + links
	if got := read(); got != want {
		t.Errorf("graduation: got\n%q\nwant\n%q", got, want)
	}
}

// Link definitions in the stable section itself, when it is the last one, stay last in it.
func TestFoldKeepsTheTargetsLinkDefinitions(t *testing.T) {
	const links = "[0.2.0]: https://example.com/v0.2.0\n"
	in := head + rc2 + "## [0.2.0] - 2026-12-03\n\n### Fixed\n\n- own fix\n\n" + links
	want := head + rc2 + "## [0.2.0] - 2026-12-03\n\nIncludes the changes of 0.2.0-rc.2.\n\n" +
		"### Fixed\n\n- own fix\n- *(schema)* second fix ([#21](https://example.com/21))\n- *(cli)* shared fix\n\n" + links
	got, err := foldChangelog(in, "0.2.0")
	if err != nil || got != want {
		t.Errorf("got (%v):\n%q\nwant:\n%q", err, got, want)
	}
}

func TestEditFileRefusesSymlinksAndOutsidePaths(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "CHANGELOG.md")
	if err := os.WriteFile(outside, []byte("# Changelog\n\n## [Unreleased]\n\n- x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Symlink(outside, filepath.Join(dir, "CHANGELOG.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(dir, "crate")); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"CHANGELOG.md", "crate/CHANGELOG.md", outside} {
		if err := run([]string{"release-changelog", path, "0.1.0", "2026-12-19"}); err == nil {
			t.Errorf("%s: want an error", path)
		}
	}
	if out, _ := os.ReadFile(outside); strings.Contains(string(out), "0.1.0") {
		t.Errorf("the file outside was edited:\n%s", out)
	}

	// A regular file in the working directory, named relative to it, is edited.
	if err := os.WriteFile("OWN.md", []byte("# Changelog\n\n## [Unreleased]\n\n- x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"release-changelog", "OWN.md", "0.1.0", "2026-12-19"}); err != nil {
		t.Fatal(err)
	}
}
