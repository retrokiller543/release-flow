package main

import (
	"path/filepath"
	"testing"
)

func TestResolveInputs(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"Cargo.toml":          "[workspace]\nmembers = [\"crates/*\"]\n",
		"crates/a/Cargo.toml": crate("a", "version = \"0.1.0\""),
		"release-plz.toml":    "[workspace]\ngit_tag_name = \"{{ package }}/{{ version }}\"\n",
	})
	manifest := filepath.Join(dir, "Cargo.toml")
	config := filepath.Join(dir, "release-plz.toml")

	for _, tc := range []struct {
		name, config, pkg, changelog, prefix, want string
	}{
		{"no package, nothing given", "", "", "", "", "CHANGELOG.md\nv"},
		{"no package, both given", "", "", "docs/CL.md", "rel/v", "docs/CL.md\nrel/v"},
		{"a package's own changelog and default prefix", "", "a", "", "", filepath.Join(dir, "crates/a/CHANGELOG.md") + "\na-v"},
		{"a package's prefix from the config", config, "a", "", "", filepath.Join(dir, "crates/a/CHANGELOG.md") + "\na/"},
		{"a package with both given", config, "a", "CL.md", "x-", "CL.md\nx-"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveInputs(manifest, tc.config, tc.pkg, tc.changelog, tc.prefix)
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}

	for _, tc := range []struct{ name, config, pkg, changelog, prefix string }{
		{"a bad tag prefix", "", "", "", "-v"},
		{"a line break in the changelog", "", "", "a\nb", ""},
		{"an unknown package", "", "ghost", "", ""},
		{"a bad package name", "", "a b", "", ""},
		{"a missing config", filepath.Join(dir, "missing.toml"), "a", "", ""},
	} {
		if got, err := resolveInputs(manifest, tc.config, tc.pkg, tc.changelog, tc.prefix); err == nil {
			t.Errorf("%s: got %q; want an error", tc.name, got)
		}
	}
}

func TestResolveCommand(t *testing.T) {
	if err := run([]string{"resolve", "Cargo.toml", "", "", "", "v"}); err != nil {
		t.Error(err)
	}
	if err := run([]string{"resolve", "Cargo.toml", "", "", ""}); err == nil {
		t.Error("resolve with too few arguments succeeded")
	}
}

func TestPackageCommandChecksTheName(t *testing.T) {
	dir := writeTree(t, map[string]string{"Cargo.toml": crate("a", "version = \"0.1.0\"")})

	if err := run([]string{"package", filepath.Join(dir, "Cargo.toml"), "a b"}); err == nil {
		t.Error("a package name with a space succeeded")
	}
	if err := checkPackageName("a_b-1"); err != nil {
		t.Error(err)
	}
}
