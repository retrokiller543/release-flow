package main

import (
	"os"
	"path/filepath"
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
