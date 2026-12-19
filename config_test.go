package main

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestSetWorkspaceKeys(t *testing.T) {
	keys := [][2]string{{"pr_branch_prefix", "release-plz-release-0.1.0-"}, {"release_always", "true"}}
	for _, tc := range []struct{ name, in, want string }{
		{
			name: "replaces keys in an existing table",
			in:   "# config\n[workspace]\nrelease_always = false\nsemver_check = true\npr_branch_prefix = \"x-\"\n\n[[package]]\nname = \"a\"\nrelease_always = false\n",
			want: "# config\n[workspace]\npr_branch_prefix = \"release-plz-release-0.1.0-\"\nrelease_always = true\nsemver_check = true\n\n[[package]]\nname = \"a\"\nrelease_always = false\n",
		},
		{
			name: "adds the table when it is missing",
			in:   "[[package]]\nname = \"a\"",
			want: "[workspace]\npr_branch_prefix = \"release-plz-release-0.1.0-\"\nrelease_always = true\n\n[[package]]\nname = \"a\"\n",
		},
		{
			name: "starts from nothing",
			in:   "",
			want: "[workspace]\npr_branch_prefix = \"release-plz-release-0.1.0-\"\nrelease_always = true\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := setWorkspaceKeys(tc.in, keys)
			if err != nil || got != tc.want {
				t.Fatalf("got\n%s\n(%v)\nwant\n%s", got, err, tc.want)
			}
		})
	}
}

func TestWriteConfig(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "release-plz.toml")

	if err := run([]string{"config", "", out, "release_always=true", "pr_branch_prefix=p-"}); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(out)
	if err != nil || string(text) != "[workspace]\nrelease_always = true\npr_branch_prefix = \"p-\"\n" {
		t.Fatalf("got %q, %v", text, err)
	}
	if err := run([]string{"config", "", out, "novalue"}); err == nil {
		t.Fatal("expected an error for a pair without =")
	}
}

func TestRunRejectsUnknownCommands(t *testing.T) {
	for _, args := range [][]string{{}, {"next-pre", "0.1.0", "rc"}, {"pin", "Cargo.toml"}, {"newer", "0.1.0"}, {"final", "0.1.0", "", ""}} {
		if err := run(args); err == nil {
			t.Fatalf("%q: expected an error", args)
		}
	}
}

func TestPRBranchPrefix(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{name: "the configured prefix", in: "[workspace]\npr_branch_prefix = \"rel-\"\n", want: "rel-"},
		{name: "the default without the key", in: "[workspace]\nrelease_always = true\n", want: "release-plz-"},
		{name: "the default without a workspace table", in: "[[package]]\nname = \"a\"\n", want: "release-plz-"},
		{name: "the default for an empty config", in: "", want: "release-plz-"},
		{name: "a package's key is not the workspace's", in: "[[package]]\nname = \"a\"\npr_branch_prefix = \"x-\"\n", want: "release-plz-"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := prBranchPrefix(tc.in)
			if err != nil || got != tc.want {
				t.Fatalf("prBranchPrefix(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
			}
		})
	}

	for _, in := range []string{"[workspace]\npr_branch_prefix = \"\"\n", "[workspace]\npr_branch_prefix = 1\n", "[workspace\n"} {
		if got, err := prBranchPrefix(in); err == nil {
			t.Errorf("prBranchPrefix(%q) = %q; want an error", in, got)
		}
	}
}

func TestConfigPRBranchPrefix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release-plz.toml")
	if err := os.WriteFile(path, []byte("[workspace]\npr_branch_prefix = \"rel-\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got, err := configPRBranchPrefix(path); err != nil || got != "rel-" {
		t.Errorf("configPRBranchPrefix(file) = %q, %v; want rel-", got, err)
	}
	if got, err := configPRBranchPrefix(""); err != nil || got != "release-plz-" {
		t.Errorf("configPRBranchPrefix(\"\") = %q, %v; want release-plz-", got, err)
	}
	if _, err := configPRBranchPrefix(filepath.Join(t.TempDir(), "missing.toml")); err == nil {
		t.Error("configPRBranchPrefix(missing file) succeeded")
	}
}

