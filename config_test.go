package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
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

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

// releaseEnabled returns the packages a config leaves release-enabled: a [[package]] block with
// release = true, or one with no release key when the workspace has no release = false.
func releaseEnabled(t *testing.T, text string) []string {
	t.Helper()
	config, err := parseReleaseConfig(text)
	if err != nil {
		t.Fatalf("not valid TOML: %v\n%s", err, text)
	}

	workspaceDefault := true
	if v, ok := config.Workspace["release"].(bool); ok {
		workspaceDefault = v
	}
	var enabled []string
	for _, p := range config.Package {
		on := workspaceDefault
		if v, ok := p["release"].(bool); ok {
			on = v
		}
		if on {
			enabled = append(enabled, p["name"].(string))
		}
	}

	return enabled
}

func TestOnePackageConfig(t *testing.T) {
	for _, tc := range []struct {
		name, file, pkg, tag, release string
	}{
		{"empty config", "", "upwell-live", "{{ package }}-v{{ version }}", "{{ package }}-v{{ version }}"},
		{"aquifer, its preset names", "aquifer.toml", "aquifer", "v{{ version }}", "v{{ version }}"},
		{"aquifer companion crate", "aquifer.toml", "aquifer-macros", "{{ package }}-v{{ version }}", "{{ package }}-v{{ version }}"},
		{"aquifer unlisted crate", "aquifer.toml", "other", "{{ package }}-v{{ version }}", "{{ package }}-v{{ version }}"},
		{"upwell-security", "security.toml", "upwell-security", "", ""},
		{"upwell-utils root", "utils-root.toml", "upwell-live", "{{ package }}-v{{ version }}", "{{ package }}-v{{ version }}"},
		{"upwell-utils live", "utils-live.toml", "upwell-live", "{{ package }}-v{{ version }}", "{{ package }}-v{{ version }}"},
		{"upwell-utils format", "utils-format.toml", "upwell-format", "{{ package }}-v{{ version }}", "{{ package }}-v{{ version }}"},
		{"upwell-utils secret", "utils-secret.toml", "upwell-secret", "{{ package }}-v{{ version }}", "{{ package }}-v{{ version }}"},
		{"another crate from a per-crate file", "utils-live.toml", "upwell-format", "{{ package }}-v{{ version }}", "{{ package }}-v{{ version }}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := ""
			if tc.file != "" {
				in = readTestdata(t, tc.file)
			}

			got, err := onePackageConfig(in, tc.pkg)
			if err != nil {
				t.Fatal(err)
			}
			if enabled := releaseEnabled(t, got); len(enabled) != 1 || enabled[0] != tc.pkg {
				t.Fatalf("release-enabled packages: %q; want only %q\n%s", enabled, tc.pkg, got)
			}

			config, _ := parseReleaseConfig(got)
			idx := config.find(tc.pkg)
			gotTag, tagOK, _ := config.stringKey(idx, "git_tag_name")
			gotName, nameOK, _ := config.stringKey(idx, "git_release_name")
			if !tagOK || !nameOK {
				t.Fatalf("tag and release names must be set\n%s", got)
			}
			if tc.tag != "" && (gotTag != tc.tag || gotName != tc.release) {
				t.Errorf("names = %q, %q; want %q, %q", gotTag, gotName, tc.tag, tc.release)
			}

			again, err := onePackageConfig(got, tc.pkg)
			if err != nil || again != got {
				t.Errorf("second run changed the config (%v):\n%s\n--- vs ---\n%s", err, got, again)
			}
		})
	}
}

func TestOnePackageConfigKeepsOtherSettings(t *testing.T) {
	in := readTestdata(t, "aquifer.toml")
	got, err := onePackageConfig(in, "aquifer")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"semver_check = true", "changelog_include = [\"aquifer-macros\", \"aquifer-value\"]", "# Never created: only aquifer owns a tag", "release = false", "git_release_name = \"v{{ version }}\""} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Count(got, "release = true") != 1 {
		t.Errorf("want exactly one release = true in\n%s", got)
	}
}

