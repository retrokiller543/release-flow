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
			got, err := graduateChangelog(tc.in, "0.2.0", date)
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

func TestRunFoldsTheFileInPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "CHANGELOG.md")
	if err := os.WriteFile(path, []byte(head+"## [0.2.0] - 2026-12-03\n\n### Fixed\n\n- last fix\n\n"+rc1+old), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := run([]string{"fold-changelog", path, "0.2.0"}); err != nil {
		t.Fatal(err)
	}

	out, _ := os.ReadFile(path)
	if !strings.Contains(string(out), "Includes the changes of 0.2.0-rc.1.") {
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
	got, err := graduateChangelog(in, "0.2.0", "2026-12-05")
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
	path := filepath.Join(t.TempDir(), "CHANGELOG.md")
	if err := os.WriteFile(path, []byte("# Changelog\n\n## [Unreleased]\n\n- x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"release-changelog", path, "0.1.0", "2026-12-19"}); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(path)
	if string(out) != "# Changelog\n\n## [Unreleased]\n\n## [0.1.0] - 2026-12-19\n\n- x\n" {
		t.Errorf("got %q", out)
	}
}