func TestCheckRefPart(t *testing.T) {
	for _, ok := range []string{"", "v", "release-plz-", "rel/", "a-v", "x.y_z/"} {
		if err := checkRefPart("p", ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"a\nb", "a\r", "a b", "a..b", "a//b", "/a", ".a", "-a", "a/.b", "a.lock/", "v@{", "a~", "a:b", "ä"} {
		if err := checkRefPart("p", bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
	if _, err := prBranchPrefix("[workspace]\npr_branch_prefix = \"rel\\n-\"\n"); err == nil {
		t.Error("a pr_branch_prefix with a line break succeeded")
	}
	for _, template := range []string{"v\n{{ version }}", "{{ package }} {{ version }}", "../{{ version }}"} {
		in := "[workspace]\ngit_tag_name = " + strconv.Quote(template) + "\n"
		if got, err := tagPrefix(in, "a"); err == nil {
			t.Errorf("tagPrefix(%q) = %q; want an error", template, got)
		}
		if got, err := onePackageConfig(in, "a"); err == nil {
			t.Errorf("onePackageConfig(%q) succeeded:\n%s", template, got)
		}
	}
}

func TestCheckPrefixCommand(t *testing.T) {
	for _, ok := range []string{"v", "a-v", "rel/x-", ""} {
		if err := run([]string{"check-prefix", ok}); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"a b", "v@", "a\nb", "-v", "a..b"} {
		if err := run([]string{"check-prefix", bad}); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
	if err := run([]string{"check-prefix"}); err == nil {
		t.Error("check-prefix without a prefix succeeded")
	}
}

func TestPRPrefixCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release-plz.toml")
	if err := os.WriteFile(path, []byte("[workspace]\npr_branch_prefix = \"rel-\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	capture := func(args ...string) (string, error) {
		t.Helper()
		stdout := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w
		err := run(args)
		w.Close()
		os.Stdout = stdout

		out, _ := io.ReadAll(r)

		return string(out), err
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"pr-prefix"}, "release-plz-\n"},
		{[]string{"pr-prefix", path}, "rel-\n"},
		{[]string{"pr-prefix", "", "master", "a"}, "release-plz-+master/a/\n"},
		{[]string{"pr-prefix", path, "feat/x", "a-b"}, "rel-+feat_2Fx/a-b/\n"},
	} {
		if got, err := capture(tc.args...); err != nil || got != tc.want {
			t.Errorf("%q: got %q, %v; want %q", tc.args, got, err, tc.want)
		}
	}
	if err := run([]string{"pr-prefix", path, "master"}); err == nil {
		t.Error("a branch without a package succeeded")
	}
}

func TestConfigPath(t *testing.T) {
	dir := writeTree(t, map[string]string{".release-plz.toml": ""})
	t.Chdir(dir)

	for _, tc := range []struct {
		name, given, want string
		extra             string
	}{
		{"the given one wins", "mine.toml", "mine.toml", "release-plz.toml"},
		{"the hidden file", "", ".release-plz.toml", ""},
		{"release-plz.toml first", "", "release-plz.toml", "release-plz.toml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.extra != "" {
				if err := os.WriteFile(tc.extra, nil, 0o644); err != nil {
					t.Fatal(err)
				}

				t.Cleanup(func() { _ = os.Remove(tc.extra) })
			}

			if got := configPath(tc.given); got != tc.want {
				t.Fatalf("got %q; want %q", got, tc.want)
			}
		})
	}

	if err := os.Remove(".release-plz.toml"); err != nil {
		t.Fatal(err)
	}

	if got := configPath(""); got != "" {
		t.Fatalf("without a file: got %q; want none", got)
	}
}