func TestOnePackageConfigDropsReleaseFromOthers(t *testing.T) {
	in := "[workspace]\nrelease = true\n\n[[package]]\nname = \"a\"\nrelease = true\n\n[[package]]\nname = \"b\"\nrelease = false\nsemver_check = false\n"
	got, err := onePackageConfig(in, "b")
	if err != nil {
		t.Fatal(err)
	}
	if enabled := releaseEnabled(t, got); len(enabled) != 1 || enabled[0] != "b" {
		t.Fatalf("release-enabled: %q\n%s", enabled, got)
	}
	if !strings.Contains(got, "semver_check = false") {
		t.Errorf("lost a package setting:\n%s", got)
	}
}

func TestOnePackageConfigErrors(t *testing.T) {
	for _, tc := range []struct{ name, in, pkg string }{
		{"tag without the version", "[workspace]\ngit_tag_name = \"v-{{ package }}\"\n", "a"},
		{"unsupported variable", "[workspace]\ngit_tag_name = \"{{ date }}-{{ version }}\"\n", "a"},
		{"package tag not a string", "[[package]]\nname = \"a\"\ngit_tag_name = 1\n", "a"},
		{"bad package name", "", "a\"b"},
		{"not toml", "[workspace\n", "a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := onePackageConfig(tc.in, tc.pkg); err == nil {
				t.Fatalf("expected an error, got\n%s", got)
			}
		})
	}
}

func TestTagPrefix(t *testing.T) {
	for _, tc := range []struct{ name, in, pkg, want string }{
		{"default", "", "upwell-live", "upwell-live-v"},
		{"default for a config without the key", "[workspace]\nrelease_always = true\n", "x", "x-v"},
		{"workspace template", "[workspace]\ngit_tag_name = \"{{ package }}-v{{ version }}\"\n", "a", "a-v"},
		{"plain v", "[workspace]\ngit_tag_name = \"v{{ version }}\"\n", "a", "v"},
		{"package over workspace", "[workspace]\ngit_tag_name = \"{{ package }}-v{{ version }}\"\n\n[[package]]\nname = \"a\"\ngit_tag_name = \"v{{ version }}\"\n", "a", "v"},
		{"other package's key is ignored", "[workspace]\ngit_tag_name = \"v{{ version }}\"\n\n[[package]]\nname = \"b\"\ngit_tag_name = \"b/{{ version }}\"\n", "a", "v"},
		{"spacing and a slash", "[workspace]\ngit_tag_name = \"{{package}}/{{version}}\"\n", "a", "a/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tagPrefix(tc.in, tc.pkg)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}

	for name, want := range map[string]string{"aquifer.toml": "v", "utils-root.toml": "upwell-live-v"} {
		pkg := "aquifer"
		if name == "utils-root.toml" {
			pkg = "upwell-live"
		}
		if got, err := tagPrefix(readTestdata(t, name), pkg); err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", name, got, err, want)
		}
	}

	for _, in := range []string{
		"[workspace]\ngit_tag_name = \"v{{ version }}-x\"\n",
		"[workspace]\ngit_tag_name = \"{{ date }}{{ version }}\"\n",
		"[workspace]\ngit_tag_name = \"{{ version }}{{ version }}\"\n",
		"[workspace]\ngit_tag_name = \"\"\n",
	} {
		if got, err := tagPrefix(in, "a"); err == nil {
			t.Errorf("%q: got %q; want an error", in, got)
		}
	}
}

func TestConfigPackageFlag(t *testing.T) {
	out := filepath.Join(t.TempDir(), "release-plz.toml")
	if err := run([]string{"config", "--package", "a", "", out, "pr_branch_prefix=p-"}); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(text), "pr_branch_prefix = \"p-\"") || !strings.Contains(string(text), "release = true") {
		t.Fatalf("got %q, %v", text, err)
	}
	if err := run([]string{"config", "--package", "a", out}); err == nil {
		t.Error("expected an error for --package without in and out")
	}
}

func TestPackagePRPrefix(t *testing.T) {
	got, err := packagePRPrefix("release-plz-", "release/stable api_x", "upwell-live")
	if err != nil || got != "release-plz-+release_2Fstable_20api_5Fx/upwell-live/" {
		t.Fatalf("got %q, %v", got, err)
	}

	// No crate's or branch's prefix starts another's, nor a whole-project prefix (as release-pr
	// sanitises the branch) a package's, or the other way round; branches that sanitise alike
	// stay apart.
	branches := []string{"master", "master-x", "master-x/a", "release/a", "release-a", "release_a", "release_2Fa", "feat/ä"}
	var prefixes []string
	for _, branch := range branches {
		for _, pkg := range []string{"a", "a-b", "b", "x"} {
			p, err := packagePRPrefix("release-plz-", branch, pkg)
			if err != nil {
				t.Fatal(err)
			}
			if !utf8.ValidString(p) || strings.ContainsAny(p, " \r\n") {
				t.Errorf("%q is not a plain branch name", p)
			}
			prefixes = append(prefixes, p)
		}
	}
	for i, p := range prefixes {
		for j, q := range prefixes {
			if i != j && strings.HasPrefix(p, q) {
				t.Errorf("%q starts with %q", p, q)
			}
		}
	}
	sanitise := regexp.MustCompile(`[^A-Za-z0-9._-]`)
	for _, branch := range branches {
		whole := "release-plz-" + sanitise.ReplaceAllString(branch, "-") + "-"
		for _, p := range prefixes {
			if strings.HasPrefix(p, whole) || strings.HasPrefix(whole, p) {
				t.Errorf("the whole-project prefix %q and the package prefix %q overlap", whole, p)
			}
		}
	}

	for _, bad := range [][2]string{{"master", ""}, {"master", "a/b"}, {"", "a"}} {
		if got, err := packagePRPrefix("p-", bad[0], bad[1]); err == nil {
			t.Errorf("%q: got %q; want an error", bad, got)
		}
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

func TestOnePackageConfigCommentsAndQuotedKeys(t *testing.T) {
	in := "[workspace] # all\nrelease = true\n\n" +
		"[[package]] # the first\nname = \"a\"\n\"release\" = true\n\n" +
		"[[package]]\t# the second\nname = \"b\"\n'release' = true # on\n\n" +
		"[[package]] # the third\nname = \"c\"\nrelease = false\n"
	for _, pkg := range []string{"a", "b", "c"} {
		got, err := onePackageConfig(in, pkg)
		if err != nil {
			t.Fatalf("%s: %v", pkg, err)
		}
		if enabled := releaseEnabled(t, got); len(enabled) != 1 || enabled[0] != pkg {
			t.Errorf("%s: release-enabled %q\n%s", pkg, enabled, got)
		}
	}
}

func TestOnePackageConfigRejectsInlinePackages(t *testing.T) {
	in := "package = [{ name = \"a\", release = true }, { name = \"b\" }]\n"
	if got, err := onePackageConfig(in, "b"); err == nil || !strings.Contains(err.Error(), "[[package]] table") {
		t.Fatalf("got %v\n%s; want an error asking for [[package]] tables", err, got)
	}
}

func TestCheckReleasesOnly(t *testing.T) {
	for _, tc := range []struct{ name, in string }{
		{"workspace still releases", "[workspace]\nrelease = true\n[[package]]\nname = \"a\"\nrelease = true\n"},
		{"the package is off", "[workspace]\nrelease = false\n[[package]]\nname = \"a\"\n"},
		{"another package is on", "[workspace]\nrelease = false\n[[package]]\nname = \"a\"\nrelease = true\n[[package]]\nname = \"b\"\nrelease = true\n"},
		{"the package twice", "[workspace]\nrelease = false\n[[package]]\nname = \"a\"\nrelease = true\n[[package]]\nname = \"a\"\nrelease = true\n"},
	} {
		if err := checkReleasesOnly(tc.in, "a"); err == nil {
			t.Errorf("%s: want an error", tc.name)
		}
	}
	if err := checkReleasesOnly("[workspace]\nrelease = false\n[[package]]\nname = \"a\"\nrelease = true\n[[package]]\nname = \"b\"\n", "a"); err != nil {
		t.Error(err)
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
